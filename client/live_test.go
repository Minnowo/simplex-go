//go:build live

// The end-to-end test: two cores in this process connect through
// SimpleX's preset servers and send a message. Needs internet access; run
// with "make test-live".
package client_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Minnowo/simplex-go/api"
	"github.com/Minnowo/simplex-go/client"
)

const liveTimeout = 90 * time.Second

func TestLiveConnectAndMessage(t *testing.T) {
	dir := t.TempDir()
	alice := openNamed(t, filepath.Join(dir, "alice"))
	bob := openNamed(t, filepath.Join(dir, "bob"))
	aliceUser := createUser(t, alice, "alice")
	createUser(t, bob, "bob")
	start(t, alice)
	start(t, bob)

	resp, err := alice.Send(api.APIAddContact{UserId: aliceUser.UserId})
	if err != nil {
		t.Fatal(err)
	}
	inv, ok := resp.Value.(*api.ChatResponseInvitation)
	if !ok {
		t.Fatalf("APIAddContact replied %q", resp.Tag())
	}
	link := inv.ConnLinkInvitation.ConnFullLink
	if _, err := bob.Send(api.Connect{ConnTarget_: &link}); err != nil {
		t.Fatal(err)
	}

	connected := waitEvent(t, alice, func(e api.ChatEvent) bool {
		_, ok := e.Value.(*api.ChatEventContactConnected)
		return ok
	}).Value.(*api.ChatEventContactConnected)
	waitEvent(t, bob, func(e api.ChatEvent) bool {
		_, ok := e.Value.(*api.ChatEventContactConnected)
		return ok
	})

	text := "hello from simplex-go"
	_, err = alice.Send(api.APISendMessages{
		SendRef: api.ChatRef{ChatType: api.ChatTypeDirect, ChatId: connected.Contact.ContactId},
		ComposedMessages: []api.ComposedMessage{{
			MsgContent: api.MsgContent{Value: &api.MsgContentText{Text: text}},
			Mentions:   map[string]int64{},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	waitEvent(t, bob, func(e api.ChatEvent) bool {
		items, ok := e.Value.(*api.ChatEventNewChatItems)
		if !ok {
			return false
		}
		for _, it := range items.ChatItems {
			c, ok := it.ChatItem.Content.Value.(*api.CIContentRcvMsgContent)
			if !ok {
				continue
			}
			if m, ok := c.MsgContent.Value.(*api.MsgContentText); ok && m.Text == text {
				return true
			}
		}
		return false
	})

	stop(t, alice)
	stop(t, bob)
}

func openNamed(t *testing.T, prefix string) *client.Client {
	t.Helper()
	c, err := client.Open(client.Options{DBPrefix: prefix})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	return c
}

func start(t *testing.T, c *client.Client) {
	t.Helper()
	if _, err := c.Send(api.StartChat{MainApp: true}); err != nil {
		t.Fatal(err)
	}
}

func stop(t *testing.T, c *client.Client) {
	t.Helper()
	if _, err := c.Send(api.APIStopChat{}); err != nil {
		t.Fatal(err)
	}
}

// waitEvent reads events until match accepts one. Chat error events are
// logged and skipped; any other error fails the test.
func waitEvent(t *testing.T, c *client.Client, match func(api.ChatEvent) bool) api.ChatEvent {
	t.Helper()
	deadline := time.After(liveTimeout)
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatal("events closed")
			}
			if ev.Err != nil {
				// Chat errors are how the core reports passing network
				// problems; anything else (an event that does not decode)
				// is a failure.
				var ce *client.Error
				if !errors.As(ev.Err, &ce) {
					t.Fatalf("event: %v", ev.Err)
				}
				t.Logf("event error: %v", ev.Err)
				continue
			}
			t.Logf("event %s", ev.Event.Tag())
			if match(ev.Event) {
				return ev.Event
			}
		case <-deadline:
			t.Fatalf("no matching event within %s", liveTimeout)
		}
	}
}
