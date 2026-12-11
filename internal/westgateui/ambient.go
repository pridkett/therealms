package westgateui

import (
	"encoding/json"
	"hash/fnv"
	"image"
	"math"
	"math/rand/v2"
	"strconv"
	"sync"
	"time"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// Between turns the board stays alive: water ripples, banners stir, lights
// flicker, figures breathe, and now and then a bird crosses outdoors. What
// lives where comes from art/tiles/westgate-ambient/ambient.json.

type ambientConfig struct {
	Water struct {
		GapMS int `json:"gap_ms"`
	} `json:"water"`
	Breath struct {
		PeriodMS int `json:"period_ms"`
	} `json:"breath"`
	Sites map[string]siteAmbience `json:"sites"`
}

type siteAmbience struct {
	Banners *struct {
		Every  int      `json:"every"`
		Colors []string `json:"colors"`
	} `json:"banners"`
	Lights *struct {
		Every int    `json:"every"`
		Tint  string `json:"tint"`
	} `json:"lights"`
	// Flicker is false where a backdrop's light is daylight, not lamps.
	Flicker *bool `json:"flicker"`
	Bird    *struct {
		Kind   string `json:"kind"`
		EveryS [2]int `json:"every_s"`
	} `json:"bird"`
}

var ambience = sync.OnceValue(func() ambientConfig {
	var c ambientConfig
	if data, err := art.WestgateAssets.ReadFile("tiles/westgate-ambient/ambient.json"); err == nil {
		_ = json.Unmarshal(data, &c)
	}
	c.Water.GapMS = cmpOr(c.Water.GapMS, 260)
	c.Breath.PeriodMS = cmpOr(c.Breath.PeriodMS, 2800)
	return c
})

func (s siteAmbience) flickers() bool { return s.Flicker == nil || *s.Flicker }

func cmpOr(n, fallback int) int {
	if n > 0 {
		return n
	}
	return fallback
}

const (
	ambientWater  = "water"
	ambientBanner = "banner"
	ambientLight  = "light"
	loopFrames    = 4
	zSky          = 7 // a bird over everything
)

// ambientLoop is a square of looping art: water, a banner or a light.
type ambientLoop struct {
	kind    string
	at      expedition.Point
	variant int // which beat of the loop it starts on, so squares differ
}

// sceneLoops finds the looping squares in view.
func sceneLoops(scene world.WestgateScene, camera image.Rectangle) []ambientLoop {
	site := ambience().Sites[scene.Site]
	if sceneBackdrop(scene) != nil {
		// A painted backdrop has its own banners and lamps.
		site.Banners, site.Lights = nil, nil
	}
	var loops []ambientLoop
	for y := camera.Min.Y; y < camera.Max.Y; y++ {
		for x := camera.Min.X; x < camera.Max.X; x++ {
			p := expedition.Point{X: x, Y: y}
			tile := tileAt(scene, p)
			if tile.Kind == expedition.Water {
				loops = append(loops, ambientLoop{kind: ambientWater, at: p, variant: (x + 2*y) % 2})
				continue
			}
			// A north wall facing the room holds a banner or a sconce.
			if tile.Kind != expedition.Wall || !tileAt(scene, expedition.Point{X: x, Y: y + 1}).Passable {
				continue
			}
			if b := site.Banners; b != nil && b.Every > 0 && x%b.Every == 0 {
				loops = append(loops, ambientLoop{kind: ambientBanner, at: p, variant: x % 2})
			} else if l := site.Lights; l != nil && l.Every > 0 && (x+1)%l.Every == 0 {
				loops = append(loops, ambientLoop{kind: ambientLight, at: p, variant: x % 2})
			}
		}
	}
	return loops
}

// tileAt is the scene's tile at p, or a wall off its edge.
func tileAt(s world.WestgateScene, p expedition.Point) expedition.Tile {
	if p.Y < 1 || p.Y > len(s.Tiles) || p.X < 1 || p.X > len(s.Tiles[p.Y-1]) {
		return expedition.Tile{Kind: expedition.Wall, Opaque: true}
	}
	return s.Tiles[p.Y-1][p.X-1]
}

// loopKey names a loop's drawings at a size.
func loopKey(l ambientLoop, site string, size int) string {
	return "loop:" + l.kind + "/" + site + "/" + strconv.Itoa(l.variant) + "@" + strconv.Itoa(size)
}

// loopGap is how long each drawing of a loop shows.
func loopGap(kind string) time.Duration {
	switch kind {
	case ambientWater:
		return time.Duration(ambience().Water.GapMS) * time.Millisecond
	case ambientLight:
		return 150 * time.Millisecond
	}
	return 320 * time.Millisecond
}

// loopArt draws the frames of a loop, starting on its variant's beat.
func loopArt(kind, site string, variant, size int) []*image.RGBA {
	frames := make([]*image.RGBA, loopFrames)
	for i := range frames {
		frames[i] = loopFrame(kind, site, (i+variant*2)%loopFrames, size)
	}
	return frames
}

func loopFrame(kind, site string, frame, size int) *image.RGBA {
	if painted, ok := paintedLoop(kind, site, frame, size); ok {
		return painted
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	u := float64(size) / 32
	phase := float64(frame) / loopFrames * 2 * math.Pi
	switch kind {
	case ambientWater:
		// Two soft glints drift downstream and fade in and out.
		for i, row := range []float64{10, 22} {
			x := math.Mod(4+float64(frame)*7+float64(i)*13, 32)
			a := .28 + .14*math.Sin(phase+float64(i)*math.Pi)
			cover(img, u, rgba(214, 238, 244), a, func(px, py float64) float64 {
				dx, dy := px-x, py-row
				return inside(math.Abs(dy+.6*math.Sin(dx/2)) <= .7 && math.Abs(dx) <= 4.5)
			})
		}
	case ambientBanner:
		cloth, trim := rgba(142, 43, 39), rgba(216, 180, 90)
		if b := ambience().Sites[site].Banners; b != nil && len(b.Colors) >= 2 {
			cloth, trim = hexColor(b.Colors[0], cloth), hexColor(b.Colors[1], trim)
		}
		line(img, u, pt(8, 4), pt(24, 4), 1.4, rgba(92, 70, 46)) // the pole
		cover(img, u, cloth, 1, func(px, py float64) float64 {
			// The cloth hangs from the pole and sways more toward its foot.
			sway := 1.6 * (py - 5) / 22 * math.Sin(phase+py/5)
			x := px - sway
			tail := 27 - 3*math.Abs(x-16)/6 // a swallowtail foot
			return inside(py >= 5 && py <= tail && x >= 10 && x <= 22)
		})
		cover(img, u, trim, 1, func(px, py float64) float64 {
			sway := 1.6 * (py - 5) / 22 * math.Sin(phase+py/5)
			x := px - sway
			return inside(py >= 9 && py <= 15 && math.Abs(x-16)+math.Abs(py-12) <= 3)
		})
	case ambientLight:
		tint := rgba(255, 210, 122)
		if l := ambience().Sites[site].Lights; l != nil {
			tint = hexColor(l.Tint, tint)
		}
		flick := []float64{1, .82, .95, .76}[frame]
		glow(img, u, pt(16, 14), 13*flick, tint, .32)
		line(img, u, pt(13, 22), pt(19, 22), 1.6, rgba(70, 60, 52)) // the sconce
		line(img, u, pt(16, 22), pt(16, 18), 1.4, rgba(70, 60, 52))
		cover(img, u, tint, 1, func(px, py float64) float64 {
			h := 5 * flick
			return inside(py <= 18 && py >= 18-h && math.Abs(px-16-.5*math.Sin(phase)) <= 1.8*(py-(18-h))/h)
		})
		glow(img, u, pt(16, 16.5), 1.2, rgba(255, 250, 230), .9)
	}
	return img
}

func hexColor(s string, fallback fcolor) fcolor {
	if len(s) != 7 || s[0] != '#' {
		return fallback
	}
	n, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return fallback
	}
	return fcolor{float64(n >> 16 & 0xff), float64(n >> 8 & 0xff), float64(n & 0xff)}
}

// breathLift is how far a standing figure rises now, in device pixels: each
// figure keeps its own beat, so the party doesn't breathe in step.
func breathLift(actor string, now time.Time, size int) int {
	period := time.Duration(ambience().Breath.PeriodMS) * time.Millisecond
	h := fnv.New32a()
	h.Write([]byte(actor))
	t := (now.UnixNano() + int64(h.Sum32())*int64(time.Millisecond)) % int64(period)
	if t < int64(period)*2/5 {
		return max(1, size/24)
	}
	return 0
}

// birdFlight is one crossing of the sky.
type birdFlight struct {
	kind            string
	start           time.Time
	from, bend, end image.Point // in device pixels; a gentle curve
}

const birdTime = 6 * time.Second

// at is where the bird is at progress f, and which wingbeat it shows.
func (f birdFlight) at(now time.Time) (image.Point, int, bool) {
	t := float64(now.Sub(f.start)) / float64(birdTime)
	if t < 0 || t >= 1 {
		return image.Point{}, 0, false
	}
	lerp := func(a, b, c int) int {
		return int((1-t)*(1-t)*float64(a) + 2*(1-t)*t*float64(b) + t*t*float64(c))
	}
	wing := int(now.Sub(f.start)/(140*time.Millisecond)) % 2
	return image.Pt(lerp(f.from.X, f.bend.X, f.end.X), lerp(f.from.Y, f.bend.Y, f.end.Y)), wing, true
}

// nextBird plans a flight across area, entering from a random side, and
// when it should start.
func nextBird(kind string, area image.Rectangle, size int, after time.Duration, now time.Time) birdFlight {
	y := func() int { return area.Min.Y + rand.IntN(max(1, area.Dy()-size)) }
	from, end := image.Pt(area.Min.X-size, y()), image.Pt(area.Max.X, y())
	if rand.IntN(2) == 0 {
		from, end = end, from
	}
	bend := image.Pt((from.X+end.X)/2, (from.Y+end.Y)/2-area.Dy()/4+rand.IntN(max(1, area.Dy()/2)))
	return birdFlight{kind: kind, start: now.Add(after), from: from, bend: bend, end: end}
}

// birdArt draws a crow or a gull with its wings up (0) or down (1), facing
// west or east.
func birdArt(kind string, wing int, west bool, size int) *image.RGBA {
	if painted, ok := paintedBird(kind, wing, west, size); ok {
		return painted
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	u := float64(size) / 32
	body, tip := rgba(34, 32, 38), rgba(20, 20, 24)
	if kind == "gull" {
		body, tip = rgba(238, 238, 232), rgba(60, 62, 66)
	}
	lift := -5.0
	if wing == 1 {
		lift = 4
	}
	// A soft shadow keeps the silhouette readable over any ground.
	glow(img, u, pt(16, 17), 9, rgba(0, 0, 0), .12)
	for _, side := range []float64{-1, 1} {
		elbow := pt(16+6*side, 15+lift*.6)
		line(img, u, pt(16, 16), elbow, 2, body)
		line(img, u, elbow, pt(16+12*side, 15+lift), 1.4, tip)
	}
	glow(img, u, pt(16, 16.5), 2.6, body, 1)
	return img
}
