package westgateui

import (
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestReportTellsThePacksEnding(t *testing.T) {
	scene := world.WestgateScene{Site: expedition.TannerySite, Title: "Cinder Tannery", Result: &expedition.Result{
		Outcome: expedition.Departed, CrewSaved: 1, Headline: "Cinder Tannery: mission complete",
		Story: []string{"Sella steps out through the smoke."},
	}}
	menu := resultMenu(scene)
	if menu.Title != "Cinder Tannery: mission complete" || menu.Info[0] != "Sella steps out through the smoke." {
		t.Fatalf("the report should use the pack's ending: %q %q", menu.Title, menu.Info)
	}
	scene.Result = &expedition.Result{Outcome: expedition.Departed, CrewSaved: 1}
	if info := resultMenu(scene).Info; info[0] != "People brought to safety: 1" {
		t.Fatalf("an older report should still read: %q", info)
	}
}

func TestTitledEventStopsPlayWithANotice(t *testing.T) {
	b := &board{}
	b.startAnimation([]expedition.Event{{Kind: "troll_rose", Actor: "vat-troll", Title: "The vat troll rises", Text: "It is on its feet again."}})
	if b.menuKind != "notice" || b.notice[0] != "The vat troll rises" {
		t.Fatalf("the troll's rise should open a notice: %q %q", b.menuKind, b.notice)
	}
	title, lines, next := b.textDialog()
	if title != "The vat troll rises" || len(lines) != 1 || next != "Continue" {
		t.Fatalf("unexpected notice: %q %q %q", title, lines, next)
	}
	if line := experienceLine(founder.Experience{Numerator: 60, Denominator: 1}, founder.Experience{}); strings.Contains(line, "mission") {
		t.Fatalf("an unpaid mission bonus should not be mentioned: %q", line)
	}
}
