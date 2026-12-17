package lobby

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/world"
)

func TestOperatorStatusSeparatesScheduledMovementFromActivePolicy(t *testing.T) {
	rollover := time.Date(2026, time.December, 9, 0, 0, 0, 0, time.UTC)
	status := world.OperatorStatus{
		Calendar: world.Calendar{
			BoardDay: "2026-12-09", BoardZone: "UTC", BoardReset: "00:00",
			LastRollover: rollover, NextRollover: rollover.Add(24 * time.Hour), CampaignTime: rollover.Add(18 * time.Hour),
		},
		MovementRules:     world.MovementRules{DailyHexes: 8, UnitsPerHex: 12},
		NextMovementRules: &world.MovementRules{DailyHexes: 6, UnitsPerHex: 11, EffectiveOn: "2026-12-10"},
		PendingCampaign:   4,
		OverdueCampaign:   2,
		Controllers:       []world.ControllerInfo{{RulerName: "Zildorf", BoardDay: "2026-12-09", StartedAt: rollover}},
		ContentPacks:      []world.ContentPackStatus{{Namespace: "westgate", Version: "1.2.0", Rules: "1.0.0"}},
	}
	for _, size := range []image.Point{image.Pt(640, 400), image.Pt(1400, 800)} {
		frame := paintWorldStatus(size, 'B', status, "Westgate")
		statusText := strings.Join(frame.text, "\n")
		for _, label := range []string{
			"Current movement 96 units per day, with a maximum of 12",
			"Movement from board day 2026-12-10 will grant 66 units per day, with a maximum of 11",
			"Campaign effects 4 pending, 2 overdue", "Active controllers 1", "Zildorf", "Content pack westgate 1.2.0",
		} {
			if !strings.Contains(statusText, label) {
				t.Errorf("world status at %v omits %q", size, label)
			}
		}
		assertOperatorControls(t, frame, "DB")
	}
}

func TestOperatorMailBoardIDIsInConnectionDetails(t *testing.T) {
	const boardID = "FT356PZKLPLOCBAPIRFATZ2EBA"
	status := world.MailDiagnostics{
		Binding: doormail.Binding{BoardID: boardID, InstallationID: "westgate", State: doormail.MissingBinding},
		Pending: 4, Failed: 2, Message: "Assign a service identity to this installation in Afterbaud → Doors.",
	}
	for _, size := range []image.Point{image.Pt(640, 400), image.Pt(1400, 800)} {
		frame := paintOperatorMail(size, 'T', status, "Westgate", "Test delivered to your mailbox (message 7).", false)
		text := strings.Join(frame.text, "\n")
		if strings.Contains(text, boardID) || !strings.Contains(text, "Test delivered to your mailbox (message 7).") {
			t.Errorf("unexpected mail content at %v:\n%s", size, text)
		}
		assertOperatorControls(t, frame, "CTRDB")
	}
	text := strings.Join(operatorMailDetails(status, "connection-fallback"), "\n")
	for _, label := range []string{"BBS board ID " + boardID, "Door installation ID westgate", "same stored database keeps its ID"} {
		if !strings.Contains(text, label) {
			t.Errorf("mail details omit %q: %s", label, text)
		}
	}
}

func assertOperatorControls(t *testing.T, frame founderFrame, keys string) {
	t.Helper()
	if len(keys) != len(frame.order) || len(keys) != len(frame.controls) {
		t.Fatalf("expected controls for %s, got %v", keys, frame.order)
	}
	for i, key := range []byte(keys) {
		box := frame.controls[i].box
		center := box.Min.Add(box.Size().Div(2))
		if hit, ok := frame.hit(center); !ok || hit.action != door.Key(key) || !box.In(frame.Bounds()) {
			t.Errorf("control %c at %v does not point to a visible target", key, box)
		}
	}
}
