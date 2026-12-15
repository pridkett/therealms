package lobby

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pridkett/therealms/world"
)

func TestNPCInspectorLayouts(t *testing.T) {
	pics, err := npcPictures()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"orchard-pruner", "orchard-keeper", "engineer"} {
		if pics[id].Portrait == nil || pics[id].Standing == nil {
			t.Fatal(id)
		}
	}
	cast := []world.OperatorNPC{{ID: "keeper-halwen", Name: "Keeper Halwen", Role: "Gatekeeper", SiteName: "Drowned Orchard", Faction: "orchard-keepers", Quests: []string{"Rescue the pruners", "Inspect the spillway lining"}}, {Name: "Anet"}, {Name: "Fenn"}, {Name: "Sabin"}, {Name: "Wren"}, {Name: "Sawyer Edda", ID: "westgate-sawyer"}}
	cast[0].Post.X, cast[0].Post.Y, cast[0].Hex.Q = 6, 3, 2
	for _, size := range []image.Point{{X: 640, Y: 384}, {X: 1280, Y: 768}} {
		f := paintNPCs(size, cast, 0, pics, "")
		if len(f.order) != len(cast) || !strings.Contains(strings.Join(f.text, " "), "Post (6, 3)") {
			t.Fatal(f.text)
		}
		for i, c := range f.controls {
			hit, ok := f.hit(c.box.Min.Add(c.box.Size().Div(2)))
			if !ok || hit.action != f.order[i] || !c.box.In(f.Image.Bounds()) {
				t.Fatalf("row %d", i)
			}
		}
		if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
			file, err := os.Create(filepath.Join(dir, fmt.Sprintf("npc-%d.png", size.X)))
			if err != nil {
				t.Fatal(err)
			}
			if err = png.Encode(file, f.Image); err != nil {
				t.Fatal(err)
			}
			file.Close()
		}
	}
}
