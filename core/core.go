// Package core runs the SimpleX Chat core (libsimplex) inside this
// process through cgo. It passes command text in and JSON out, with no
// typing; package client builds the typed API on top.
//
// Building needs the prebuilt core libraries and CGO_LDFLAGS pointing at
// them (see cmd/simplex-libs and the README):
//
//	go run github.com/Minnowo/simplex-go/cmd/simplex-libs -dir libs
//	CGO_LDFLAGS="$(go run github.com/Minnowo/simplex-go/cmd/simplex-libs -dir libs -ldflags)" go build ./...
//
// The C functions and their results are those of simplex-chat's
// src/Simplex/Chat/Mobile.hs at the pinned core version.
package core

/*
#cgo LDFLAGS: -lsimplex
#include <stdlib.h>

#include <stdint.h>

extern void hs_init_with_rtsopts(int *argc, char ***argv);
extern char *chat_migrate_init(char *path, char *key, char *confirm, void **ctrl);
extern char *chat_close_store(void *ctrl);
extern char *chat_send_cmd(void *ctrl, char *cmd);
extern char *chat_recv_msg_wait(void *ctrl, int wait);

// The controller handle is a GHC StablePtr: an index into the runtime's
// table, not an address. Go must not hold it in a pointer type (the
// garbage collector and stack copier check pointer values), so it crosses
// into Go as an integer and back through these wrappers.
static char *simplex_migrate_init(char *path, char *key, char *confirm, uintptr_t *ctrl) {
	void *p = NULL;
	char *res = chat_migrate_init(path, key, confirm, &p);
	*ctrl = (uintptr_t)p;
	return res;
}
static char *simplex_close_store(uintptr_t ctrl) { return chat_close_store((void *)ctrl); }
static char *simplex_send_cmd(uintptr_t ctrl, char *cmd) { return chat_send_cmd((void *)ctrl, cmd); }
static char *simplex_recv_msg_wait(uintptr_t ctrl, int wait) { return chat_recv_msg_wait((void *)ctrl, wait); }

// The Haskell runtime options of the official Node.js and Python
// packages: 64 MB allocation area and heap hint, the non-moving GC, and
// no signal handlers (the host program owns signals).
static void simplex_hs_init(void) {
	static char *args[] = {"simplex-go", "+RTS", "-A64m", "-H64m", "-xn", "--install-signal-handlers=no", "-RTS", NULL};
	static int argc = 7;
	static char **argv = args;
	hs_init_with_rtsopts(&argc, &argv);
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// Confirm says which database migrations Open may run.
type Confirm string

const (
	// ConfirmYesUp runs migrations that upgrade the database.
	ConfirmYesUp Confirm = "yesUp"
	// ConfirmYesUpDown also runs downgrade migrations (opening a database
	// written by a newer core).
	ConfirmYesUpDown Confirm = "yesUpDown"
	// ConfirmError fails if any migration is needed.
	ConfirmError Confirm = "error"
)

// ErrClosed is returned by calls on a closed Chat.
var ErrClosed = errors.New("simplex: chat is closed")

var initOnce sync.Once

// Chat is one running core with its database. All methods may be called
// from several goroutines at once.
type Chat struct {
	// ctrl is the core's controller handle (see the C wrappers above). It
	// stays valid until the process exits, even after Close, so calls
	// racing with Close are safe; they may only fail.
	ctrl C.uintptr_t

	closeMu sync.Mutex // serializes Close
	closed  atomic.Bool
}

// MigrationError is returned by Open when the database cannot be opened
// or migrated. Type is the core's result tag (for example
// "errorNotADatabase" for a wrong key), JSON the whole result.
type MigrationError struct {
	Type string
	JSON string
}

func (e *MigrationError) Error() string {
	return fmt.Sprintf("simplex: opening the database failed: %s: %s", e.Type, e.JSON)
}

// Open starts the core (once per process) and opens or creates the
// database. dbPrefix is a path prefix: the core uses dbPrefix+"_chat.db"
// and dbPrefix+"_agent.db". key encrypts the database ("" for none).
func Open(dbPrefix, key string, confirm Confirm) (*Chat, error) {
	initOnce.Do(func() { C.simplex_hs_init() })

	cPrefix := C.CString(dbPrefix)
	defer C.free(unsafe.Pointer(cPrefix))
	cKey := C.CString(key)
	defer C.free(unsafe.Pointer(cKey))
	cConfirm := C.CString(string(confirm))
	defer C.free(unsafe.Pointer(cConfirm))

	var ctrl C.uintptr_t
	res := takeString(C.simplex_migrate_init(cPrefix, cKey, cConfirm, &ctrl))
	var result struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(res), &result); err != nil {
		return nil, fmt.Errorf("simplex: bad result from chat_migrate_init: %q", res)
	}
	if result.Type != "ok" {
		return nil, &MigrationError{Type: result.Type, JSON: res}
	}
	return &Chat{ctrl: ctrl}, nil
}

// Send runs one command and returns the core's reply: a JSON object with
// "result" (a ChatResponse) or "error" (a ChatError). It blocks until the
// core replies; commands that use the network may take a while. A command
// with a NUL byte is an error (C strings would cut it off there).
func (c *Chat) Send(cmd string) ([]byte, error) {
	if c.closed.Load() {
		return nil, ErrClosed
	}
	if strings.ContainsRune(cmd, 0) {
		return nil, errors.New("simplex: command contains a NUL byte")
	}
	cCmd := C.CString(cmd)
	defer C.free(unsafe.Pointer(cCmd))
	return []byte(takeString(C.simplex_send_cmd(c.ctrl, cCmd))), nil
}

// RecvWait waits up to timeout for the next event and returns it as a
// JSON object with "result" (a ChatEvent) or "error" (a ChatError), or
// nil if none came. The timeout is cut to whole microseconds and capped
// at about 35 minutes.
func (c *Chat) RecvWait(timeout time.Duration) ([]byte, error) {
	if c.closed.Load() {
		return nil, ErrClosed
	}
	us := timeout.Microseconds()
	if us < 0 {
		us = 0
	}
	if us > math.MaxInt32 {
		us = math.MaxInt32
	}
	res := takeString(C.simplex_recv_msg_wait(c.ctrl, C.int(us)))
	if res == "" {
		return nil, nil
	}
	return []byte(res), nil
}

// Close closes the database. Stop the chat first (the APIStopChat
// command) if it was started. It does not wait for calls in progress;
// they may fail. Later calls return ErrClosed. If closing fails, Close
// can be called again (the core then prints "closeDBStore: already
// closed" to stdout for the part that did close). The core itself stays
// loaded until the process exits.
func (c *Chat) Close() error {
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed.Load() {
		return ErrClosed
	}
	if msg := takeString(C.simplex_close_store(c.ctrl)); msg != "" {
		return fmt.Errorf("simplex: closing the database failed: %s", msg)
	}
	c.closed.Store(true)
	return nil
}

// takeString copies a string the core allocated and frees it.
func takeString(s *C.char) string {
	if s == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}
