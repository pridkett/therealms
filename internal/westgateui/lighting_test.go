package westgateui

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
)

func TestPaintedLampsLightFiguresAndFlicker(t *testing.T) {
	base, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	camera := image.Rect(1, 1, expedition.Width+1, expedition.Height+1)
	for name, scene := range guideScenes(t) {
		back := sceneBackdrop(scene)
		if back == nil {
			t.Fatalf("%s has no backdrop", name)
		}
		lamps := back.lampSources()
		if len(lamps) == 0 {
			t.Errorf("%s: no painted lamps found in its light", name)
			continue
		}
		flickers := base.lampFlickers(scene, camera, 32, func(string) []*image.RGBA { return nil })
		if scene.Site == expedition.CastleSite {
			if len(flickers) != 0 {
				t.Error("sunlight in the hall should not flicker")
			}
			continue
		}
		if len(flickers) != len(lamps) || artKey(flickers[0].frames[1]) == artKey(flickers[0].frames[2]) {
			t.Errorf("%s: each lamp should flicker", name)
		}
		if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
			// The map at the top of every lamp's flicker, lamps ringed.
			img := base.groundAt(scene, camera, 32)
			for _, f := range flickers {
				at := image.Pt(f.at.X-1, f.at.Y-1).Mul(32)
				draw.Draw(img, f.frames[3].Bounds().Add(at), f.frames[3], image.Point{}, draw.Over)
			}
			for _, l := range lamps {
				r := image.Rect((l.X-1)*32, (l.Y-1)*32, l.X*32, l.Y*32)
				for i := 0; i < 32; i++ {
					for _, q := range []image.Point{{r.Min.X + i, r.Min.Y}, {r.Min.X + i, r.Max.Y - 1}, {r.Min.X, r.Min.Y + i}, {r.Max.X - 1, r.Min.Y + i}} {
						img.Set(q.X, q.Y, color.RGBA{0, 255, 255, 255})
					}
				}
			}
			writePNG(t, dir+"/lamps-"+name+".png", img)
			for i := range flickerBeats {
				frame := base.groundAt(scene, camera, 48)
				for _, f := range base.lampFlickers(scene, camera, 48, func(string) []*image.RGBA { return nil }) {
					at := image.Pt(f.at.X-1, f.at.Y-1).Mul(48)
					draw.Draw(frame, f.frames[i].Bounds().Add(at), f.frames[i], image.Point{}, draw.Over)
				}
				writePNG(t, dir+"/flicker-"+name+"-"+string(rune('0'+i))+".png", frame)
			}
		}
		// A figure is brighter standing under a lamp than in the dark.
		ida := image.NewRGBA(image.Rect(0, 0, 64, 64))
		for i := range ida.Pix {
			ida.Pix[i] = 128
		}
		lit := base.litFigure(scene, lamps[0], ida, 64)
		var dark *image.RGBA
		for y := 1; y <= expedition.Height && dark == nil; y++ {
			for x := 1; x <= expedition.Width; x++ {
				if p := (expedition.Point{X: x, Y: y}); scene.Tiles[y-1][x-1].Passable && absInt(p.X-lamps[0].X)+absInt(p.Y-lamps[0].Y) > 5 {
					if img := base.litFigure(scene, p, ida, 64); brightness(img) < brightness(lit) {
						dark = img
						break
					}
				}
			}
		}
		if dark == nil {
			t.Errorf("%s: a figure under a lamp should be brighter than one far from it", name)
		}
	}
}

func TestCarriedLanternsLightTheFloor(t *testing.T) {
	base, err := loadArt()
	if err != nil {
		t.Fatal(err)
	}
	scene := guideScenes(t)[expedition.FerrySite]
	assets, err := loadSignatureArt(base, scene.Site)
	if err != nil {
		t.Fatal(err)
	}
	var keeper expedition.Actor
	for _, actor := range scene.Actors {
		if carriesLight(actor) {
			keeper = actor
		}
	}
	if keeper.ID == "" {
		t.Fatal("the ferry keeper should carry her lantern")
	}
	camera := image.Rect(1, 1, expedition.Width+1, expedition.Height+1)
	before := assets.groundAt(scene, camera, 64)
	after := assets.groundAt(scene, camera, 64)
	assets.drawLanternLight(after, scene, camera, 64)
	at := image.Pt(keeper.At.X-1, keeper.At.Y-1).Mul(64)
	near := image.Rectangle{Min: at, Max: at.Add(image.Pt(64, 64))}.Inset(-48)
	if brightness(after.SubImage(near).(*image.RGBA)) <= brightness(before.SubImage(near).(*image.RGBA))+2 {
		t.Fatal("the lantern should light the floor around its bearer")
	}
	if dir := os.Getenv("SPRITE_DUMP"); dir != "" {
		writePNG(t, dir+"/lantern-fort.png", assets.sceneAt(scene, camera, nil, 64))
	}
}

func brightness(img *image.RGBA) float64 {
	sum, n := 0.0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			c := img.RGBAAt(x, y)
			sum += float64(c.R) + float64(c.G) + float64(c.B)
			n++
		}
	}
	return sum / float64(3*max(1, n))
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
