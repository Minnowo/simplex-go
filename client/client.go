// Package client is the typed SimpleX Chat API: send api commands, get
// api.ChatResponse replies, and receive api.ChatEvent events on a channel.
// It runs the core in this process (package core).
package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Minnowo/simplex-go/api"
	"github.com/Minnowo/simplex-go/core"
)

// Options for Open.
type Options struct {
	// DBPrefix is the database path prefix: the core uses
	// DBPrefix+"_chat.db" and DBPrefix+"_agent.db". Required.
	DBPrefix string
	// Key encrypts the database; "" for none.
	Key string
	// Confirm says which migrations may run; "" means core.ConfirmYesUp.
	Confirm core.Confirm
	// EventBuffer is the size of the Events channel; 0 means 64.
	EventBuffer int
	// PollInterval is how long one wait for an event lasts, which is also
	// the longest Close waits for the event loop; 0 means 500ms.
	PollInterval time.Duration
}

// Event is one event from the core: Event is set, or Err for an error
// event or JSON that could not be decoded.
type Event struct {
	Event api.ChatEvent
	Err   error
}

// Client is a running core. Send may be called from several goroutines.
type Client struct {
	chat    *core.Chat
	events  chan Event
	done    chan struct{} // Close was called: stop delivering events
	stopped chan struct{} // the database is closed: stop receiving
	wg      sync.WaitGroup

	closeMu  sync.Mutex // serializes Close
	doneOnce sync.Once
	closed   bool
}

// Error is an error the core returned (a ChatError).
type Error struct {
	Err api.ChatError
}

func (e *Error) Error() string {
	raw, err := json.Marshal(e.Err)
	if err != nil {
		return "simplex: chat error " + e.Err.Tag()
	}
	return "simplex: chat error: " + string(raw)
}

// Open opens the database, starts the core and starts delivering events
// to Events. Start the chat itself with the StartChat command.
func Open(opts Options) (*Client, error) {
	if opts.DBPrefix == "" {
		return nil, errors.New("simplex: Options.DBPrefix is required")
	}
	if opts.Confirm == "" {
		opts.Confirm = core.ConfirmYesUp
	}
	if opts.EventBuffer <= 0 {
		opts.EventBuffer = 64
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 500 * time.Millisecond
	}
	chat, err := core.Open(opts.DBPrefix, opts.Key, opts.Confirm)
	if err != nil {
		return nil, err
	}
	c := &Client{
		chat:    chat,
		events:  make(chan Event, opts.EventBuffer),
		done:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	c.wg.Add(1)
	go c.receive(opts.PollInterval)
	return c, nil
}

// Send writes cmd as text, runs it and decodes the reply. A ChatError
// from the core is returned as *Error.
func (c *Client) Send(cmd api.Command) (api.ChatResponse, error) {
	text, err := cmd.CmdString()
	if err != nil {
		return api.ChatResponse{}, err
	}
	return c.SendText(text)
}

// SendText runs a command given as text (for commands this API does not
// list) and decodes the reply like Send.
func (c *Client) SendText(text string) (api.ChatResponse, error) {
	raw, err := c.chat.Send(text)
	if err != nil {
		return api.ChatResponse{}, err
	}
	var reply struct {
		Result *api.ChatResponse `json:"result"`
		Error  *api.ChatError    `json:"error"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return api.ChatResponse{}, fmt.Errorf("simplex: decoding the reply to %q: %w (reply: %s)", text, err, excerpt(raw))
	}
	switch {
	case reply.Error != nil:
		return api.ChatResponse{}, &Error{Err: *reply.Error}
	case reply.Result != nil:
		return *reply.Result, nil
	}
	return api.ChatResponse{}, fmt.Errorf("simplex: reply to %q has neither result nor error: %s", text, raw)
}

// Events delivers the core's events in order. It is closed by Close.
// Events are not dropped: if nobody reads, the core's own queue fills.
func (c *Client) Events() <-chan Event {
	return c.events
}

// Close stops delivering events, closes the database and closes the
// Events channel. Stop the chat first (the APIStopChat command) if it was
// started. After it succeeds, later calls return core.ErrClosed. The core
// stays loaded until the process exits.
//
// From the first call on, events are read from the core and discarded,
// so a Send blocked on a full event queue can finish; Close does not wait
// for Sends in progress, which may fail. If closing the database fails,
// the error is returned, events keep being discarded, and Close can be
// called again.
func (c *Client) Close() error {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return core.ErrClosed
	}
	c.doneOnce.Do(func() { close(c.done) })
	if err := c.chat.Close(); err != nil {
		return err
	}
	c.closed = true
	close(c.stopped)
	c.wg.Wait()
	return nil
}

func (c *Client) receive(poll time.Duration) {
	defer c.wg.Done()
	defer close(c.events)
	for {
		select {
		case <-c.stopped:
			return
		default:
		}
		raw, err := c.chat.RecvWait(poll)
		if err != nil {
			return // core.ErrClosed: its only error
		}
		if raw != nil {
			c.deliver(decodeEvent(raw))
		}
	}
}

// deliver sends ev, or drops it once Close was called.
func (c *Client) deliver(ev Event) {
	select {
	case c.events <- ev:
	case <-c.done:
	}
}

func decodeEvent(raw []byte) Event {
	var msg struct {
		Result *api.ChatEvent `json:"result"`
		Error  *api.ChatError `json:"error"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return Event{Err: fmt.Errorf("simplex: decoding an event: %w (event: %s)", err, excerpt(raw))}
	}
	switch {
	case msg.Error != nil:
		return Event{Err: &Error{Err: *msg.Error}}
	case msg.Result != nil:
		return Event{Event: *msg.Result}
	}
	return Event{Err: fmt.Errorf("simplex: event has neither result nor error: %s", raw)}
}

// excerpt is the start of raw JSON for error messages.
func excerpt(raw []byte) string {
	const max = 1000
	if len(raw) <= max {
		return string(raw)
	}
	return string(raw[:max]) + "..."
}
