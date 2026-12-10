package lobby

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
)

func TestAdventureMenuPreservesTimedMenuChoices(t *testing.T) {
	menu := adventureMenu{
		Menu: screen.Menu{
			Title: "Camp",
			Info:  []string{strings.Repeat("The camp ledger lists the party's provisions. ", 35)},
			Items: []screen.Item{
				{Key: 'C', Label: "Continue camping"},
				{Key: 'R', Label: "Rest", Disabled: true, Detail: "No provisions."},
				{Key: '1', Hidden: true},
				{Key: 'B', Label: "Back"},
			},
			RequireSelection: true,
		},
		visible: []int{0, 1, 3},
		focused: -1,
	}
	viewport := screen.CanvasViewport{Cells: image.Pt(80, 25), Pixels: image.Pt(640, 400)}
	frame := menu.paint(viewport.Pixels)
	if got := len(frame.controls); got != 2 {
		t.Fatalf("clickable rows = %d, want 2", got)
	}
	if _, done, _ := menu.read(door.KeyEnter, viewport, frame); done {
		t.Fatal("Enter selected a menu with no focus")
	}
	if _, done, _ := menu.read('r', viewport, frame); done {
		t.Fatal("the disabled rest action accepted its shortcut")
	}
	if index, done, _ := menu.read('1', viewport, frame); index != 2 || !done {
		t.Fatalf("hidden shortcut resolved to index %d, accepted %t", index, done)
	}
	if _, _, redraw := menu.read(door.KeyTab, viewport, frame); !redraw || menu.noteOffset == 0 {
		t.Fatal("Tab did not advance through long briefing notes")
	}
	menu.read(door.KeyDown, viewport, frame)
	menu.read(door.KeyDown, viewport, frame)
	if index, done, _ := menu.read(door.KeyEnter, viewport, frame); index != 3 || !done {
		t.Fatalf("Enter resolved to index %d, accepted %t, after passing the disabled row", index, done)
	}
}

func TestAdventureMenuExplainsUnfocusedPreview(t *testing.T) {
	menu := adventureMenu{
		Menu: screen.Menu{
			Title: "Choose your town",
			Info:  []string{"A ruler’s town is permanent: it can’t be changed later."},
			Items: []screen.Item{
				{Key: '1', Label: "Westgate Ford (stone)", Detail: "farmland, 4 hexes to a market."},
				{Key: 'B', Label: "Back"},
			},
		},
		visible: []int{0, 1},
		focused: -1,
	}
	heading, notes := menu.preview(menu.focusedItem())
	if heading != "Nothing selected" || len(notes) != 2 || notes[0] != unfocusedHint || !strings.Contains(notes[1], "permanent") {
		t.Fatalf("unfocused preview = %q %q", heading, notes)
	}
	menu.focused = 0
	heading, notes = menu.preview(menu.focusedItem())
	if heading != "Westgate Ford (stone)" || notes[0] != "farmland, 4 hexes to a market." || slices.Contains(notes, unfocusedHint) {
		t.Fatalf("focused preview = %q %q", heading, notes)
	}
	// The unfocused preview still paints at the smallest Kitty layout.
	menu.focused = -1
	if frame := menu.paint(image.Pt(440, 300)); frame.Image == nil {
		t.Fatal("no frame")
	}
}
