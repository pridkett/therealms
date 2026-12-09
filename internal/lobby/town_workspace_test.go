package lobby

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

func TestTownWorkspacePaintsDistinctProjectArtAndSharedResourceStrip(t *testing.T) {
	menu := screen.Menu{Title: "Construction", Subtitle: "Westgate", Items: []screen.Item{{Key: '1', Label: "Project"}, {Key: 'B', Label: "Back"}}}
	stores := town.Goods{Grain: 16, Timber: 12, Stone: 8, Gold: 120}
	cost := town.Goods{Timber: 8, Stone: 6, Gold: 80}
	for _, size := range []image.Point{image.Pt(352, 240), image.Pt(640, 384), image.Pt(1304, 768)} {
		render := func(art string) adventureMenuFrame {
			items := adventureMenu{Menu: menu, focused: 0, visible: []int{0, 1}}
			return paintTownWorkspace(&items, size, stores, townPreview{title: "Project", art: art, cost: &cost,
				notes: []string{"Shows the cost and the next available work day."}})
		}
		infirmary, barracks := render("infirmary"), render("barracks")
		if infirmary.details.Empty() || len(infirmary.controls) != 2 || infirmary.noteCapacity == 0 {
			t.Fatalf("workspace controls do not fit %v", size)
		}
		pixelsDiffer := false
		for y := 0; y < size.Y; y++ {
			for x := 0; x < size.X; x++ {
				if infirmary.At(x, y) == barracks.At(x, y) {
					continue
				}
				if !image.Pt(x, y).In(infirmary.details) {
					t.Fatalf("changing project art changed the shared surfaces at %d,%d at %v", x, y, size)
				}
				pixelsDiffer = true
			}
		}
		if !pixelsDiffer {
			t.Fatalf("infirmary and barracks show identical art at %v", size)
		}
	}
}

func TestTownQueuePreviewSeparatesFundedWorkFromAvailableProjects(t *testing.T) {
	projects := town.Catalog()
	when := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	view := world.TownView{CampaignTime: when, Projects: projects, State: town.State{
		Stores: town.Goods{Timber: 80, Stone: 80, Gold: 350}, Households: 12, Citizens: 12,
		Completed: []string{"guild-extension"},
	}}
	if notes := strings.Join(townQueueNotes(view, ""), " "); !strings.Contains(notes, "Add a project") || !strings.Contains(notes, "Guild extension") {
		t.Fatalf("empty queue did not show the next action and completed work: %q", notes)
	}
	if err := view.State.Fund("infirmary", when); err != nil {
		t.Fatal(err)
	}
	if err := view.State.Fund("barracks", when); err != nil {
		t.Fatal(err)
	}
	view.State.Queue[0].WorkLeft = 24
	first := townProjectPreview(view, projects[0], false)
	next := townProjectPreview(view, projects[1], false)
	if !first.paid || !next.paid || !strings.Contains(strings.Join(first.notes, " "), "In progress · 24 of 48") ||
		!strings.Contains(strings.Join(next.notes, " "), "Next · 0 of 24") || !strings.Contains(strings.Join(next.notes, " "), "Estimated completion Dec 11") {
		t.Fatalf("funded previews = %+v and %+v", first, next)
	}
	quoted := townProjectPreview(view, projects[2], false)
	if quoted.paid || !strings.Contains(strings.Join(quoted.notes, " "), "Estimated completion Dec 12") {
		t.Fatalf("quote did not schedule behind both jobs: %+v", quoted)
	}
}
