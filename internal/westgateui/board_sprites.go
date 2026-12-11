package westgateui

import (
	"encoding/json"
	"hash/fnv"
	"image"
	"math/rand/v2"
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
	spriteBird   uint32 = 5 << 10
	spriteLoop   uint32 = 6 << 10 // one per square of water, banner or light
	spriteWall   uint32 = 7 << 10 // one per figure standing behind a raised wall
	spriteGlow   uint32 = 8 << 10 // light thrown by lanterns and effects
	spriteLamp   uint32 = 9 << 10 // flickering painted lamps
)

// wantSprites reports whether the board can place its figures as sprites:
// on the decorated tactical board or the padded compact map, with no dialog
// over it, where one board pixel is one terminal pixel. Elsewhere the
// figures are painted into the board image as before.
func (b *board) wantSprites() bool {
	g, v := b.layout.geometry, b.layout
	if b.paintFigures || !(v.decorated() || v.padded()) || b.dialogOpen() || !g.Measured || g.Cells.X < 1 || g.Cells.Y < 1 {
		return false
	}
	cells, size := image.Rect(1, 1, g.Cells.X+1, g.Cells.Y+1), g.Pixels
	if v.padded() {
		p := v.panel
		cells, size = image.Rect(p.Col, p.Row, p.Col+p.Cols, p.Row+p.Rows), v.panelPixels.Size()
	}
	where, ok := kitty.NewViewport(g.Cells, g.Pixels).FramePlacement(cells, 0)
	return ok && where.MapsPixels(size)
}

// presentSprites places the figures and markers over the board image, or
// takes them away when the board paints its figures itself.
func (b *board) presentSprites() error {
	if !b.spriteMode {
		return b.send(b.sprites.hide())
	}
	g := b.layout.geometry
	cell := image.Pt(g.Pixels.X/g.Cells.X, g.Pixels.Y/g.Cells.Y)
	var tactical []sprite
	var standing []scaledSprite
	if b.firstPerson {
		standing = b.firstPersonSprites()
	} else {
		tactical = b.boardSprites()
	}
	out, err := b.sprites.present(tactical, append(b.effectWarmup(), b.ambientWarmup()...), b.layout.tilePixels, cell)
	if err != nil {
		return err
	}
	loops, err := b.sprites.presentLoops(b.boardLoops(), cell)
	if err != nil {
		return err
	}
	scaled, err := b.sprites.presentScaled(standing, cell, g.Pixels)
	if err != nil {
		return err
	}
	return b.send(out + loops + scaled)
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
		if z == zFigure && actor.Condition() == expedition.Conscious && b.lively() {
			at.Y -= breathLift(actor.ID, time.Now(), size)
		}
		if walking && actor.ID == walk.actor && actor.At == walk.from {
			// Part way to the next square: the placement's pixel offset
			// carries the figure between squares.
			step := square(walk.to).Sub(at)
			at = at.Add(image.Pt(int(float64(step.X)*walk.progress+.5), int(float64(step.Y)*walk.progress+.5)))
		}
		sprites = append(sprites, sprite{id: figureID(actor.ID), art: b.litSprite(scene, actor, b.figureSprite(scene, actor, size), size), at: at, z: z})
		if carriesLight(actor) {
			if pool := b.glowArt("lantern", lanternLight, 1, size); pool != nil {
				sprites = append(sprites, sprite{id: spriteGlow + uint32(len(sprites)%512), art: pool, at: at.Sub(image.Pt(size, size)), z: zGround, clip: b.layout.mapPixels})
			}
		}
	}
	// A raised wall's top stands over the square north of it: lay that
	// part of the wall over any figure there, so the figure stands behind.
	if b.occluder != nil {
		seen := map[expedition.Point]bool{}
		for _, actor := range sceneFigures(scene, camera) {
			squares := []expedition.Point{actor.At}
			if walking && actor.ID == walk.actor {
				squares = append(squares, walk.to)
			}
			for _, p := range squares {
				if seen[p] || !inView(p) {
					continue
				}
				seen[p] = true
				if art := occluderSquare(b.occluder, camera, p, size); art != nil {
					sprites = append(sprites, sprite{id: spriteWall + uint32(len(seen)), art: art, at: square(p), z: zWall})
				}
			}
		}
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
	if !b.port.KittyFrames().Animate && b.lively() {
		// Without terminal-side play, banners and lights swap drawings on
		// the sheet; water, which covers many squares, stays still.
		now := time.Now()
		for i, l := range sceneLoops(scene, camera) {
			if l.kind == ambientWater {
				continue
			}
			frame := int(now.UnixMilli()/loopGap(l.kind).Milliseconds()) % loopFrames
			sprites = append(sprites, sprite{id: spriteLoop + uint32(i), art: b.loopDrawings(l, scene.Site, size)[frame], at: square(l.at), z: zGround})
		}
		for i, f := range b.lampFlickers(scene, camera, size) {
			frame := int(now.UnixMilli()/lampGap.Milliseconds()) % len(f.frames)
			sprites = append(sprites, sprite{id: spriteLamp + uint32(i), art: f.frames[frame], at: square(f.at), z: zGround})
		}
	}
	if at, wing, ok := b.bird.at(time.Now()); ok && b.lively() {
		sprites = append(sprites, sprite{id: spriteBird, art: b.birdDrawing(b.bird.kind, wing, b.bird.end.X < b.bird.from.X, size), at: at, z: zSky, clip: b.layout.mapPixels})
	}
	if b.moves != nil && !b.reduced {
		if e, progress, ok := b.moves.showing(time.Now()); ok {
			for i, cell := range effectSquares(e, progress, square, inView) {
				sprites = append(sprites, sprite{id: spriteEffect + uint32(i), art: b.effectSprite(e, progress, size), at: cell, z: zEffect})
				// The effect lights the floor around it, fading as it ends.
				if tint, strength, ok := effectLight(e.kind); ok && i < 64 {
					fade := []float64{1, .7, .4}[min(2, int(progress*3))]
					if pool := b.glowArt(e.kind+strconv.Itoa(int(fade*10)), tint, strength*fade, size); pool != nil {
						sprites = append(sprites, sprite{id: spriteGlow + 512 + uint32(i), art: pool, at: cell.Sub(image.Pt(size, size)), z: zGround, clip: b.layout.mapPixels})
					}
				}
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
	if b.moves == nil || b.reduced || b.firstPerson || len(b.moves.effects) == 0 {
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
		Marked bool
	}{posed, scene.Threat, b.figureFrames[actor.ID], scene.Site, size, b.layout.decorated()})
	if err == nil {
		if art := b.figureArt[string(key)]; art != nil {
			return art
		}
	}
	art := b.assets.figureTile(scene, actor, b.figureFrames[actor.ID], size)
	// The roster's letters label runners on the decorated board only, as
	// the painted board does.
	if _, _, runner := runnerMark(actor); runner && b.layout.decorated() {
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

// lively reports whether idle life that costs bytes on the line may move:
// not with reduced motion, and not on a slow simulated line.
func (b *board) lively() bool {
	if b.reduced {
		return false
	}
	baud := b.port.Ctx.BaudRate
	return baud == 0 || baud >= 19200
}

// boardLoops lists the water, banners and lights the terminal plays by
// itself, where it can.
func (b *board) boardLoops() []loop {
	if b.reduced || b.firstPerson || !b.port.KittyFrames().Animate {
		return nil
	}
	camera, size, origin := b.layout.camera, b.layout.tilePixels, b.layout.mapPixels.Min
	var loops []loop
	for i, f := range b.lampFlickers(b.figureScene, camera, size) {
		loops = append(loops, loop{id: spriteLamp + uint32(i), key: f.key, frames: f.frames, gap: lampGap,
			at: origin.Add(image.Pt(f.at.X, f.at.Y).Sub(camera.Min).Mul(size)), z: zGround})
	}
	for i, l := range sceneLoops(b.figureScene, camera) {
		if i >= 1<<10 {
			break
		}
		loops = append(loops, loop{id: spriteLoop + uint32(i), key: loopKey(l, b.figureScene.Site, size),
			frames: b.loopDrawings(l, b.figureScene.Site, size), gap: loopGap(l.kind),
			at: origin.Add(image.Pt(l.at.X, l.at.Y).Sub(camera.Min).Mul(size)), z: zGround})
	}
	return loops
}

// loopDrawings draws a loop's frames once and keeps them.
func (b *board) loopDrawings(l ambientLoop, site string, size int) []*image.RGBA {
	key := loopKey(l, site, size)
	if frames := b.loopArt[key]; frames != nil {
		return frames
	}
	if b.loopArt == nil {
		b.loopArt = make(map[string][]*image.RGBA)
	}
	frames := loopArt(l.kind, site, l.variant, size)
	b.loopArt[key] = frames
	return frames
}

func (b *board) birdDrawing(kind string, wing int, west bool, size int) *image.RGBA {
	key := "bird:" + kind + "/" + strconv.Itoa(wing) + "/" + strconv.FormatBool(west) + "@" + strconv.Itoa(size)
	if art := b.figureArt[key]; art != nil {
		return art
	}
	art := birdArt(kind, wing, west, size)
	if b.figureArt == nil {
		b.figureArt = make(map[string]*image.RGBA)
	}
	b.figureArt[key] = art
	return art
}

// ambientWarmup lists the swapped drawings of banners, lights and the bird,
// so they join the sheet together rather than one upload at a time.
func (b *board) ambientWarmup() []*image.RGBA {
	if !b.lively() || b.firstPerson {
		return nil
	}
	size := b.layout.tilePixels
	var warm []*image.RGBA
	if !b.port.KittyFrames().Animate {
		seen := make(map[string]bool)
		for _, l := range sceneLoops(b.figureScene, b.layout.camera) {
			if key := loopKey(l, b.figureScene.Site, size); l.kind != ambientWater && !seen[key] {
				seen[key] = true
				warm = append(warm, b.loopDrawings(l, b.figureScene.Site, size)...)
			}
		}
	}
	if bird := ambience().Sites[b.figureScene.Site].Bird; bird != nil {
		for _, west := range []bool{false, true} {
			warm = append(warm, b.birdDrawing(bird.Kind, 0, west, size), b.birdDrawing(bird.Kind, 1, west, size))
		}
	}
	return warm
}

// ambientDue reports whether idle life has moved since the board last
// placed it, and plans the next bird.
func (b *board) ambientDue(now time.Time) bool {
	if !b.spriteMode || !b.lively() {
		return false
	}
	scene := b.figureScene
	if bird := ambience().Sites[scene.Site].Bird; bird != nil && now.After(b.bird.start.Add(birdTime)) {
		lo, hi := bird.EveryS[0], max(bird.EveryS[0], bird.EveryS[1])
		wait := time.Duration(lo+rand.IntN(hi-lo+1)) * time.Second
		area := image.Rectangle{Min: b.layout.mapPixels.Min, Max: b.layout.mapPixels.Min.Add(b.layout.camera.Size().Mul(b.layout.tilePixels))}
		size := b.layout.tilePixels
		if b.firstPerson {
			area, size = b.depthSky(), b.depthBirdSize()
		}
		b.bird = nextBird(bird.Kind, area, size, wait, now)
	}
	quantum := int64(250)
	if _, _, flying := b.bird.at(now); flying {
		quantum = 70
	}
	tick := now.UnixMilli() / quantum
	if tick == b.ambientTick {
		return false
	}
	b.ambientTick = tick
	return true
}
