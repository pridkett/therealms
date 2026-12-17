package worker

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestJointWestgatePublishesOnlyToItsIndependentPursuersAfterRestart(t *testing.T) {
	// Leave the BBS transport offline and verify the durable outbound copy. The
	// Afterbaud transport and ambiguous-delivery replay have their own tests.
	t.Setenv("RENEGADE_MAIL_SOCKET", "")
	t.Setenv("RENEGADE_MAIL_CREDENTIAL", "")
	t.Setenv("RENEGADE_SERVICE_CONTEXT_JSON", "")
	fixture, lead, guest := startSharedWestgateFixture(t)
	_, finisher := stageSharedWestgateCompletion(t, fixture.config, lead, guest)
	client, stop, ctx := runTimedWorld(t, fixture.config)

	const subject = "A joint company completed the Westgate rescue"
	find := func(client *world.Client, scope world.Scope) []world.MailNotice {
		t.Helper()
		page, err := client.ListMail(t.Context(), scope, 0, 20)
		if err != nil {
			t.Fatal(err)
		}
		var notices []world.MailNotice
		for _, notice := range page.Notices {
			if notice.Subject == subject {
				notices = append(notices, notice)
			}
		}
		return notices
	}
	type viewer struct {
		scope world.Scope
		want  world.MailCopyState
	}
	viewers := []viewer{{scope: lead}, {scope: guest}}
	for _, player := range []struct {
		id            int64
		name          string
		pursues, copy bool
		want          world.MailCopyState
	}{
		{51, "Mara", true, true, world.CopyPending},
		{52, "Ilen", true, false, world.InGameOnly},
		{53, "Neri", false, true, ""},
	} {
		owner := world.OwnerRef{WorldID: fixture.config.WorldID, OwnerID: world.BBSOwnerID("board", player.id)}
		ruler := createTestRuler(t, ctx, client, owner, player.name)
		scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID,
			MailEntry: &world.MailEntryOptions{BoardID: "board", PlayerID: player.id, CopyToBBS: &player.copy}})
		if err != nil {
			t.Fatal(err)
		}
		if player.pursues {
			if _, err := client.StartWestgate(ctx, world.WestgateStart{Scope: scope, CommandID: "watch-the-site",
				Approach: expedition.ApproachGallery, PartySize: 1}); err != nil {
				t.Fatal(err)
			}
		}
		viewers = append(viewers, viewer{scope: scope, want: player.want})
	}
	before, err := client.Westgate(ctx, guest)
	if err != nil {
		t.Fatal(err)
	}
	command := world.WestgateOrder{Scope: guest, CommandID: "settle-joint-rescue", Revision: before.Revision,
		Order: expedition.Command{Kind: expedition.Leave, Actor: finisher}}
	result, err := client.OrderWestgate(ctx, command)
	if err != nil || result.Scene.Result == nil || !result.Scene.Result.FreightReady {
		t.Fatalf("guest settlement = %+v, %v", result.Scene.Result, err)
	}
	if replay, err := client.OrderWestgate(ctx, command); err != nil || !reflect.DeepEqual(replay, result) {
		t.Fatalf("joint command replay changed its receipt: %+v, %v", replay.Scene.Result, err)
	}
	for _, scope := range []world.Scope{lead, guest} {
		site, err := client.WestgateSiteStatus(ctx, scope)
		if err != nil || len(site.Claims) != 1 {
			t.Fatalf("settled claim for %s = %+v, %v", scope.RulerID, site.Claims, err)
		}
		claim := site.Claims[0]
		xp := 0
		for _, award := range claim.Awards {
			xp += award.MissionXP
		}
		if claim.LeadRulerID != lead.RulerID || claim.BoardDay != lead.BoardDay ||
			claim.FirstFreight != (scope == lead) || xp != expedition.WestgateMissionXP {
			t.Fatalf("wrong ownership or same-day award for %s: %+v", scope.RulerID, claim)
		}
	}
	for _, viewer := range viewers {
		if notices := find(client, viewer.scope); len(notices) > 0 {
			t.Fatalf("joint notice reached %s before rollover: %+v", viewer.scope.RulerID, notices)
		}
		if err := client.EndSession(ctx, viewer.scope); err != nil {
			t.Fatal(err)
		}
	}
	status, err := client.OperatorStatus(ctx, fixture.config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	reset := status.Calendar.NextRollover
	stop()
	fixture.config.Now = func() time.Time { return reset.Add(time.Second) }
	for range 2 {
		client, stop, ctx := runTimedWorld(t, fixture.config)
		for _, viewer := range viewers {
			notices := find(client, viewer.scope)
			if viewer.want == "" {
				if len(notices) != 0 {
					t.Fatalf("unaddressed ruler %s received a joint notice: %+v", viewer.scope.RulerID, notices)
				}
				continue
			}
			if len(notices) != 1 || notices[0].CopyState != viewer.want || !notices[0].ReceivedAt.Equal(reset) {
				t.Fatalf("rollover notices for %s = %+v, want one %s", viewer.scope.RulerID, notices, viewer.want)
			}
			notice, err := client.ReadMail(ctx, viewer.scope, notices[0].Number)
			if err != nil || !strings.Contains(notice.Body, "Test ruler, Isha") {
				t.Fatalf("rollover notice missed the joint witnesses: %+v, %v", notice, err)
			}
		}
		stop()
	}
}
