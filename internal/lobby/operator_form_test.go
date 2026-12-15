package lobby

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"reflect"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
)

func testOperatorMovementForm() operatorForm {
	return operatorForm{
		Title: "Set movement policy",
		Help:  []string{"Set the travel budget for the next board day."},
		Fields: []operatorField{
			{Label: "Daily steps at maximum cost", Value: "8", Limit: 10},
			{Label: "Maximum cost per overland step", Value: "12", Limit: 10},
		},
		Validate: func(values []string) string {
			if values[1] == "0" {
				return "Maximum cost must be positive."
			}
			return ""
		},
		Preview: func(values []string) string { return "Daily movement: " + values[0] + " × " + values[1] },
	}
}

func TestOperatorFormPrefillEditAndValidation(t *testing.T) {
	input := newOperatorFormInput(testOperatorMovementForm())
	if got := input.values(); !reflect.DeepEqual(got, []string{"8", "12"}) || !input.selectAll {
		t.Fatalf("initial values = %v, selected = %v", got, input.selectAll)
	}
	for _, key := range []door.Key{'3', '2', door.KeyTab, '0'} {
		input.key(key)
	}
	if changed, done, saved := input.key(door.KeyEnter); !changed || done || saved || input.validation == "" {
		t.Fatalf("invalid save returned changed=%v done=%v saved=%v, error=%q", changed, done, saved, input.validation)
	}
	if got := input.values(); !reflect.DeepEqual(got, []string{"32", "0"}) {
		t.Fatalf("validation changed draft values to %v", got)
	}
	for _, key := range []door.Key{door.KeyBackspace, ' ', '3', ' ', door.KeyBackTab, door.KeyEnd, '4', door.KeyTab, door.KeyTab} {
		input.key(key)
	}
	if input.focus != 2 || input.validation != "" {
		t.Fatalf("corrected draft focus=%d, error=%q", input.focus, input.validation)
	}
	if _, done, saved := input.key(door.KeyEnter); !done || !saved || !reflect.DeepEqual(input.values(), []string{"324", "3"}) {
		t.Fatalf("corrected save returned done=%v saved=%v values=%v", done, saved, input.values())
	}
}

func TestOperatorFormCancelAndKeyboardFocus(t *testing.T) {
	for _, sequence := range [][]door.Key{
		{'5', door.KeyEsc},
		{'5', door.KeyBackTab, door.KeyEnter},
		{'5', door.KeyTab, door.KeyTab, door.KeyTab, ' '},
	} {
		input := newOperatorFormInput(testOperatorMovementForm())
		for _, key := range sequence[:len(sequence)-1] {
			input.key(key)
		}
		if _, done, saved := input.key(sequence[len(sequence)-1]); !done || saved {
			t.Errorf("cancel sequence %v returned done=%v saved=%v", sequence, done, saved)
		}
	}
}

func TestOperatorFormLayoutMouseAndBackdrop(t *testing.T) {
	for _, view := range []screen.CanvasViewport{
		{Cells: image.Pt(44, 15), Pixels: image.Pt(352, 240)},
		{Cells: image.Pt(80, 25), Pixels: image.Pt(640, 400)},
		{Cells: image.Pt(163, 48), Pixels: image.Pt(1304, 768)},
	} {
		t.Run(view.Cells.String(), func(t *testing.T) {
			input := newOperatorFormInput(testOperatorMovementForm())
			base := color.NRGBA{199, 167, 102, 255}
			background := operatorFormBackdrop(view.Pixels, func(size image.Point) image.Image {
				picture := image.NewNRGBA(image.Rectangle{Max: size})
				draw.Draw(picture, picture.Bounds(), image.NewUniform(base), image.Point{}, draw.Src)
				return picture
			})
			frame := paintOperatorForm(view, background, input)
			if frame.box.Empty() || frame.box.Overlaps(image.Rect(0, 0, 1, 1)) || !frame.box.In(frame.Image.Bounds()) {
				t.Fatalf("modal bounds = %v on canvas %v", frame.box, view.Pixels)
			}
			if outside := frame.Image.At(0, 0); outside != background.At(0, 0) || outside == base {
				t.Fatalf("outside modal = %v, dimmed background = %v", outside, background.At(0, 0))
			}
			projection := strings.Join(frame.text, "\n")
			for _, fragment := range []string{"Daily steps at maximum cost  8", "Maximum cost per overland step  12", "Daily movement: 8 × 12"} {
				if !strings.Contains(projection, fragment) {
					t.Errorf("form projection missing %q: %q", fragment, projection)
				}
			}
			if changed, _, _ := input.click(operatorFormCell(t, view, frame.fields[1]), frame); !changed || input.focus != 1 || !input.selectAll {
				t.Errorf("second field click changed=%v focus=%d selected=%v", changed, input.focus, input.selectAll)
			}
			input.key('0')
			if _, done, _ := input.click(operatorFormCell(t, view, frame.buttons[0]), frame); done || input.validation == "" {
				t.Fatalf("invalid Save click returned done=%v validation=%q", done, input.validation)
			}
			frame = paintOperatorForm(view, background, input)
			if projection = strings.Join(frame.text, "\n"); !strings.Contains(projection, "Maximum cost must be positive.") {
				t.Errorf("missing error in projection %q", projection)
			}
			if _, done, saved := input.click(operatorFormCell(t, view, frame.buttons[1]), frame); !done || saved {
				t.Errorf("Cancel click returned done=%v saved=%v", done, saved)
			}
		})
	}
}

func TestOperatorFormTextFallbackSaveAndCancel(t *testing.T) {
	h := openLobbyTerminal(t, func(_ context.Context, session *door.Session) error {
		values, saved, err := editOperatorForm(menuDisplay{Session: session}, nil, testOperatorMovementForm())
		if err != nil {
			return err
		}
		if !saved || !reflect.DeepEqual(values, []string{"4", "3"}) {
			return fmt.Errorf("fallback save returned %v %v", values, saved)
		}
		_, saved, err = editOperatorForm(menuDisplay{Session: session}, nil, testOperatorMovementForm())
		if err != nil {
			return err
		}
		if saved {
			return fmt.Errorf("Escape saved the fallback form")
		}
		return writeOperatorFormText(session, "Back in Administration")
	})
	first := h.waitFor(t, 0, "Maximum cost per overland step  [12]")
	h.send(t, "4\t0\r")
	invalid := h.waitFor(t, len(first), "Maximum cost must be positive.")
	h.send(t, "\x7f3\r")
	reopened := h.waitFor(t, len(invalid), "Daily steps at maximum cost  [8]")
	h.send(t, "5\x1b")
	h.waitFor(t, len(reopened), "Back in Administration")
	h.waitExit(t)
}

func TestOperatorThreeFieldFormFitsWideTerminal(t *testing.T) {
	view := screen.CanvasViewport{Cells: image.Pt(100, 25), Pixels: image.Pt(800, 400)}
	form := testOperatorMovementForm()
	form.Fields = append(form.Fields, operatorField{Label: "Treasury gold", Value: "36", Limit: 10})
	frame := paintOperatorForm(view, operatorFormBackdrop(view.Pixels, nil), newOperatorFormInput(form))
	if frame.box.Empty() || len(frame.fields) != 3 {
		t.Fatalf("the form should show all three Kitty fields at %v", view.Cells)
	}
}

func TestOperatorFormCompactKittyFallbackRetainsDraftWhenResized(t *testing.T) {
	start := make(chan struct{})
	h := openLobbyTerminal(t, func(ctx context.Context, session *door.Session) error {
		select {
		case <-start:
		case <-ctx.Done():
			return nil
		}
		session.Ctx.KittyGraphics = true
		values, saved, err := editOperatorForm(menuDisplay{Session: session}, nil, testOperatorMovementForm())
		if err != nil {
			return err
		}
		if !saved || !reflect.DeepEqual(values, []string{"4", "12"}) {
			return fmt.Errorf("resized save returned %v %v", values, saved)
		}
		return nil
	})
	if err := pty.Setsize(h.master, &pty.Winsize{Cols: 33, Rows: 12, X: 264, Y: 192}); err != nil {
		t.Fatal(err)
	}
	close(start)
	compact := h.waitFor(t, 0, "[12]")
	h.send(t, "4")
	edited := h.waitFor(t, len(compact), "[4|]")
	if err := pty.Setsize(h.master, &pty.Winsize{Cols: 80, Rows: 25, X: 640, Y: 400}); err != nil {
		t.Fatal(err)
	}
	graphical := h.waitFor(t, len(edited), "Daily steps at maximum cost  4")
	h.waitFor(t, len(graphical)-len("Daily steps at maximum cost  4"), "\x1b_G")
	h.send(t, "\r")
	h.waitExit(t)
}

func operatorFormCell(t *testing.T, view screen.CanvasViewport, control image.Rectangle) image.Point {
	t.Helper()
	center := control.Min.Add(control.Size().Div(2))
	point, valid := view.Point(1+center.X*view.Cells.X/view.Pixels.X, 1+center.Y*view.Cells.Y/view.Pixels.Y)
	if !valid || !point.In(control) {
		t.Fatalf("no clickable cell at %v inside %v", point, control)
	}
	return point
}
