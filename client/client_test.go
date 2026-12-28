// Tests of the client against the real core (offline: the chat is
// started, but nothing here needs a SimpleX server).
package client_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Minnowo/simplex-go/api"
	"github.com/Minnowo/simplex-go/client"
)

func open(t *testing.T) *client.Client {
	t.Helper()
	c, err := client.Open(client.Options{DBPrefix: filepath.Join(t.TempDir(), "test")})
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

// chatErrorType is the ChatErrorType tag of a client error, or "".
func chatErrorType(err error) string {
	var ce *client.Error
	if !errors.As(err, &ce) {
		return ""
	}
	if e, ok := ce.Err.Value.(*api.ChatErrorError); ok {
		return e.ErrorType.Tag()
	}
	return ""
}

func createUser(t *testing.T, c *client.Client, name string) *api.User {
	t.Helper()
	resp, err := c.Send(api.CreateActiveUser{NewUser: api.NewUser{Profile: &api.Profile{DisplayName: name}}})
	if err != nil {
		t.Fatal(err)
	}
	u, ok := resp.Value.(*api.ChatResponseActiveUser)
	if !ok {
		t.Fatalf("reply is %T, want *api.ChatResponseActiveUser", resp.Value)
	}
	return &u.User
}

func TestNoActiveUserIsATypedError(t *testing.T) {
	c := open(t)
	_, err := c.Send(api.ShowActiveUser{})
	if got := chatErrorType(err); got != "noActiveUser" {
		t.Fatalf("got error %v (type %q), want noActiveUser", err, got)
	}
}

func TestCreateAndShowUser(t *testing.T) {
	c := open(t)
	created := createUser(t, c, "alice")
	if created.Profile.DisplayName != "alice" {
		t.Fatalf("created %q", created.Profile.DisplayName)
	}
	resp, err := c.Send(api.ShowActiveUser{})
	if err != nil {
		t.Fatal(err)
	}
	u, ok := resp.Value.(*api.ChatResponseActiveUser)
	if !ok || u.User.UserId != created.UserId {
		t.Fatalf("got %T %+v", resp.Value, resp.Value)
	}
}

// The check used by the command tests works: a broken command is a
// commandError.
func TestBrokenCommandIsACommandError(t *testing.T) {
	c := open(t)
	createUser(t, c, "alice")
	if _, err := c.SendText(`/_delete #2 full notify=maybe`); chatErrorType(err) != "commandError" {
		t.Fatalf("got %v, want a commandError", err)
	}
}

func TestStartAndStopChat(t *testing.T) {
	c := open(t)
	createUser(t, c, "alice")
	start := api.StartChat{MainApp: true}
	if text, err := start.CmdString(); err != nil || text != "/_start main=on snd_files=off" {
		t.Fatalf("StartChat text %q, %v", text, err)
	}
	resp, err := c.Send(start)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Tag() != "chatStarted" && resp.Tag() != "chatRunning" {
		t.Fatalf("StartChat replied %q", resp.Tag())
	}
	resp, err = c.Send(api.APIStopChat{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Tag() != "chatStopped" {
		t.Fatalf("APIStopChat replied %q", resp.Tag())
	}
}

func TestCloseTwice(t *testing.T) {
	c, err := client.Open(client.Options{DBPrefix: filepath.Join(t.TempDir(), "test")})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err == nil {
		t.Fatal("second Close: want an error")
	}
	if _, ok := <-c.Events(); ok {
		t.Fatal("Events not closed")
	}
}
