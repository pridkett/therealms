package westgateui

import (
	"image"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
)

func TestFireballOutlinesEveryAffectedSquareIncludingAnAlly(t *testing.T) {
	caster := expedition.Actor{ID: "wizard", At: expedition.Point{X: 4, Y: 8}, HP: 8,
		Casting: &expedition.Casting{Spell: expedition.Fireball, Ready: true}}
	ally := expedition.Actor{ID: "ally", At: expedition.Point{X: 6, Y: 8}, HP: 8, Team: expedition.Party}
	scene := expedition.State{Active: caster.ID, Actors: []expedition.Actor{caster, ally}}
	preview, err := expedition.PreviewSpell(scene, expedition.Point{X: 7, Y: 8})
	if err != nil || !slices.Contains(preview.Actors, ally.ID) {
		t.Fatalf("effective area = %+v, %v", preview, err)
	}
	camera := image.Rect(1, 1, 17, 13)
	bitmap := image.NewRGBA(image.Rect(0, 0, camera.Dx()*tileSize, camera.Dy()*tileSize))
	outlineAim(bitmap, camera, preview.Cells)
	for y := 1; y <= expedition.Height; y++ {
		for x := 1; x <= expedition.Width; x++ {
			at := expedition.Point{X: x, Y: y}
			pixel := tileOffset(camera, at)
			want := slices.Contains(preview.Cells, at)
			if outlined := bitmap.RGBAAt(pixel.X+1, pixel.Y+1).A >= 240; outlined != want {
				t.Fatalf("square %+v outline = %t, want %t", at, outlined, want)
			}
		}
	}
}
