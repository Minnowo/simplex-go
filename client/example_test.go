// The README's example, compiled and run by "make test" against the real
// core (offline: it starts and stops the chat without connecting to
// anyone).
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
