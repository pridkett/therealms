package westgateui

import (
	"encoding/json"
	"hash/fnv"
	"image"
	"strconv"
	"time"

	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
	"golang.org/x/image/font"
)

func groundOf(data world.WestgateScene, v viewport) groundKey {
	key := groundKey{revision: data.Revision, camera: v.camera, size: v.tilePixels}
	if len(data.Tiles) > 0 && len(data.Tiles[0]) > 0 {
		key.tiles = &data.Tiles[0][0]
	}
	return key
}

// groundKey says which ground the board image holds in sprite mode. Figures
// moving or animating leave it alone; a new receipt or camera repaints it.
type groundKey struct {
	revision int64
	camera   image.Rectangle
	size     int
	tiles    *expedition.Tile
}

// Placement IDs of the markers; figures take IDs hashed from their names.
const (
	spriteFocus  uint32 = 1
	spriteThreat uint32 = 2
	spriteAim    uint32 = 1 << 10 // one per aimed square
	spriteRoute  uint32 = 2 << 10 // one per step of the previewed route
	spriteEffect uint32 = 3 << 10 // one per square an effect covers
)

// wantSprites reports whether the board can place its figures as sprites:
// on the decorated tactical board, with no dialog over it, where one board
// pixel is one terminal pixel. Elsewhere the figures are painted into the
// board image as before.
func (b *board) wantSprites() bool {
	g := b.layout.geometry
	if b.paintFigures || !b.layout.decorated() || b.firstPerson || b.dialogOpen() || !g.Measured || g.Cells.X < 1 || g.Cells.Y < 1 {
		return false
	}
	where, ok := kitty.NewViewport(g.Cells, g.Pixels).FramePlacement(image.Rect(1, 1, g.Cells.X+1, g.Cells.Y+1), 0)
	return ok && where.MapsPixels(g.Pixels)
}

// presentSprites places the figures and markers over the board image, or
// takes them away when the board paints its figures itself.
func (b *board) presentSprites() error {
	if !b.spriteMode {
		return b.send(b.sprites.hide())
	}
	g := b.layout.geometry
	cell := image.Pt(g.Pixels.X/g.Cells.X, g.Pixels.Y/g.Cells.Y)
	out, err := b.sprites.present(b.boardSprites(), b.effectWarmup(), b.layout.tilePixels, cell)
	if err != nil {
		return err
	}
	return b.send(out)
}

// boardSprites lists every figure and marker on the visible board.
func (b *board) boardSprites() []sprite {
	camera, size := b.layout.camera, b.layout.tilePixels
	origin := b.layout.mapPixels.Min
	square := func(p expedition.Point) image.Point {
		return origin.Add(image.Pt(p.X, p.Y).Sub(camera.Min).Mul(size))
	}
	inView := func(p expedition.Point) bool { return image.Pt(p.X, p.Y).In(camera) }
	var sprites []sprite
	for i, p := range b.path.Steps {
		if p != b.focus && inView(p) {
			sprites = append(sprites, sprite{id: spriteRoute + uint32(i), art: b.markerArt("route", size), at: square(p), z: zAim})
		}
	}
	scene := b.figureScene
	walk, walking := b.glide(camera)
	for _, actor := range sceneFigures(scene, camera) {
		z := zFigure
		if actor.Condition() == expedition.Dead {
			z = zGround
		}
		at := square(actor.At)
		if walking && actor.ID == walk.actor && actor.At == walk.from {
			// Part way to the next square: the placement's pixel offset
			// carries the figure between squares.
			step := square(walk.to).Sub(at)
			at = at.Add(image.Pt(int(float64(step.X)*walk.progress+.5), int(float64(step.Y)*walk.progress+.5)))
		}
		sprites = append(sprites, sprite{id: figureID(actor.ID), art: b.figureSprite(scene, actor, size), at: at, z: z})
	}
	for i, p := range b.spell.Cells {
		if inView(p) {
			sprites = append(sprites, sprite{id: spriteAim + uint32(i), art: b.markerArt("aim", size), at: square(p), z: zAim})
		}
	}
	if b.assets.threatMark(scene, camera, size) != nil {
		sprites = append(sprites, sprite{id: spriteThreat, art: b.markerArt("threat", size), at: square(scene.Threat.At), z: zAim})
	}
	if inView(b.focus) {
		sprites = append(sprites, sprite{id: spriteFocus, art: b.markerArt("focus", size), at: square(b.focus), z: zFocus})
	}
	if b.moves != nil && !b.reduced {
		if e, progress, ok := b.moves.showing(time.Now()); ok {
			for i, cell := range effectSquares(e, progress, square, inView) {
				sprites = append(sprites, sprite{id: spriteEffect + uint32(i), art: b.effectSprite(e, progress, size), at: cell, z: zEffect})
			}
		}
	}
	return sprites
}

// effectSquares is where an effect's art sits on the board: a shot part way
// along its flight, a burst on each square of its area, anything else on its
// target. Squares off the board are left out.
func effectSquares(e effect, progress float64, square func(expedition.Point) image.Point, inView func(expedition.Point) bool) []image.Point {
	if effectFrames(e.kind) == 1 && e.from != e.to {
		if !inView(e.from) && !inView(e.to) {
			return nil
		}
		a, b := square(e.from), square(e.to)
		return []image.Point{a.Add(image.Pt(int(float64(b.X-a.X)*progress+.5), int(float64(b.Y-a.Y)*progress+.5)))}
	}
	cells := e.cells
	if len(cells) == 0 {
		cells = []expedition.Point{e.to}
	}
	var at []image.Point
	for _, c := range cells {
		if inView(c) {
			at = append(at, square(c))
		}
	}
	return at
}

// effectSprite draws the frame of an effect shown at progress.
func (b *board) effectSprite(e effect, progress float64, size int) *image.RGBA {
	frame := min(effectFrames(e.kind)-1, int(progress*float64(effectFrames(e.kind))))
	return b.effectFrame(e, frame, size)
}

func (b *board) effectFrame(e effect, frame, size int) *image.RGBA {
	direction := 0
	if e.from != e.to {
		direction = heading(e.from, e.to)
	}
	amount := min(e.amount, 8)
	key := "effect:" + e.kind + "@" + strconv.Itoa(size) + "/" + strconv.Itoa(frame) + "/" + strconv.Itoa(direction) + "/" + strconv.Itoa(amount)
	if art := b.figureArt[key]; art != nil {
		return art
	}
	art := effectArt(e.kind, frame, direction, amount, size)
	if b.figureArt == nil {
		b.figureArt = make(map[string]*image.RGBA)
	}
	b.figureArt[key] = art
	return art
}

// effectWarmup lists every frame the playback's effects will show, so the
// first frame of a receipt sends them all in one sheet.
func (b *board) effectWarmup() []*image.RGBA {
	if b.moves == nil || b.reduced || len(b.moves.effects) == 0 {
		return nil
	}
	if b.warmFor == b.moves && b.warmSize == b.layout.tilePixels {
		return b.warm
	}
	b.warmFor, b.warmSize, b.warm = b.moves, b.layout.tilePixels, nil
	for _, e := range b.moves.effects {
		for frame := range effectFrames(e.kind) {
			b.warm = append(b.warm, b.effectFrame(e, frame, b.layout.tilePixels))
		}
	}
	return b.warm
}

// figureID gives each figure its own placement, above the marker IDs.
func figureID(actor string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(actor))
	return h.Sum32() | 1<<24
}

// figureSprite draws a figure's square, with a roadside runner's label, and
// keeps it for the next step: a walking figure looks the same on each square.
func (b *board) figureSprite(scene world.WestgateScene, actor expedition.Actor, size int) *image.RGBA {
	posed := actor
	posed.At = expedition.Point{}
	key, err := json.Marshal(struct {
		Actor  expedition.Actor
		Threat *expedition.Threat
		Frame  string
		Site   string
		Size   int
	}{posed, scene.Threat, b.figureFrames[actor.ID], scene.Site, size})
	if err == nil {
		if art := b.figureArt[string(key)]; art != nil {
			return art
		}
	}
	art := b.assets.figureTile(scene, actor, b.figureFrames[actor.ID], size)
	if _, _, runner := runnerMark(actor); runner {
		marked := image.NewRGBA(art.Bounds())
		copy(marked.Pix, art.Pix)
		p := dashboardPainter{RGBA: marked, faces: make(map[[2]int]font.Face), screen: b.layout.geometry.Pixels}
		paintRunnerMark(&p, image.Point{}, size, actor)
		for _, face := range p.faces {
			_ = face.Close()
		}
		art = marked
	}
	if err == nil {
		if b.figureArt == nil || len(b.figureArt) > 256 {
			b.figureArt = make(map[string]*image.RGBA)
		}
		b.figureArt[string(key)] = art
	}
	return art
}

// markerArt draws the focus frame, a route dot, an aimed square or the
// threat mark on its own square.
func (b *board) markerArt(kind string, size int) *image.RGBA {
	key := kind + "@" + strconv.Itoa(size)
	if art := b.figureArt[key]; art != nil {
		return art
	}
	tile := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	switch kind {
	case "route":
		drawRouteDot(tile, image.Pt(16, 16))
	case "aim":
		outlineAim(tile, image.Rect(1, 1, 2, 2), []expedition.Point{{X: 1, Y: 1}})
	default:
		b.assets.room.draw(tile, kind, image.Point{})
	}
	art := scaleTile(tile, image.Pt(size, size))
	if b.figureArt == nil {
		b.figureArt = make(map[string]*image.RGBA)
	}
	b.figureArt[key] = art
	return art
}

// glide is the step under way during a playback, when both of its squares
// are on the board and figures may move between squares.
func (b *board) glide(camera image.Rectangle) (glide, bool) {
	if b.moves == nil || b.reduced {
		return glide{}, false
	}
	g, ok := b.moves.gliding(time.Now())
	if !ok || !image.Pt(g.from.X, g.from.Y).In(camera) || !image.Pt(g.to.X, g.to.Y).In(camera) {
		return glide{}, false
	}
	return g, true
}

// motionWait is how long the board waits for a key between frames: shorter
// while figures glide, so each square gets a few positions, and longer on a
// slow simulated line, so the pacer never falls behind.
func (b *board) motionWait() time.Duration {
	if !b.spriteMode || b.moves == nil || b.reduced {
		return 50 * time.Millisecond
	}
	if baud := b.port.Ctx.BaudRate; baud > 0 && baud < 9600 {
		return stepDuration / 2
	}
	return stepDuration / 4
}
