// Runs every command of the API through the real core's command parser.
package api_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Minnowo/simplex-go/api"
	"github.com/Minnowo/simplex-go/client"
)

// knownRejections are cases the core rejects with this exact message for
// a reason other than the command text:
var knownRejections = map[string]string{
	// Checked when the command runs, after parsing (Commands.hs:
	// "APIShareChatMsgContent _ _ -> throwCmdError ...").
	"APIShareChatMsgContent/required": "sharing is only supported for public groups",
	// The parser needs a remote-control invitation signed with real keys,
	// which an example value cannot fake.
	"ConnectRemoteCtrl/required": "Failed reading: empty",
}

// Every command in commands_all_gen_test.go must write its text without
// error, and the core must parse that text. The core has no user and the
// chat is not started, so commands fail when they run (noActiveUser and
// the like) and nothing reaches the network; the core parses each command
// before it runs it, so a commandError means the text was rejected.
func TestCoreParsesEveryCommand(t *testing.T) {
	c, err := client.Open(client.Options{DBPrefix: filepath.Join(t.TempDir(), "test")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	seen := map[string]bool{}
	for _, tc := range allCommands {
		seen[tc.name[:len(tc.name)-len(suffix(tc.name))]] = true
		text, err := tc.cmd.CmdString()
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		_, err = c.SendText(text)
		msg, rejected := commandError(err)
		want, known := knownRejections[tc.name]
		switch {
		case rejected && (!known || msg != want):
			t.Errorf("%s: core rejected %s: %v", tc.name, text, err)
		case known && !rejected:
			t.Errorf("%s: listed in knownRejections but accepted; remove it", tc.name)
		}
	}
	if len(seen) != 75 {
		t.Errorf("tested %d commands, the schema has 75", len(seen))
	}
}

// suffix is the "/required" or "/all" part of a case name.
func suffix(name string) string {
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '/' {
			return name[i:]
		}
	}
	return ""
}

// commandError is the message of a commandError chat error, and whether
// err is one.
func commandError(err error) (string, bool) {
	var ce *client.Error
	if !errors.As(err, &ce) {
		return "", false
	}
	e, ok := ce.Err.Value.(*api.ChatErrorError)
	if !ok {
		return "", false
	}
	cmdErr, ok := e.ErrorType.Value.(*api.ChatErrorTypeCommandError)
	if !ok {
		return "", false
	}
	return cmdErr.Message, true
}
