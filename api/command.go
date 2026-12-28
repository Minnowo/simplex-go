// The interface every generated command struct implements.
package api

// Command is a command to the SimpleX Chat core. The core takes commands
// as text, not JSON; CmdString writes that text from the command's fields.
type Command interface {
	// CmdString returns the command text, or an error if a field cannot
	// be written (for example a union whose Value is nil or Unlisted).
	CmdString() (string, error)
}
