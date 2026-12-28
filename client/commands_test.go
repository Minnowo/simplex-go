// Tests of generated command text against the real core: each Go command
// value writes the expected text (covering every kind of syntax node and
// on/off default), and the core's own parser accepts that text.
package client_test

import (
	"testing"

	"github.com/Minnowo/simplex-go/api"
)

func ptr[T any](v T) *T { return &v }

var textMsg = []api.ComposedMessage{{MsgContent: api.MsgContent{Value: &api.MsgContentText{Text: "hi"}}}}

// textCases are commands and the text they must write. Mentions is left
// nil on purpose: required maps must be written as {} (the core rejects
// null).
var textCases = []struct {
	name string
	cmd  api.Command
	want string
}{
	{"send direct", api.APISendMessages{SendRef: api.ChatRef{ChatType: api.ChatTypeDirect, ChatId: 1}, ComposedMessages: textMsg},
		`/_send @1 json [{"msgContent":{"type":"text","text":"hi"},"mentions":{}}]`},
	{"send group scope live ttl", api.APISendMessages{
		SendRef:     api.ChatRef{ChatType: api.ChatTypeGroup, ChatId: 7, ChatScope: &api.GroupChatScope{Value: &api.GroupChatScopeMemberSupport{GroupMemberId_: ptr(int64(5))}}},
		LiveMessage: true, Ttl: ptr(int64(60)), ComposedMessages: textMsg},
		`/_send #7(_support:5) live=on ttl=60 json [{"msgContent":{"type":"text","text":"hi"},"mentions":{}}]`},
	{"update item nil mentions", api.APIUpdateChatItem{
		ChatRef: api.ChatRef{ChatType: api.ChatTypeDirect, ChatId: 1}, ChatItemId: 1,
		UpdatedMessage: api.UpdatedMessage{MsgContent: api.MsgContent{Value: &api.MsgContentText{Text: "x"}}}},
		`/_update item @1 1 json {"msgContent":{"type":"text","text":"x"},"mentions":{}}`},
	{"delete items join", api.APIDeleteChatItem{ChatRef: api.ChatRef{ChatType: api.ChatTypeDirect, ChatId: 3}, ChatItemIds: []int64{10, 11}, DeleteMode: api.CIDeleteModeBroadcast},
		`/_delete item @3 10,11 broadcast`},
	{"delete chat notify off (default true)", api.APIDeleteChat{ChatRef: api.ChatRef{ChatType: api.ChatTypeGroup, ChatId: 2}, ChatDeleteMode: api.ChatDeleteMode{Value: &api.ChatDeleteModeFull{Notify: false}}},
		`/_delete #2 full notify=off`},
	{"delete chat notify on (default true)", api.APIDeleteChat{ChatRef: api.ChatRef{ChatType: api.ChatTypeGroup, ChatId: 2}, ChatDeleteMode: api.ChatDeleteMode{Value: &api.ChatDeleteModeFull{Notify: true}}},
		`/_delete #2 full`},
	{"delete chat messages", api.APIDeleteChat{ChatRef: api.ChatRef{ChatType: api.ChatTypeGroup, ChatId: 2}, ChatDeleteMode: api.ChatDeleteMode{Value: &api.ChatDeleteModeMessages{}}},
		`/_delete #2 messages`},
	{"get chat last search", api.APIGetChat{ChatRef: api.ChatRef{ChatType: api.ChatTypeDirect, ChatId: 1}, ChatPagination: api.ChatPagination{Value: &api.ChatPaginationLast{Count: 20}}, Search: ptr("hello")},
		`/_get chat @1 count=20 search=hello`},
	{"get chat before content", api.APIGetChat{ChatRef: api.ChatRef{ChatType: api.ChatTypeLocal, ChatId: 4}, ContentTag: ptr(api.MsgContentTagImage), ChatPagination: api.ChatPagination{Value: &api.ChatPaginationBefore{ChatItemId: 30, Count: 10}}},
		`/_get chat *4 content=image before=30 count=10`},
	{"*bool unset", api.APICreateMyAddress{UserId: 1}, `/_address 1`},
	{"*bool false", api.APICreateMyAddress{UserId: 1, PqRatchet: ptr(false)}, `/_address 1 pq_ratchet=off`},
	{"*bool true", api.APICreateMyAddress{UserId: 1, PqRatchet: ptr(true)}, `/_address 1 pq_ratchet=on`},
	{"several on/off and optional path", api.ReceiveFile{FileId: 1, UserApprovedRelays: true, StoreEncrypted: ptr(true), FileInline: ptr(false), FilePath: ptr("/tmp/x")},
		`/freceive 1 approved_relays=on encrypt=on inline=off /tmp/x`},
	{"bool, null default", api.APIBlockMembersForAll{GroupId: 1, GroupMemberIds: []int64{2, 3}, Blocked: false},
		`/_block #1 2,3 blocked=off`},
	// Last: it deletes the user, so later commands fail (not to parse).
	{"optional json", api.APIDeleteUser{UserId: 1, DelSMPQueues: true, ViewPwd: ptr("pw")},
		`/_delete user 1 del_smp=on "pw"`},
}

func TestCommandTextIsAcceptedByTheCore(t *testing.T) {
	c := open(t)
	createUser(t, c, "alice")
	for _, tc := range textCases {
		got, err := tc.cmd.CmdString()
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s:\ngot  %s\nwant %s", tc.name, got, tc.want)
		}
		if _, err := c.Send(tc.cmd); chatErrorType(err) == "commandError" {
			t.Errorf("%s: core rejected %s: %v", tc.name, got, err)
		}
	}
}

// A zero ChatType is not a listed value: writing it is an error rather
// than a command without its "@".
func TestZeroEnumIsNotWritten(t *testing.T) {
	_, err := api.APISendMessages{SendRef: api.ChatRef{ChatId: 1}, ComposedMessages: textMsg}.CmdString()
	if err == nil {
		t.Fatal("want an error")
	}
}
