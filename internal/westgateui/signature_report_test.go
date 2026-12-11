package westgateui

import (
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestTanneryReportNamesWhoWasSaved(t *testing.T) {
	scene := world.WestgateScene{Site: expedition.TannerySite, Title: "Cinder Tannery", Result: &expedition.Result{
		Outcome: expedition.Departed, CrewSaved: 1, Rescued: []string{"Sella"}, FoesSlain: true,
	}}
	menu := resultMenu(scene)
	if menu.Title != "Cinder Tannery: mission complete" || !strings.Contains(menu.Info[0], "Sella steps out") ||
		!strings.Contains(menu.Info[0], "does not rise again") {
		t.Fatalf("the tannery report lost its ending: %q %q", menu.Title, menu.Info)
	}
	scene.Result.FoesSlain = false
	if info := resultMenu(scene).Info[0]; !strings.HasPrefix(info, "Sella stumbles") || strings.Contains(info, "{who}") {
		t.Fatalf("an escape should read differently from a kill: %q", info)
	}
	scene.Result = &expedition.Result{Outcome: expedition.Withdrew, Lost: []string{"Tovis"}, Rescued: []string{"Mara"}}
	scene.Site, scene.Title = expedition.FerrySite, "Bellwater Ferry Fort"
	info := resultMenu(scene).Info
	if info[0] != "Brought to safety: Mara." || !strings.HasPrefix(info[1], "Tovis never") {
		t.Fatalf("a partial rescue should name both people: %q", info)
	}
}

func TestTrollRiseStopsPlayWithANotice(t *testing.T) {
	b := &board{}
	b.startAnimation([]expedition.Event{{Kind: "troll_rose", Actor: "vat-troll", Text: "It is on its feet again."}})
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
