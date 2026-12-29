# simplex-go

A Go binding for [SimpleX Chat](https://simplex.chat). It runs the SimpleX
core inside your Go program through cgo (no `simplex-chat` CLI and no
WebSocket), with typed Go structs for every type, reply, event and
command of the bot API.

The API is generated from
[simplex-json-schema](https://github.com/Minnowo/simplex-json-schema),
pinned as a git submodule. This version is for SimpleX core **7.1.7.0**
(`api.CoreVersion`).

License: AGPL-3.0, like the SimpleX core it links.

## Example

This is `client/example_test.go`, which `make test` compiles and runs
against the real core, checking its output. It opens a database, creates
a user, starts and stops the chat:

```go
package client_test

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/Minnowo/simplex-go/api"
	"github.com/Minnowo/simplex-go/client"
)

func Example() {
	dir, err := os.MkdirTemp("", "simplex-example-")
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			log.Print(err)
		}
	}()

	c, err := client.Open(client.Options{DBPrefix: filepath.Join(dir, "bot")})
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := c.Close(); err != nil {
			log.Print(err)
		}
	}()

	// A new database has no user: ShowActiveUser fails with the chat
	// error "noActiveUser" (a *client.Error), so create one.
	resp, err := c.Send(api.ShowActiveUser{})
	if err != nil {
		resp, err = c.Send(api.CreateActiveUser{NewUser: api.NewUser{
			Profile: &api.Profile{DisplayName: "bot"},
		}})
		if err != nil {
			log.Fatal(err)
		}
	}
	user := resp.Value.(*api.ChatResponseActiveUser).User
	fmt.Println("user:", user.Profile.DisplayName)

	if _, err := c.Send(api.StartChat{MainApp: true}); err != nil {
		log.Fatal(err)
	}

	// A bot would now read events until it exits:
	//
	//	for ev := range c.Events() {
	//		if ev.Err != nil {
	//			log.Print(ev.Err)
	//			continue
	//		}
	//		switch e := ev.Event.Value.(type) {
	//		case *api.ChatEventNewChatItems:
	//			fmt.Println("got", len(e.ChatItems), "items")
	//		}
	//	}

	resp, err = c.Send(api.APIStopChat{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("reply:", resp.Tag())
	// Output:
	// user: bot
	// reply: chatStopped
}
```

1. Replies are `api.ChatResponse`, events `api.ChatEvent`. Both are
   unions: switch on `.Value` (one pointer type per member).
2. Every union has an `...Unlisted` member for tags the schema does not
   list (the core sends some undocumented ones); its `Raw` field holds
   the JSON.
3. `client.SendText` runs a command given as text, for commands the API
   does not list.
4. `api.NewCommand("APIGetChats")` returns a new, empty command struct
   by its schema name, so a server can decode a command's parameters
   from JSON and `Send` it. Plain `json.Unmarshal` ignores unknown and
   misspelled fields; a `json.Decoder` with `DisallowUnknownFields`
   rejects them.
5. `api.Schema` holds the schema document this version was generated
   from, so other generators (for example of TypeScript types) use the
   exact same API version.

## Using it in your program

Needs Linux (amd64 or arm64) with glibc 2.34 or newer (Debian 12+,
Ubuntu 22.04+), and the system libraries OpenSSL 3, GMP and zlib
(`libssl3`, `libgmp10`, `zlib1g` on Debian), plus a C compiler for cgo.

1. Add the module: `go get github.com/Minnowo/simplex-go`
2. Download the prebuilt core (about 50 MB, 250 MB unpacked; the sha256
   is checked):
   `go run github.com/Minnowo/simplex-go/cmd/simplex-libs -dir libs`
3. Build with cgo pointed at it:

   ```
   export CGO_LDFLAGS="$(go run github.com/Minnowo/simplex-go/cmd/simplex-libs -dir libs -ldflags)"
   go build ./...
   ```

   The flags add an rpath to the absolute `libs` path, so the program
   finds the libraries when run on the same machine. To ship it, copy the
   `libs` folder with the binary and link with `-Wl,-rpath,$ORIGIN/libs`
   instead.

## Developing

Needs only Docker and make; everything runs in containers, with caches
in `.docker-home/`.

1. Clone with the submodule:
   `git clone --recurse-submodules https://github.com/Minnowo/simplex-go.git`
2. `make check`: ASCII check, gofmt, generated code up to date, lint,
   build, and the tests (offline). Against the real core, every one of
   the 75 commands is written from generated example values and must
   pass the core's own command parser.
3. `make test-live`: two cores in one process connect through SimpleX's
   preset servers and exchange a message (needs internet).
4. `make generate` after changing the generator or moving the schema
   submodule; commit the regenerated `api/*_gen.go` and
   `api/schema_gen.json`.

## How it fits together

| Package             | What it does                                                    |
|---------------------|-----------------------------------------------------------------|
| `api`               | generated types, unions and commands (`CmdString` writes the    |
|                     | command text the core parses), `NewCommand`, `Schema`           |
| `core`              | cgo: open the database, send command text, receive events       |
| `client`            | typed `Send`, `Events`, `Close` over `core`                     |
| `cmd/simplex-gen`   | the generator (schema -> `api/*_gen.go`, `api/schema_gen.json`) |
| `cmd/simplex-libs`  | downloads the pinned core libraries                             |
