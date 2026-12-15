package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/mapguide"
)

func TestBuiltInMapChecksCleanAndDrawsAGuide(t *testing.T) {
	report := checkMap(frontier.March)
	if len(report.Warnings) != 0 || report.Hexes == 0 || report.Rivers["River Wend"] == 0 {
		t.Fatalf("built-in map report = %+v", report)
	}
	out := filepath.Join(t.TempDir(), "guide.png")
	if err := runMap([]string{"guide", "--size", "640x400", "--out", out}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != 640 || img.Bounds().Dy() != 400 {
		t.Fatalf("guide = %v, %v", img.Bounds(), err)
	}
	if err := runMap([]string{"guide"}); err == nil {
		t.Fatal("guide without --out should explain the missing flag")
	}
}

func TestDeriveFromTheMapsOwnLayoutChangesNothing(t *testing.T) {
	seed := filepath.Join(t.TempDir(), "seed.png")
	if err := runMap([]string{"guide", "--size", "3072x2048", "--grid=false", "--bare", "--out", seed}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(seed)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	derived := mapguide.Derive(frontier.March, img, mapguide.Fit(frontier.March, 0, img.Bounds().Size()))
	if len(derived.Changes) != 0 {
		t.Fatalf("reading the map's own layout changed %d hexes: %+v", len(derived.Changes), derived.Changes[:min(5, len(derived.Changes))])
	}
}
