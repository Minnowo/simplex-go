// Tests of the cgo layer against the real core.
package core_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/Minnowo/simplex-go/core"
)

func open(t *testing.T) *core.Chat {
	t.Helper()
	c, err := core.Open(filepath.Join(t.TempDir(), "test"), "", core.ConfirmYesUp)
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

// The core's handle is a GHC StablePtr, a small table index, not an
// address. Held in a Go pointer type it crashes the runtime ("invalid
// pointer found on stack") when a goroutine's stack grows around a cgo
// call. Many goroutines at different stack depths make that happen.
func TestHandleSurvivesStackGrowth(t *testing.T) {
	c := open(t)
	var wg sync.WaitGroup
	for i := 0; i < 400; i++ {
		wg.Add(1)
		go func(depth int) {
			defer wg.Done()
			recurse(t, c, depth)
		}(i % 50)
	}
	wg.Wait()
}

func recurse(t *testing.T, c *core.Chat, depth int) {
	var pad [64]byte
	if depth > 0 {
		recurse(t, c, depth-1)
		_ = pad
		return
	}
	if _, err := c.RecvWait(0); err != nil {
		t.Error(err)
	}
	if _, err := c.Send("/_get chats 1"); err != nil {
		t.Error(err)
	}
}

func TestSendRejectsNUL(t *testing.T) {
	c := open(t)
	if _, err := c.Send("/_get chats 1\x00 extra"); err == nil {
		t.Fatal("want an error for a command with a NUL byte")
	}
}

func TestWrongKeyIsAMigrationError(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "test")
	c, err := core.Open(prefix, "secret", core.ConfirmYesUp)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = core.Open(prefix, "wrong", core.ConfirmYesUp)
	var me *core.MigrationError
	if !asMigrationError(err, &me) || me.Type != "errorNotADatabase" {
		t.Fatalf("got %v, want a MigrationError errorNotADatabase", err)
	}
}

func asMigrationError(err error, target **core.MigrationError) bool {
	me, ok := err.(*core.MigrationError)
	if ok {
		*target = me
	}
	return ok
}
