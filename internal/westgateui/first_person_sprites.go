package westgateui

import (
	"encoding/json"
	"image"
	"math"
	"strconv"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
)

// In first person the walls, floor and sky stay one painted image, and the
// figures, shots, strikes and spells stand in it as scaled sprites: their
// art goes up once and the terminal sizes it for its depth. A foe walking
// toward the eye grows square by square with nothing but placements sent.

// Placement IDs of first-person effects and the bird; figures use figureID.
const (
	spriteDepthEffect uint32 = 7 << 10
	spriteDepthBird   uint32 = 8 << 10
	billboardSize            = 128 // content size of figure art, before padding
	depthEffectSize          = 64
)

// floorPoint is a spot on the board in squares; the centre of square p is
// p.X+.5, p.Y+.5.
type floorPoint struct{ x, y float64 }

func squareCentre(p expedition.Point) floorPoint {
	return floorPoint{float64(p.X) + .5, float64(p.Y) + .5}
}

// depthAt is how far ahead of the eye a floor point lies, and the view
// column of its centre. ok is false behind the eye or beyond the far plane.
func (p *perspective) depthAt(at floorPoint) (depth, column float64, ok bool) {
	offset := direction{at.x - p.eye.x, at.y - p.eye.y}
	depth = offset.dot(p.forward)
	if depth <= 0 || depth >= viewFar {
		return 0, 0, false
	}
	return depth, viewCenter + offset.dot(p.forward.right())*viewFocal/depth, true
}

// floorRow is the view row where the floor at depth meets the eye's line.
func floorRow(depth float64) float64 { return viewHorizon + eyeHeight*viewFocal/depth }

// hidden reports whether a wall stands in front of depth in view column x,
// or x is off the view.
func (p *perspective) hidden(x int, depth float64) bool {
	return x < 0 || x >= viewWidth || depth >= p.walls[x].depth
}

// toDevice maps a rectangle in view pixels onto the screen.
func (b *board) toDevice(r image.Rectangle) image.Rectangle {
	m := b.layout.mapPixels
	sx, sy := float64(m.Dx())/viewWidth, float64(m.Dy())/viewHeight
	at := func(x, y int) image.Point {
		return m.Min.Add(image.Pt(int(math.Round(float64(x)*sx)), int(math.Round(float64(y)*sy))))
	}
	return image.Rectangle{Min: at(r.Min.X, r.Min.Y), Max: at(r.Max.X, r.Max.Y)}
}

// firstPersonSprites lists the billboards and effects standing in the view.
func (b *board) firstPersonSprites() []scaledSprite {
	view := b.projection
	if view == nil {
		return nil
	}
	scene, now := b.figureScene, time.Now()
	walk, walking := glide{}, false
	if b.moves != nil && !b.reduced {
		walk, walking = b.moves.gliding(now)
	}
	var sprites []scaledSprite
	for _, actor := range scene.Actors {
		if actor.Escaped || actor.Destroyed || actor.Crew == expedition.Safe {
			continue
		}
		at := squareCentre(actor.At)
		if walking && actor.ID == walk.actor && actor.At == walk.from {
			to := squareCentre(walk.to)
			at = floorPoint{at.x + (to.x-at.x)*walk.progress, at.y + (to.y-at.y)*walk.progress}
		}
		if s, ok := b.billboard(actor, at, now); ok {
			sprites = append(sprites, s)
		}
	}
	if b.moves != nil && !b.reduced {
		if e, progress, ok := b.moves.showing(now); ok {
			sprites = append(sprites, b.depthEffect(e, progress)...)
		}
	}
	if bird, ok := b.depthBird(now); ok {
		sprites = append(sprites, bird)
	}
	// Nothing reaches past the view's frame.
	for i := range sprites {
		sprites[i].clip = b.layout.mapPixels
	}
	return sprites
}

// billboard stands a figure at a floor point: art the size of its depth,
// with the columns a nearer wall covers cut away.
func (b *board) billboard(actor expedition.Actor, at floorPoint, now time.Time) (scaledSprite, bool) {
	view := b.projection
	depth, column, ok := view.depthAt(at)
	if !ok || column < -viewWidth/2 || column >= 3*viewWidth/2 {
		return scaledSprite{}, false
	}
	master, bottom := b.billboardMaster(actor)
	pixels := master.Bounds().Dx()
	// The same sizes as the painted view, so the two agree.
	side := max(1, int(viewFocal*.91/depth))
	left, floor := int(column)-side/2, int(floorRow(depth))
	top := floor - bottom*side/pixels
	var cut []byte // one mark per view column of the figure
	visible := false
	for x := left; x < left+side; x++ {
		if view.hidden(x, depth) {
			cut = append(cut, 'x')
		} else {
			cut = append(cut, '.')
			visible = true
		}
	}
	if !visible {
		return scaledSprite{}, false
	}
	// Shade by the nearest square's depth, as the painted view does for a
	// figure standing still, so a figure on the move changes art only once
	// a square rather than every frame.
	shaded := math.Round(depth)
	light := max(44, 100-int(shaded*5))
	clipped := top < 0 || top+side > viewHeight
	name := b.billboardKey(actor) + "/" + strconv.Itoa(light)
	if clipped || containsByte(cut, 'x') {
		name += "/" + strconv.Itoa(side) + "/" + strconv.Itoa(top) + "/" + string(cut)
	}
	art := b.depthArt[name]
	if art == nil {
		mult := max(1, billboardSize/pixels)
		size := pixels * mult
		content := image.NewRGBA(image.Rect(0, 0, size, size))
		for cy := range size {
			y := top + cy*side/size
			if y < 0 || y >= viewHeight {
				continue
			}
			for cx := range size {
				if cut[cx*side/size] == 'x' {
					continue
				}
				c := master.RGBAAt(cx/mult, cy/mult)
				if c.A >= 128 {
					content.SetRGBA(cx, cy, shade(c, shaded))
				}
			}
		}
		art = padded(content)
		b.keepDepthArt(name, art)
	}
	rect := b.toDevice(image.Rect(left, top, left+side, top+side))
	if b.lively() && actor.Condition() == expedition.Conscious {
		rect = rect.Sub(image.Pt(0, breathLift(actor.ID, now, rect.Dy()/2)))
	}
	return scaledSprite{id: figureID(actor.ID), art: art, at: rect, z: depthZ(depth), name: name, clip: b.layout.mapPixels}, true
}

func containsByte(s []byte, c byte) bool {
	for _, b := range s {
		if b == c {
			return true
		}
	}
	return false
}

// depthZ stacks nearer sprites over farther ones.
func depthZ(depth float64) int32 { return 10 + int32((viewFar-depth)*8) }

// billboardMaster is a figure's art in first person, and the row below its
// feet.
func (b *board) billboardMaster(actor expedition.Actor) (*image.RGBA, int) {
	key := b.billboardKey(actor)
	if m, ok := b.billboards[key]; ok {
		return m.art, m.bottom
	}
	art := b.assets.billboardArt(b.figureScene, actor, b.figureFrames[actor.ID])
	bottom := 0
	for y := range art.Bounds().Dy() {
		for x := range art.Bounds().Dx() {
			if art.RGBAAt(x, y).A >= 128 {
				bottom = y + 1
				break
			}
		}
	}
	if b.billboards == nil || len(b.billboards) > 64 {
		b.billboards = make(map[string]billboardMaster)
	}
	b.billboards[key] = billboardMaster{art, bottom}
	return art, bottom
}

type billboardMaster struct {
	art    *image.RGBA
	bottom int
}

func (b *board) billboardKey(actor expedition.Actor) string {
	posed := actor
	posed.At = expedition.Point{}
	key, _ := json.Marshal(struct {
		Actor expedition.Actor
		Frame string
	}{posed, b.figureFrames[actor.ID]})
	return string(key)
}

func (b *board) keepDepthArt(name string, art *image.RGBA) {
	if b.depthArt == nil || len(b.depthArt) > 256 {
		b.depthArt = make(map[string]*image.RGBA)
	}
	b.depthArt[name] = art
}

// depthEffect places an effect in the view: a shot shrinking or swelling
// along its flight, a strike on its target, a spell's ring lying flat on
// each floor square it covers.
func (b *board) depthEffect(e effect, progress float64) []scaledSprite {
	view := b.projection
	frame := min(effectFrames(e.kind)-1, int(progress*float64(effectFrames(e.kind))))
	art := func(direction int) (*image.RGBA, string) {
		name := "effect/" + e.kind + "/" + strconv.Itoa(frame) + "/" + strconv.Itoa(direction)
		if a := b.depthArt[name]; a != nil {
			return a, name
		}
		a := padded(effectArt(e.kind, frame, direction, min(e.amount, 8), depthEffectSize))
		b.keepDepthArt(name, a)
		return a, name
	}
	// The middle of a figure standing at a floor point, and its height.
	figure := func(at floorPoint) (x, y, side float64, ok bool) {
		depth, column, ok := view.depthAt(at)
		if !ok || view.hidden(int(column), depth) {
			return 0, 0, 0, false
		}
		side = viewFocal * .91 / depth
		return column, floorRow(depth) - side*.45, side, true
	}
	box := func(x, y, w, h float64) image.Rectangle {
		return b.toDevice(image.Rect(int(x-w/2), int(y-h/2), int(x+w/2+.5), int(y+h/2+.5)))
	}
	switch {
	case effectFrames(e.kind) == 1 && e.from != e.to:
		from, to := squareCentre(e.from), squareCentre(e.to)
		at := floorPoint{from.x + (to.x-from.x)*progress, from.y + (to.y-from.y)*progress}
		x, y, side, ok := figure(at)
		if !ok {
			return nil
		}
		// Point the shot the way it crosses the screen.
		heading := 0
		if fx, fy, _, okFrom := figure(from); okFrom {
			if tx, ty, _, okTo := figure(to); okTo && (tx != fx || ty != fy) {
				heading = (int(math.Round(math.Atan2(ty-fy, tx-fx)/(math.Pi/8))) + 16) % 16
			}
		}
		a, name := art(heading)
		return []scaledSprite{{id: spriteDepthEffect, art: a, at: box(x, y, side*.6, side*.6), z: 120, name: name}}
	case e.kind == effectBurst || e.kind == effectEmber:
		cells := e.cells
		if len(cells) == 0 {
			cells = []expedition.Point{e.to}
		}
		var out []scaledSprite
		a, name := art(0)
		for i, c := range cells {
			// The ring lies on the floor: as wide as the square across, as
			// tall as the square runs away from the eye.
			r, ok := view.floorSquare(c)
			if !ok {
				continue
			}
			out = append(out, scaledSprite{id: spriteDepthEffect + 1 + uint32(i), art: a, at: b.toDevice(r), z: 9, name: name})
		}
		return out
	default:
		x, y, side, ok := figure(squareCentre(e.to))
		if !ok {
			return nil
		}
		a, name := art(0)
		return []scaledSprite{{id: spriteDepthEffect, art: a, at: box(x, y, side*.8, side*.8), z: 120, name: name}}
	}
}

// floorSquare is the view rectangle that square c covers on the floor, if
// its middle is in sight.
func (p *perspective) floorSquare(c expedition.Point) (image.Rectangle, bool) {
	centre := squareCentre(c)
	depth, column, ok := p.depthAt(centre)
	if !ok || p.hidden(int(column), depth) {
		return image.Rectangle{}, false
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, corner := range []floorPoint{{centre.x - .5, centre.y - .5}, {centre.x + .5, centre.y - .5}, {centre.x - .5, centre.y + .5}, {centre.x + .5, centre.y + .5}} {
		d, x, ok := p.depthAt(corner)
		if !ok || d < .3 {
			return image.Rectangle{}, false
		}
		y := floorRow(d)
		minX, maxX, minY, maxY = math.Min(minX, x), math.Max(maxX, x), math.Min(minY, y), math.Max(maxY, y)
	}
	return image.Rect(int(minX), int(minY), int(math.Ceil(maxX)), int(math.Ceil(maxY))), true
}

// depthBird is a bird crossing the sky outdoors.
func (b *board) depthBird(now time.Time) (scaledSprite, bool) {
	at, wing, flying := b.bird.at(now)
	if !flying || !b.lively() {
		return scaledSprite{}, false
	}
	west := b.bird.end.X < b.bird.from.X
	name := "bird/" + b.bird.kind + "/" + strconv.Itoa(wing) + "/" + strconv.FormatBool(west)
	art := b.depthArt[name]
	if art == nil {
		art = padded(birdArt(b.bird.kind, wing, west, depthEffectSize))
		b.keepDepthArt(name, art)
	}
	size := b.depthBirdSize()
	return scaledSprite{id: spriteDepthBird, art: art, at: image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}, z: 130, name: name}, true
}

func (b *board) depthBirdSize() int { return max(8, b.layout.mapPixels.Dx()/12) }

// depthSky is the band of sky a bird may cross, in device pixels.
func (b *board) depthSky() image.Rectangle {
	return b.toDevice(image.Rect(0, 4, viewWidth, viewHorizon*2/3))
}

// viewKey says which first-person view the projection holds.
type viewKey struct {
	revision int64
	tiles    *expedition.Tile
	eye      expedition.Point
	facing   int
	frame    string
	live     bool
}
