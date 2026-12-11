package lobby

import (
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
)

func TestBestiaryShowsEachEntryAndItsArtSource(t *testing.T) {
	entries, err := expedition.Bestiary()
	if err != nil {
		t.Fatal(err)
	}
	book := &bestiaryBook{entries: entries, art: make(map[string]westgateui.BestiaryArt)}
	boar := slices.IndexFunc(entries, func(e expedition.BestiaryEntry) bool { return e.ID == "reed-boar" })
	drake := slices.IndexFunc(entries, func(e expedition.BestiaryEntry) bool { return e.ID == "mooring-drake" })
	if boar < 0 || drake < 0 {
		t.Fatal("the bestiary should hold the boar and the drake")
	}
	frame := book.paint(image.Pt(2400, 1400), bestiaryKey(boar))
	text := strings.Join(frame.text, "\n")
	if !strings.Contains(text, "Reed boar") || !strings.Contains(text, westgateui.BestiaryScriptDrawn) || !strings.Contains(text, "No portrait yet") {
		t.Fatalf("the boar's page should say its art is still script-drawn: %s", text)
	}
	if art := book.artFor(entries[drake]); art.Portrait == nil || art.Standing == nil || art.Fallen == nil {
		t.Fatal("the drake should show its earlier painted portrait and its icons")
	}
	if len(frame.order) != len(entries) {
		t.Fatalf("every entry should be reachable with the arrows: %d of %d", len(frame.order), len(entries))
	}
	if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
		for name, i := range map[string]int{"bestiary-boar": boar, "bestiary-drake": drake} {
			f, _ := os.Create(dir + "/" + name + ".png")
			_ = png.Encode(f, book.paint(image.Pt(2400, 1400), bestiaryKey(i)).Image)
			f.Close()
		}
	}
}
