package westgateui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestCompactBattleClothingDyesEveryKit(t *testing.T) {
	for _, class := range []founder.Class{founder.Fighter, founder.Thief, founder.Cleric, founder.Wizard, founder.Ranger, founder.Bard, founder.Monk, founder.Druid} {
		for _, kit := range founder.Kits(class) {
			t.Run(kit.ID, func(t *testing.T) {
				look := founder.VisualIdentity{Class: class, Ancestry: founder.Human, KitID: kit.ID, WeaponID: kit.Weapon.ID}
				var previous []*image.RGBA
				for _, palette := range founder.Palettes() {
					look.Appearance.Palette = palette
					compact := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
					paintBattleIcon(compact, image.Point{}, tileSize, renderBattleIcon(look))
					for _, prior := range previous {
						// Read the lower coat and cape, clear of the shield and weapon.
						if changed := visibleDifference(compact, prior, image.Rect(14, 21, 23, 25)); changed < 6 {
							t.Fatalf("%s differs from another dye in only %d compact garment pixels", palette, changed)
						}
					}
					previous = append(previous, compact)
				}
			})
		}
	}
}

func TestBattleIconChangesFeaturesAndKeepsFaceWithWeapon(t *testing.T) {
	look := founder.VisualIdentity{Class: founder.Thief, Ancestry: founder.HalfElf, Gender: founder.Male,
		KitID: "dagger-and-tools", WeaponID: "dagger", Appearance: founder.Appearance{Face: "broad", Palette: "river"}}
	dagger := renderBattleIcon(look)
	if got := dagger.Bounds().Size(); got != image.Pt(128, 128) {
		t.Fatalf("icon bounds = %v", got)
	}
	if dagger.RGBAAt(0, 0).A != 0 || dagger.RGBAAt(64, 59).A != 255 {
		t.Fatal("icon must have a transparent stage and an opaque figure")
	}
	shot := look
	shot.KitID, shot.WeaponID = "bow-and-tools", "shortbow"
	bow := renderBattleIcon(shot)
	face := image.Rect(52, 24, 82, 53)
	if visibleDifference(dagger, bow, face) != 0 || visibleDifference(dagger, bow, image.Rect(83, 32, 125, 98)) < 30 {
		t.Fatal("equipping a bow must change the equipment while keeping the same face")
	}

	for _, change := range []struct {
		name string
		area image.Rectangle
		set  func(*founder.Appearance)
	}{
		{"narrow jaw", image.Rect(47, 43, 81, 57), func(a *founder.Appearance) { a.Face = "narrow" }},
		{"round cheek", image.Rect(44, 30, 91, 53), func(a *founder.Appearance) { a.Face = "round" }},
		{"scar", face, func(a *founder.Appearance) { a.Scar = true }},
		{"moustache", face, func(a *founder.Appearance) { a.FacialHair = "moustache" }},
		{"beard", image.Rect(49, 42, 80, 66), func(a *founder.Appearance) { a.FacialHair = "beard" }},
		{"blue hair", image.Rect(46, 14, 83, 30), func(a *founder.Appearance) { a.HairColor = "blue" }},
		{"green hair", image.Rect(46, 14, 83, 30), func(a *founder.Appearance) { a.HairColor = "green" }},
		{"violet hair", image.Rect(46, 14, 83, 30), func(a *founder.Appearance) { a.HairColor = "violet" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			variant := look
			change.set(&variant.Appearance)
			if visibleDifference(dagger, renderBattleIcon(variant), change.area) < 5 {
				t.Fatal("saved feature did not visibly change the expected layer")
			}
		})
	}
}

func TestMapPaintsNativeHeroAtActualViewportResolution(t *testing.T) {
	assets, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	actor := expedition.Actor{Kind: string(founder.Fighter), Team: expedition.Party, At: expedition.Point{X: 1, Y: 1},
		Founder: &expedition.FounderLoadout{Ancestry: founder.Tiefling, Gender: founder.Female,
			KitID: "axe-and-shield", Weapon: founder.Weapon{ID: "axe"}, Appearance: founder.Appearance{
				Face: "round", Palette: "ember", HairColor: "blue",
			}}}
	empty := world.WestgateScene{Tiles: [][]expedition.Tile{{{Kind: expedition.Floor}}}}
	populated := empty
	populated.Actors = []expedition.Actor{actor}
	look, _ := battleIdentity(actor)
	source := renderBattleIcon(look)
	for _, size := range []int{32, 54} {
		camera := image.Rect(1, 1, 2, 2)
		// Figures are drawn on their own transparent square, which is also
		// what the board sends as a sprite, then laid over the floor.
		want := assets.sceneAt(empty, camera, nil, size)
		figure := image.NewRGBA(image.Rect(0, 0, size, size))
		paintBattleIcon(figure, image.Point{}, size, source)
		draw.Draw(want, want.Bounds(), figure, image.Point{}, draw.Over)
		got := assets.sceneAt(populated, camera, nil, size)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("battle cell at %d px did not composite the native hero over the existing floor", size)
		}
		if size > tileSize {
			pixelated := assets.sceneAt(empty, camera, nil, size)
			small := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
			paintBattleIcon(small, image.Point{}, tileSize, source)
			// This is what an already-rasterized compact sprite would look like.
			paintBattleIcon(pixelated, image.Point{}, size, small)
			if bytes.Equal(got.Pix, pixelated.Pix) {
				t.Fatal("expanded battle cell resampled the compact image")
			}
		}
	}
	ink := color.RGBA{R: 251, G: 99, B: 83, A: 255}
	marker := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	draw.Draw(marker, image.Rect(14, 14, 18, 18), image.NewUniform(ink), image.Point{}, draw.Src)
	assets.room.overrides = map[string]image.Image{"threat": marker}
	populated.Threat = &expedition.Threat{At: actor.At}
	warned := assets.sceneAt(populated, image.Rect(1, 1, 2, 2), nil, 54)
	if got := warned.RGBAAt(27, 27); got != ink {
		t.Fatalf("threat marker behind expanded actor: %v", got)
	}
}

func visibleDifference(a, b image.Image, box image.Rectangle) int {
	box = box.Intersect(a.Bounds()).Intersect(b.Bounds())
	changed := 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			c, d := color.RGBAModel.Convert(a.At(x, y)).(color.RGBA), color.RGBAModel.Convert(b.At(x, y)).(color.RGBA)
			// Ignore tiny changes from edge antialiasing.
			distance := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
			if max(distance(c.R, d.R), distance(c.G, d.G), distance(c.B, d.B), distance(c.A, d.A)) >= 18 {
				changed++
			}
		}
	}
	return changed
}
