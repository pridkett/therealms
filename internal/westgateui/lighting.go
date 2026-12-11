package westgateui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"time"

	imagescale "golang.org/x/image/draw"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// Light on the painted battle maps comes in two kinds. The lamps painted
// into a backdrop stay where they are: their light.png lights the figures
// standing in it, and each lamp's pool flickers. Light that moves, a
// carried lantern or a spell going off, is a soft painted pool laid where
// its source is.

// litFigure lights a figure standing at p by the backdrop's painted light:
// brighter and warmer in a lamp's pool, a little dimmer between pools.
func (a artwork) litFigure(data world.WestgateScene, p expedition.Point, art *image.RGBA, size int) *image.RGBA {
	back := a.backdropFor(data)
	if back == nil || back.light == nil || art == nil {
		return art
	}
	src := image.Rect((p.X-1)*sheetCell, backdropTop+(p.Y-1)*sheetCell, p.X*sheetCell, backdropTop+p.Y*sheetCell)
	light := image.NewRGBA(art.Bounds())
	imagescale.ApproxBiLinear.Scale(light, light.Bounds(), back.light, src, draw.Src, nil)
	out := image.NewRGBA(art.Bounds())
	copy(out.Pix, art.Pix)
	for i := 0; i < len(out.Pix); i += 4 {
		if out.Pix[i+3] == 0 {
			continue
		}
		// The light's straight colour, weighted by its own alpha.
		la := float64(light.Pix[i+3]) / 255
		var l [3]float64
		lum := 0.0
		for c := range 3 {
			if light.Pix[i+3] > 0 {
				l[c] = float64(light.Pix[i+c]) / float64(light.Pix[i+3]) * la
			}
			lum += l[c] / 3
		}
		dim := 0.84 + 0.16*min(1, lum*2.5)
		alpha := float64(out.Pix[i+3])
		for c := range 3 {
			f := float64(out.Pix[i+c]) / alpha // straight 0..1
			f = 1 - (1-f*dim)*(1-0.22*l[c])    // screen the light over it
			out.Pix[i+c] = uint8(min(1, f) * alpha)
		}
	}
	return out
}

// lampSources finds the painted lamps of a backdrop: the squares where its
// light is brightest among their neighbours.
func (b *backdrop) lampSources() []expedition.Point {
	b.lampsOnce.Do(func() {
		if b.light == nil {
			return
		}
		var glow [expedition.Height + 2][expedition.Width + 2]float64
		peak := 0.0
		for y := 1; y <= expedition.Height; y++ {
			for x := 1; x <= expedition.Width; x++ {
				sum := 0.0
				r := image.Rect((x-1)*sheetCell, backdropTop+(y-1)*sheetCell, x*sheetCell, backdropTop+y*sheetCell)
				for py := r.Min.Y; py < r.Max.Y; py += 4 {
					for px := r.Min.X; px < r.Max.X; px += 4 {
						i := b.light.PixOffset(px, py)
						sum += float64(int(b.light.Pix[i])+int(b.light.Pix[i+1])+int(b.light.Pix[i+2])) / 3
					}
				}
				glow[y][x] = sum
				peak = max(peak, sum)
			}
		}
		for y := 1; y <= expedition.Height; y++ {
			for x := 1; x <= expedition.Width; x++ {
				g := glow[y][x]
				if g < peak*0.45 {
					continue
				}
				best := true
				for dy := -1; dy <= 1 && best; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if (dx != 0 || dy != 0) && glow[y+dy][x+dx] >= g {
							best = false
							break
						}
					}
				}
				if best {
					b.lamps = append(b.lamps, expedition.Point{X: x, Y: y})
				}
			}
		}
	})
	return b.lamps
}

// lampFlicker is one lamp's flicker: drawings of its painted pool, three
// squares across, brightening and settling, cut to the camera.
type lampFlicker struct {
	at     expedition.Point // the top-left square the drawings cover
	key    string
	frames []*image.RGBA
}

var flickerBeats = []float64{0, .34, .12, .42}

func (a artwork) lampFlickers(data world.WestgateScene, camera image.Rectangle, size int, cached func(string) []*image.RGBA) []lampFlicker {
	back := a.backdropFor(data)
	if back == nil || back.light == nil || !ambience().Sites[data.Site].flickers() {
		return nil
	}
	var out []lampFlicker
	for n, lamp := range back.lampSources() {
		area := image.Rect(lamp.X-1, lamp.Y-1, lamp.X+2, lamp.Y+2).Intersect(camera)
		if area.Empty() {
			continue
		}
		key := "lamp:" + data.Site + "/" + strconv.Itoa(lamp.X) + "," + strconv.Itoa(lamp.Y) + "/" + area.String() + "@" + strconv.Itoa(size)
		frames := cached(key)
		if frames == nil {
			frames = flickerFrames(back, lamp, area, size, n)
		}
		out = append(out, lampFlicker{at: expedition.Point{X: area.Min.X, Y: area.Min.Y}, key: key, frames: frames})
	}
	return out
}

func flickerFrames(back *backdrop, lamp expedition.Point, area image.Rectangle, size, beat int) []*image.RGBA {
	src := image.Rect((area.Min.X-1)*sheetCell, backdropTop+(area.Min.Y-1)*sheetCell, (area.Max.X-1)*sheetCell, backdropTop+(area.Max.Y-1)*sheetCell)
	pool := image.NewRGBA(image.Rectangle{Max: area.Size().Mul(size)})
	imagescale.ApproxBiLinear.Scale(pool, pool.Bounds(), back.light, src, draw.Src, nil)
	// Fade the pool out towards the edge of its three squares, so the
	// flicker shows no square outline.
	cx := (float64(lamp.X-area.Min.X) + .5) * float64(size)
	cy := (float64(lamp.Y-area.Min.Y) + .5) * float64(size)
	for y := 0; y < pool.Rect.Dy(); y++ {
		for x := 0; x < pool.Rect.Dx(); x++ {
			d := math.Hypot(float64(x)+.5-cx, float64(y)+.5-cy) / (1.5 * float64(size))
			m := min(1, max(0, 1-d))
			m *= m * (3 - 2*m)
			i := pool.PixOffset(x, y)
			for c := range 4 {
				pool.Pix[i+c] = uint8(float64(pool.Pix[i+c]) * m)
			}
		}
	}
	frames := make([]*image.RGBA, len(flickerBeats))
	for i := range frames {
		frames[i] = faded(pool, flickerBeats[(i+beat)%len(flickerBeats)])
	}
	return frames
}

// faded is img with its alpha scaled by f.
func faded(img *image.RGBA, f float64) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	for i := range img.Pix {
		out.Pix[i] = uint8(float64(img.Pix[i]) * f)
	}
	return out
}

// lightPool is a soft painted pool of light, three squares across, tinted
// and at strength f, or nil where the site has none painted.
func (a artwork) lightPool(data world.WestgateScene, tint color.RGBA, f float64, size int) *image.RGBA {
	sheet, prefix := a.room, ""
	if palette := scenePalette(data); palette != "" {
		sheet, prefix = a.signature, palette+"-"
	}
	variants := sheet.painted[prefix+"light-round"]
	if len(variants) == 0 {
		return nil
	}
	src := variants[0]
	pool := image.NewRGBA(image.Rect(0, 0, 3*size, 3*size))
	imagescale.ApproxBiLinear.Scale(pool, pool.Bounds(), src, src.Bounds(), draw.Src, nil)
	for i := 0; i < len(pool.Pix); i += 4 {
		a := float64(pool.Pix[i+3]) * f
		pool.Pix[i] = uint8(float64(tint.R) * a / 255)
		pool.Pix[i+1] = uint8(float64(tint.G) * a / 255)
		pool.Pix[i+2] = uint8(float64(tint.B) * a / 255)
		pool.Pix[i+3] = uint8(a)
	}
	return pool
}

var (
	lanternLight = color.RGBA{255, 168, 72, 255}
	fireLight    = color.RGBA{255, 140, 60, 255}
	mendLight    = color.RGBA{150, 255, 170, 255}
	bindLight    = color.RGBA{190, 140, 255, 255}
	strikeLight  = color.RGBA{255, 240, 210, 255}
)

// carriesLight reports whether a figure holds a light.
func carriesLight(actor expedition.Actor) bool {
	return actor.Figure != nil && actor.Figure.Held == "lantern" && actor.Condition() == expedition.Conscious
}

// effectLight is the colour and strength of the light an effect throws.
func effectLight(kind string) (color.RGBA, float64, bool) {
	switch kind {
	case effectBurst, effectEmber:
		return fireLight, .55, true
	case effectMend:
		return mendLight, .45, true
	case effectBind:
		return bindLight, .45, true
	case effectStar:
		return strikeLight, .3, true
	}
	return color.RGBA{}, 0, false
}

// drawLanternLight screens the pools of carried lanterns onto a board image
// painted at size pixels a square.
func (a artwork) drawLanternLight(dst *image.RGBA, data world.WestgateScene, camera image.Rectangle, size int) {
	if a.backdropFor(data) == nil {
		return
	}
	for _, actor := range sceneFigures(data, camera) {
		if !carriesLight(actor) {
			continue
		}
		pool := a.lightPool(data, lanternLight, 1, size)
		if pool == nil {
			return
		}
		at := image.Pt((actor.At.X-camera.Min.X-1)*size, (actor.At.Y-camera.Min.Y-1)*size)
		blend(dst, at, pool, true)
	}
}

// lampGap is how long each beat of a lamp's flicker shows.
const lampGap = 170 * time.Millisecond

type litKey struct {
	art *image.RGBA
	at  expedition.Point
}

// litSprite is a figure's sprite lit where it stands, kept while the figure
// keeps its drawing and square.
func (b *board) litSprite(scene world.WestgateScene, actor expedition.Actor, art *image.RGBA, size int) *image.RGBA {
	key := litKey{art, actor.At}
	if lit := b.litArt[key]; lit != nil {
		return lit
	}
	lit := b.assets.litFigure(scene, actor.At, art, size)
	if b.litArt == nil || len(b.litArt) > 256 {
		b.litArt = make(map[litKey]*image.RGBA)
	}
	b.litArt[key] = lit
	return lit
}

// glowArt is a light pool sprite, kept by name and size.
func (b *board) glowArt(name string, tint color.RGBA, f float64, size int) *image.RGBA {
	if b.assets.backdropFor(b.figureScene) == nil {
		return nil
	}
	key := "glow:" + name + "/" + b.figureScene.Site + "@" + strconv.Itoa(size)
	if art := b.figureArt[key]; art != nil {
		return art
	}
	art := b.assets.lightPool(b.figureScene, tint, f, size)
	if art == nil {
		return nil
	}
	if b.figureArt == nil {
		b.figureArt = make(map[string]*image.RGBA)
	}
	b.figureArt[key] = art
	return art
}

// lampFlickers are the board's painted lamps' flickers, drawn once each.
func (b *board) lampFlickers(scene world.WestgateScene, camera image.Rectangle, size int) []lampFlicker {
	if b.reduced {
		return nil
	}
	flickers := b.assets.lampFlickers(scene, camera, size, func(key string) []*image.RGBA { return b.loopArt[key] })
	for _, f := range flickers {
		if b.loopArt == nil {
			b.loopArt = make(map[string][]*image.RGBA)
		}
		b.loopArt[f.key] = f.frames
	}
	return flickers
}
