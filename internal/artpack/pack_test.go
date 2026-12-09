package artpack

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/world"
)

func TestValidateStableAndBoundArtRevision(t *testing.T) {
	skin, err := ReadManifest("../../examples/art-packs/copper-river/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	_, first, err := Validate(skin)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(skin.Assets)
	_, reordered, err := Validate(skin)
	if err != nil || first != reordered {
		t.Fatalf("changing list order changed revision %s to %s: %v", first, reordered, err)
	}
	for _, tc := range []struct {
		name, id, want string
		png            []byte
		dyes           []string
	}{
		{"unbound", "actor.unknown", "unknown", testTile(t, 32, 32, true), nil},
		{"dimensions", "room.wet-boards", "32 by 32", testTile(t, 1, 1, true), nil},
		{"open floor", "room.wet-boards", "entire tile", testTile(t, 32, 32, false), nil},
		{"missing grip", "actor.thief.bow.held-bow", "grip", testTile(t, 32, 32, false), nil},
		{"missing dye", "actor.thief.body.bow", "dye colors", testTile(t, 32, 32, true), nil},
		{"unused dye", "actor.thief.body.bow", "visible #rrggbb swatch", testTile(t, 32, 32, true), []string{"#111111"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			broken := skin
			broken.Assets = []world.ArtAsset{{ID: tc.id, PNG: tc.png, DyeColors: tc.dyes, Origin: "Test", PermittedUse: "Test"}}
			if _, _, err := Validate(broken); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate returned %v, want %s", err, tc.want)
			}
		})
	}
}

func TestManifestKeepsAssetFilesWithinThePack(t *testing.T) {
	parent := t.TempDir()
	outside := filepath.Join(parent, "outside.png")
	if err := os.WriteFile(outside, testTile(t, 32, 32, true), 0o600); err != nil {
		t.Fatal(err)
	}
	pack := filepath.Join(parent, "pack")
	if err := os.Mkdir(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(pack, "escape.png")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../outside.png", "escape.png"} {
		manifest := map[string]any{
			"format": Format, "namespace": "test", "version": "1.0.0",
			"assets": []map[string]string{{"id": "room.wet-boards", "file": name, "origin": "Test", "permitted_use": "Test"}},
		}
		contents, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(pack, "manifest.json")
		if err := os.WriteFile(path, contents, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadManifest(path); err == nil {
			t.Fatalf("manifest read %q outside its directory", name)
		}
	}
}

func testTile(t *testing.T, width, height int, full bool) []byte {
	t.Helper()
	tile := image.NewNRGBA(image.Rect(0, 0, width, height))
	pixel := color.NRGBA{R: 50, G: 120, B: 80, A: 255}
	if full {
		for y := range height {
			for x := range width {
				tile.SetNRGBA(x, y, pixel)
			}
		}
	} else {
		tile.SetNRGBA(0, 0, pixel)
	}
	var data bytes.Buffer
	if err := png.Encode(&data, tile); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}
