// Tests of command text: the same cases as simplex-json-schema's render
// tests (tests/render), whose texts the core's own parser accepts. JSON
// parts differ only in key order (Go writes struct fields in schema order;
// the core reads either). client's tests send these texts to the real core.
package api_test

import (
	"encoding/json"
	"testing"

	"github.com/Minnowo/simplex-go/api"
)

// renderCase is a command decoded from its parameters as JSON, and the
// text it must write.
type renderCase struct {
	name   string
	cmd    api.Command
	params string
	want   string
}

var renderCases = []renderCase{
	{
		name:   "send-direct",
		cmd:    &api.APISendMessages{},
		params: `{"sendRef":{"chatType":"direct","chatId":1},"liveMessage":false,"signMessages":false,"composedMessages":[{"msgContent":{"type":"text","text":"hi"},"mentions":{}}]}`,
		want:   `/_send @1 json [{"msgContent":{"type":"text","text":"hi"},"mentions":{}}]`,
	},
	{
		name:   "send-group-scope",
		cmd:    &api.APISendMessages{},
		params: `{"sendRef":{"chatType":"group","chatId":7,"chatScope":{"type":"memberSupport","groupMemberId_":5}},"liveMessage":true,"ttl":60,"signMessages":false,"composedMessages":[{"msgContent":{"type":"text","text":"hi"},"mentions":{}}]}`,
		want:   `/_send #7(_support:5) live=on ttl=60 json [{"msgContent":{"type":"text","text":"hi"},"mentions":{}}]`,
	},
	{
		name:   "delete-items",
		cmd:    &api.APIDeleteChatItem{},
		params: `{"chatRef":{"chatType":"direct","chatId":3},"chatItemIds":[10,11],"deleteMode":"broadcast"}`,
		want:   `/_delete item @3 10,11 broadcast`,
	},
	{
		name:   "delete-chat-full",
		cmd:    &api.APIDeleteChat{},
		params: `{"chatRef":{"chatType":"group","chatId":2},"chatDeleteMode":{"type":"full","notify":false}}`,
		want:   `/_delete #2 full notify=off`,
	},
	{
		name:   "delete-chat-messages",
		cmd:    &api.APIDeleteChat{},
		params: `{"chatRef":{"chatType":"group","chatId":2},"chatDeleteMode":{"type":"messages"}}`,
		want:   `/_delete #2 messages`,
	},
	{
		name:   "get-chat",
		cmd:    &api.APIGetChat{},
		params: `{"chatRef":{"chatType":"direct","chatId":1},"chatPagination":{"type":"last","count":20},"search":"hello"}`,
		want:   `/_get chat @1 count=20 search=hello`,
	},
	{
		name:   "get-chat-before",
		cmd:    &api.APIGetChat{},
		params: `{"chatRef":{"chatType":"local","chatId":4},"contentTag":"image","chatPagination":{"type":"before","chatItemId":30,"count":10}}`,
		want:   `/_get chat *4 content=image before=30 count=10`,
	},
}

func TestCommandText(t *testing.T) {
	for _, tc := range renderCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := json.Unmarshal([]byte(tc.params), tc.cmd); err != nil {
				t.Fatal(err)
			}
			got, err := tc.cmd.CmdString()
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestCommandTextWithoutRequiredUnionValue(t *testing.T) {
	cmd := api.APIDeleteChat{ChatRef: api.ChatRef{ChatType: api.ChatTypeDirect, ChatId: 1}}
	if _, err := cmd.CmdString(); err == nil {
		t.Fatal("want an error for a ChatDeleteMode with no value")
	}
}

func TestCommandTextNeedsFieldTheSyntaxWrites(t *testing.T) {
	cmd := api.APIConnectPlan{UserId: 1, ResolveMode: api.PlanResolveModeAllGroups}
	if _, err := cmd.CmdString(); err == nil {
		t.Fatal("want an error: connectTarget is optional in the schema but written by the syntax")
	}
}
