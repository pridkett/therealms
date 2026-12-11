package westgateui

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/kittytest"
	"github.com/pridkett/therealms/world"
)

func TestSceneLoopsFindWaterBannersAndLights(t *testing.T) {
	wall, floor, water := expedition.Tile{Kind: expedition.Wall}, expedition.Tile{Passable: true}, expedition.Tile{Kind: expedition.Water}
	row := func(t expedition.Tile) []expedition.Tile {
		r := make([]expedition.Tile, 8)
		for i := range r {
			r[i] = t
		}
		return r
	}
	scene := world.WestgateScene{Site: expedition.CastleSite, Tiles: [][]expedition.Tile{row(wall), row(floor), row(water), row(wall)}}
	loops := sceneLoops(scene, image.Rect(1, 1, 9, 5))
	count := map[string]int{}
	for _, l := range loops {
		count[l.kind]++
		if l.kind == ambientBanner && l.at.Y != 1 {
			t.Fatalf("a banner hangs only on a wall facing the room: %+v", l)
		}
	}
	if count[ambientWater] != 8 || count[ambientBanner] != 2 || count[ambientLight] != 0 {
		t.Fatalf("castle loops: %v", count)
	}
	scene.Site = expedition.LibrarySite
	count = map[string]int{}
	for _, l := range sceneLoops(scene, image.Rect(1, 1, 9, 5)) {
		count[l.kind]++
	}
	if count[ambientLight] == 0 || count[ambientBanner] != 0 {
		t.Fatalf("the archive should have lights, not banners: %v", count)
	}
	if ambience().Sites[expedition.AmbushSite].Bird == nil || ambience().Sites[expedition.LibrarySite].Bird != nil {
		t.Fatal("birds fly outdoors only")
	}
	for _, kind := range []string{ambientWater, ambientBanner, ambientLight} {
		frames := loopArt(kind, expedition.CastleSite, 0, 40)
		if len(frames) != loopFrames || artKey(frames[0]) == artKey(frames[1]) {
			t.Fatalf("%s should move between frames", kind)
		}
	}
}

// waterBoard is the ambush board with a pool of water by the first figure.
func waterBoard(t *testing.T, term *spriteTerminal) *board {
	b := spriteBoard(t, term, false)
	b.port.Ctx.BaudRate = 9600 // no breathing or bird: only the loops
	at := b.data.Actors[0].At
	for _, d := range []image.Point{{0, 2}, {1, 2}, {0, 3}} {
		b.data.Tiles[at.Y+d.Y-1][at.X+d.X-1] = expedition.Tile{Kind: expedition.Water}
	}
	return b
}

func TestBoardHandsWaterToTheTerminalToPlay(t *testing.T) {
	term := openSpriteTerminalWith(t, kitty.FrameCapabilities{Animate: true}, 100, 40)
	b := waterBoard(t, term)
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	first := term.take()
	// Two variants of water, so neighbouring squares ripple out of step.
	if loops := strings.Count(first, ",s=3,"); loops != 2 || strings.Count(first, "a=f,") != loops*(loopFrames-1) {
		t.Fatalf("each water drawing should go up once with its loop: %d loops, %d frames", loops, strings.Count(first, "a=f,"))
	}
	if placed := strings.Count(first, "p="+itoa(spriteLoop)) + strings.Count(first, "p="+itoa(spriteLoop+1)) + strings.Count(first, "p="+itoa(spriteLoop+2)); placed != 3 {
		t.Fatalf("each water square should be placed once, got %d", placed)
	}
	// The terminal plays the ripple by itself: the water's squares change
	// from one moment to the next, the figures beside it do not.
	screen := kittytest.New(100, 40, image.Pt(10, 20))
	start := time.Now()
	screen.SetClock(func() time.Time { return start })
	screen.Write(first)
	if screen.Errors() != 0 {
		t.Fatalf("the terminal rejected %d Kitty commands", screen.Errors())
	}
	square := func(p expedition.Point) image.Rectangle {
		at := b.layout.mapPixels.Min.Add(image.Pt(p.X, p.Y).Sub(b.layout.camera.Min).Mul(b.layout.tilePixels))
		return image.Rectangle{Min: at, Max: at.Add(image.Pt(b.layout.tilePixels, b.layout.tilePixels))}
	}
	pool, beside := square(expedition.Point{X: b.data.Actors[0].At.X, Y: b.data.Actors[0].At.Y + 2}), square(b.data.Actors[0].At)
	now, later := screen.ImageAt(start), screen.ImageAt(start.Add(loopGap(ambientWater)+loopGap(ambientWater)/2))
	if sameIn(now, later, pool) || !sameIn(now, later, beside) {
		t.Fatal("the water should ripple on its own while the rest of the board holds still")
	}

	// Idling costs nothing: the terminal plays the water.
	for range 5 {
		b.motionDirty = true
		if err := b.paint(nil); err != nil {
			t.Fatal(err)
		}
	}
	if idle := term.take(); idle != "" {
		t.Fatalf("idling sent %d bytes: %q", len(idle), idle)
	}
	b.reduced = true
	b.motionDirty = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(term.take(), "a=d") {
		t.Fatal("reduced motion should take the water's loops away")
	}
}

func TestBoardSwapsBannersAndFliesABirdWithoutTerminalPlay(t *testing.T) {
	term := openSpriteTerminal(t)
	b := spriteBoard(t, term, false)
	b.data.Site = expedition.FerrySite // banners on the walls, gulls overhead
	b.figureArt = nil
	at := b.data.Actors[0].At
	// A stretch of north wall over open floor, as in the hall.
	for x := at.X - 2; x <= at.X+2; x++ {
		b.data.Tiles[at.Y-3][x-1] = expedition.Tile{Kind: expedition.Wall, Opaque: true}
		b.data.Tiles[at.Y-2][x-1] = expedition.Tile{Passable: true}
	}
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	first := term.take()
	screen := kittytest.New(100, 40, image.Pt(10, 20))
	screen.Write(first)
	if screen.Errors() != 0 || strings.Contains(first, "a=f,") {
		t.Fatal("without terminal play the banners must come from the sheet")
	}
	banner := -1
	for i, l := range sceneLoops(b.figureScene, b.layout.camera) {
		if l.kind == ambientBanner {
			banner = i
		}
	}
	if banner < 0 {
		t.Fatal("no banner hung")
	}
	if _, ok := placedAt(first, spriteLoop+uint32(banner), image.Pt(10, 20)); !ok {
		t.Fatal("the banner was not placed")
	}

	// A bird crossing is a placement that moves; it sends no art once the
	// sheet holds its two wingbeats.
	b.bird = birdFlight{kind: "gull", start: time.Now().Add(-2 * time.Second), from: image.Pt(0, 100), bend: image.Pt(400, 50), end: image.Pt(800, 100)}
	b.motionDirty = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	b.bird.start = b.bird.start.Add(-time.Second)
	b.motionDirty = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	flight := term.take()
	if kittytest.Uploaded(flight) {
		t.Fatal("the bird's flight uploaded art")
	}
	if at, ok := placedAt(flight, spriteBird, image.Pt(10, 20)); !ok || at.X < 300 {
		t.Fatalf("the bird should be half way across: %v %v", at, ok)
	}
	b.bird.start = time.Now().Add(-birdTime)
	b.motionDirty = true
	if err := b.paint(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(term.take(), "a=d") {
		t.Fatal("the bird should leave once it has crossed")
	}
}

func itoa(n uint32) string { return strconvU(n) }

func strconvU(n uint32) string {
	var b [10]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			return string(b[i:])
		}
	}
}

func sameIn(a, b *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}
