package lobby

import (
	"image"
	"strings"
	"testing"

	"github.com/pridkett/doorgames-common/door"
)

func TestGraphicalAdventureFieldKeepsCallerInputLimit(t *testing.T) {
	input := graphicalFieldInput{ascii: true, limit: 120}
	for range 121 {
		input.key('a')
	}
	if len(input.name) != 120 {
		t.Fatalf("typed %d characters, want exactly 120", len(input.name))
	}
	input.key(door.KeyHome)
	input.key(door.KeyDelete)
	input.key(130) // CP437 é is valid for hero names but excluded by adventure fields.
	if len(input.name) != 119 {
		t.Fatalf("adventure field accepted a byte outside the established input range")
	}
	input.key('b')
	if !strings.HasPrefix(string(input.name), "ba") || len(input.name) != 120 {
		t.Fatalf("editing at the start lost existing input")
	}
	input.key(door.KeyTab)
	_, done, accepted := input.key(door.KeyEnter)
	if !done || !accepted {
		t.Fatal("Enter on Save did not accept the input")
	}
	input.key(door.KeyTab)
	_, done, accepted = input.key(door.KeyEnter)
	if !done || accepted {
		t.Fatal("Enter on Cancel did not cancel the input")
	}
}

func TestGraphicalAdventureFieldFitsHelpAndMouseButtons(t *testing.T) {
	for _, size := range []image.Point{image.Pt(352, 240), image.Pt(640, 400), image.Pt(640, 688)} {
		input := graphicalFieldInput{ascii: true, limit: 240}
		frame, field, buttons := paintAdventureField(size, "Plot the wagon route", []string{
			"The wagon is at 0,0.", "List neighboring hexes in crossing order, such as 1,0 2,0.",
		}, input)
		if frame.Image == nil || !field.In(frame.Bounds()) || field.Empty() {
			t.Fatalf("field did not fit %v", size)
		}
		for _, button := range buttons {
			if button.Empty() || !button.In(frame.Bounds()) || button.Overlaps(field) {
				t.Fatalf("button %v overlaps the input or is outside %v", button, size)
			}
		}
		if buttons[0].Overlaps(buttons[1]) {
			t.Fatalf("save and cancel buttons overlap at %v", size)
		}
	}
}
