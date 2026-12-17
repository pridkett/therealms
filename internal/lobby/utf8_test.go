package lobby

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/pridkett/bbs-common/cells"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/world"
)

func TestTypedFieldAcceptsUnicodeCharacters(t *testing.T) {
	input := graphicalFieldInput{limit: 10}
	for _, r := range "Zoë Ørsted and more" {
		input.key(door.Key(r))
	}
	if got := string(input.name); got != "Zoë Ørsted" {
		t.Fatalf("typed field = %q, want the 10-character limit", got)
	}
	input.key(door.KeyBackspace)
	input.key(door.KeyHome)
	input.key(door.KeyDelete)
	if got := string(input.name); got != "oë Ørste" {
		t.Fatalf("editing a Unicode field = %q", got)
	}
}

func TestHostedDoorSavesAndReloadsUnicodeRulerName(t *testing.T) {
	const name = "Zoë Ørsted"
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	term := openTerminal(t, client)
	lobby := term.waitFor(t, 0, firstLandingFrame)
	term.send(t, "P")
	roster := term.waitFor(t, len(lobby), "Your rulers")
	term.send(t, "C")
	prompt := term.waitFor(t, len(roster), "Ruler name:")
	term.send(t, name+"\r")
	term.waitFor(t, len(prompt), "Continue with Afterbaud mailbox copies")
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 42)}
	page, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner})
	if err != nil || len(page.Rulers) != 1 || page.Rulers[0].Name != name {
		t.Fatalf("saved ruler = %+v, %v", page, err)
	}

	again := openTerminal(t, client)
	lobby = again.waitFor(t, 0, firstLandingFrame)
	again.send(t, "P")
	again.waitFor(t, len(lobby), name)
}

func TestTextOperatorFormKeepsNonASCIINameInColumns(t *testing.T) {
	const width = 29
	input := newOperatorFormInput(operatorForm{
		Title:  "Rename character",
		Fields: []operatorField{{Label: "Character name", Value: "Zoë Ørsted Ågård", Limit: 32}},
	})
	input.selectAll = false
	input.fields[0].cursor = 3 // after ë
	text, _ := paintTextOperatorForm(door.ScreenProfile{Cols: width + 1, Rows: 10, Interactive: true}, input)
	if !utf8.ValidString(text) {
		t.Fatalf("form text is not valid UTF-8: %q", text)
	}
	for _, row := range strings.Split(text, "\x1b[")[1:] {
		visible := row[strings.IndexAny(row, "HJm")+1:]
		if w := cells.Width(visible); w > width {
			t.Fatalf("row %q is %d cells wide, limit %d", visible, w, width)
		}
		if strings.HasPrefix(visible, "> Character") && (!strings.Contains(visible, "[Zoë|") || !strings.HasSuffix(visible, "]")) {
			t.Fatalf("focused field row = %q", visible)
		}
	}
}
