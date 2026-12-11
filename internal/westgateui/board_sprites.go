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
	out, err := b.sprites.present(b.boardSprites(), b.layout.tilePixels, cell)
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
	return sprites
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
