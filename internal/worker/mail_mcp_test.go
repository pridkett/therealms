package worker

import (
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

func TestMCPMailSharesFirstEntryAndInboxWithNativeRulers(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 42, World: config.WorldID, Grant: "mail-controller", Play: true}
	owner := mcpOwner(caller)
	first := createTestRuler(t, ctx, client, owner, "West")
	second := createTestRuler(t, ctx, client, owner, "Iron")
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	var controller world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": first.ID, "copy_to_bbs": false}, &controller, false)

	args := map[string]any{"session_id": controller.SessionID}
	var preferences world.MailPreferences
	callRulerMCP(t, ctx, agent, "get_mail_preferences", args, &preferences, false)
	if preferences.FirstEntryRequired || preferences.CopyToBBS {
		t.Fatalf("MCP first-entry opt-out = %+v", preferences)
	}
	var firstPage world.MailPage
	callRulerMCP(t, ctx, agent, "read_inbox", args, &firstPage, false)
	if len(firstPage.Notices) != 1 || firstPage.Unread != 1 || !firstPage.Notices[0].Unread ||
		firstPage.Notices[0].Subject == "" || firstPage.Notices[0].Sender != "" || firstPage.Notices[0].Body != "" ||
		firstPage.Notices[0].CopyState != "" || !firstPage.Notices[0].ReceivedAt.IsZero() {
		t.Fatalf("MCP inbox = %+v", firstPage)
	}

	callRulerMCP(t, ctx, agent, "end_session", map[string]any{"session_id": controller.SessionID}, nil, false)
	yes := true
	native, err := client.StartSession(ctx, world.RulerRef{
		WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: second.ID,
		MailEntry: &world.MailEntryOptions{BoardID: caller.BoardID, PlayerID: caller.PlayerID, CopyToBBS: &yes},
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := client.ListMail(ctx, native, 0, 0)
	if err != nil || len(page.Notices) != 1 || page.Notices[0].Number != firstPage.Notices[0].Number {
		t.Fatalf("native ruler welcome = %+v, %v", page, err)
	}
	reader := caller
	reader.Play = false
	readOnly := connectRulerMCP(t, ctx, config.Socket, reader)
	callRulerMCP(t, ctx, readOnly, "read_message", map[string]any{"session_id": controller.SessionID, "number": firstPage.Notices[0].Number}, nil, true)
	page, err = client.ListMail(ctx, native, 0, 0)
	if err != nil || page.Unread != 1 {
		t.Fatalf("read-only call changed mail: %+v, %v", page, err)
	}
	var notice world.MailNotice
	callRulerMCP(t, ctx, agent, "read_message", map[string]any{
		"session_id": controller.SessionID, "number": firstPage.Notices[0].Number,
	}, &notice, false)
	if notice.Unread || notice.Body == "" || notice.Sender == "" || notice.CopyState != world.InGameOnly ||
		notice.ReceivedAt.IsZero() || notice.ReceivedAt.Second() != 0 || notice.ReceivedAt.Nanosecond() != 0 {
		t.Fatalf("MCP read notice = %+v", notice)
	}
	page, err = client.ListMail(ctx, native, 0, 0)
	if err != nil || page.Unread != 0 {
		t.Fatalf("account welcome read state did not carry to the native ruler: %+v, %v", page, err)
	}
	other := caller
	other.PlayerID, other.Grant = 43, "different-account"
	outsider := connectRulerMCP(t, ctx, config.Socket, other)
	callRulerMCP(t, ctx, outsider, "read_inbox", args, nil, true)
	caller.Grant = "different-grant"
	differentGrant := connectRulerMCP(t, ctx, config.Socket, caller)
	callRulerMCP(t, ctx, differentGrant, "read_inbox", args, nil, true)
}
