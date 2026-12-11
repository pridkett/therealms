package lobby

import (
	"image"
	"image/draw"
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
	if !strings.Contains(text, "Reed boar") || !strings.Contains(text, "Painted battle sheet") || !strings.Contains(text, "Painted reference") {
		t.Fatalf("the boar's page should show its painted sheet and reference: %s", text)
	}
	for _, e := range entries {
		if art := book.artFor(e); art.IconSource == westgateui.BestiaryScriptDrawn || art.Portrait == nil {
			t.Errorf("%s is still script-drawn or lacks a portrait: %s, %s", e.ID, art.IconSource, art.PortraitSource)
		}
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

func TestBestiaryPeopleAreComposed(t *testing.T) {
	entries, err := expedition.Bestiary()
	if err != nil {
		t.Fatal(err)
	}
	var sheet []image.Image
	for _, e := range entries {
		art, err := westgateui.LoadBestiaryArt(e, 128)
		if err != nil {
			t.Fatal(err)
		}
		if e.Actor.Figure != nil && art.IconSource != westgateui.BestiaryComposed {
			t.Errorf("%s should say it is composed: %s", e.ID, art.IconSource)
		}
		sheet = append(sheet, art.Standing, art.Fallen)
	}
	if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
		out := image.NewRGBA(image.Rect(0, 0, 128*len(sheet)/2, 256))
		for i, img := range sheet {
			at := image.Pt(128*(i/2), 128*(i%2))
			draw.Draw(out, img.Bounds().Add(at), img, image.Point{}, draw.Over)
		}
		f, _ := os.Create(dir + "/bestiary-cast.png")
		_ = png.Encode(f, out)
		f.Close()
	}
}
