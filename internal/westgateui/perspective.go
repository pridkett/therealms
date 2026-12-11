package westgateui

import (
	"cmp"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

const (
	viewWidth   = 320
	viewHeight  = 176
	viewCenter  = 160
	viewHorizon = 73
	viewFocal   = 152.0
	eyeHeight   = 0.72
	wallHeight  = 1.40
	viewFar     = 12.0
)

type direction struct{ x, y float64 }

var headings = [...]direction{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
var headingNames = [...]string{"North", "East", "South", "West"}

func (d direction) right() direction { return direction{-d.y, d.x} }

func (d direction) dot(o direction) float64 { return d.x*o.x + d.y*o.y }

type perspective struct {
	*image.RGBA
	hits [viewWidth * viewHeight]expedition.Point

	// The view's camera and the nearest wall in each column, so figures can
	// be projected and hidden behind walls after the scene is painted.
	eye     direction
	forward direction
	walls   [viewWidth]wallHit
}

func (p *perspective) set(x, y int, c color.RGBA, at expedition.Point) {
	p.SetRGBA(x, y, c)
	p.hits[y*viewWidth+x] = at
}

func inRoom(p expedition.Point) bool {
	return p.X >= 1 && p.X <= expedition.Width && p.Y >= 1 && p.Y <= expedition.Height
}

func sceneTile(s world.WestgateScene, p expedition.Point) expedition.Tile {
	if !inRoom(p) {
		return expedition.Tile{Opaque: true}
	}
	return s.Tiles[p.Y-1][p.X-1]
}

func (a atlas) sample(key string, x, y int) color.RGBA {
	var img image.Image = a.bitmap
	src, ok := a.cells[key]
	if override := a.overrides[key]; override != nil {
		img, src, ok = override, override.Bounds().Min, true
	} else if variants := a.painted[key]; len(variants) > 0 {
		// Painted tiles are four times finer; read the matching texel.
		b := variants[0].Bounds()
		return color.RGBAModel.Convert(variants[0].At(b.Min.X+x*b.Dx()/tileSize, b.Min.Y+y*b.Dy()/tileSize)).(color.RGBA)
	}
	if !ok {
		return color.RGBA{}
	}
	return color.RGBAModel.Convert(img.At(src.X+x, src.Y+y)).(color.RGBA)
}

func shade(c color.RGBA, depth float64) color.RGBA {
	light := max(44, 100-int(depth*5))
	return color.RGBA{R: uint8(int(c.R) * light / 100), G: uint8(int(c.G) * light / 100), B: uint8(int(c.B) * light / 100), A: 255}
}

type wallHit struct {
	point expedition.Point
	depth float64
	texX  int
}

func outdoorSite(site string) bool {
	return site == expedition.AmbushSite || site == world.OrchardSite ||
		site == world.DuelSite || site == expedition.FerrySite
}

// trace crosses square boundaries in the same one-based grid as TileAt.
func trace(data world.WestgateScene, origin, ray direction, outdoors bool) wallHit {
	cell := expedition.Point{X: int(origin.x), Y: int(origin.y)}
	xStep, yStep := 1, 1
	xEdge, yEdge := float64(cell.X+1)-origin.x, float64(cell.Y+1)-origin.y
	if ray.x < 0 {
		xStep, xEdge = -1, origin.x-float64(cell.X)
	}
	if ray.y < 0 {
		yStep, yEdge = -1, origin.y-float64(cell.Y)
	}
	dx, dy := 1/math.Abs(ray.x), 1/math.Abs(ray.y)
	xNext, yNext := xEdge*dx, yEdge*dy
	for min(xNext, yNext) < viewFar {
		depth, u := yNext, origin.x+yNext*ray.x
		if xNext < yNext {
			depth, u = xNext, origin.y+xNext*ray.y
			cell.X += xStep
			xNext += dx
		} else {
			cell.Y += yStep
			yNext += dy
		}
		tile := sceneTile(data, cell)
		if outdoors {
			if !inRoom(cell) {
				break
			}
			if tile.Kind == "" {
				continue
			}
		}
		if tile.Opaque || tile.Kind == "" {
			return wallHit{cell, depth, int((u - math.Floor(u)) * tileSize)}
		}
	}
	return wallHit{depth: viewFar}
}

// firstPerson paints the view from eye. With live set, the actors are left
// out of the picture, though clicking them still finds their squares: the
// board shows them as sprites instead.
func (a artwork) firstPerson(data world.WestgateScene, eye expedition.Point, facing int, overrides map[string]string, live bool) *perspective {
	view := &perspective{RGBA: image.NewRGBA(image.Rect(0, 0, viewWidth, viewHeight))}
	outdoors := data.Outdoors || outdoorSite(data.Site)
	palette := scenePalette(data)
	if outdoors {
		paintOutdoorHorizon(view.RGBA, facing)
	} else {
		ambient := color.RGBA{R: 24, G: 29, B: 34, A: 255}
		draw.Draw(view.RGBA, view.Bounds(), image.NewUniform(ambient), image.Point{}, draw.Src)
	}
	origin := direction{float64(eye.X) + .5, float64(eye.Y) + .5}
	forward := headings[facing]
	right := forward.right()
	var walls [viewWidth]wallHit
	for x := range viewWidth {
		xOnPlane := (float64(x) + .5 - viewCenter) / viewFocal
		ray := direction{forward.x + right.x*xOnPlane, forward.y + right.y*xOnPlane}
		wall := trace(data, origin, ray, outdoors)
		walls[x] = wall
		for y := range viewHeight {
			up := (viewHorizon - float64(y) - .5) / viewFocal
			height := eyeHeight + wall.depth*up
			if data.Site == expedition.AmbushSite {
				a.paintAmbushRay(view, data, origin, ray, wall, x, y, up, height)
				continue
			}
			if wall.depth < viewFar && height >= 0 && height <= wallHeight {
				if sceneTile(data, wall.point).Kind != "" {
					ty := min(tileSize-1, int((1-height/wallHeight)*tileSize))
					surface := a.room.sample("wall", wall.texX, ty)
					if palette != "" {
						surface = a.signature.sample(palette+"-wall", wall.texX, ty)
					}
					if sceneTile(data, wall.point).Kind == expedition.Door {
						if door := a.room.sample("door-closed", wall.texX, ty); door.A > 0 {
							surface = door
						}
					}
					view.set(x, y, shade(surface, wall.depth), wall.point)
				}
				continue
			}
			if up == 0 {
				continue
			}
			depth := -eyeHeight / up
			ceiling := up > 0
			if ceiling {
				if outdoors {
					continue
				}
				depth = (wallHeight - eyeHeight) / up
			}
			if depth > wall.depth {
				continue
			}
			u, v := origin.x+depth*ray.x, origin.y+depth*ray.y
			p := expedition.Point{X: int(u), Y: int(v)}
			tile := sceneTile(data, p)
			if tile.Kind == "" || tile.Opaque {
				continue
			}
			floor, _ := terrain(tile, p, data)
			tx, ty := int((u-float64(p.X))*tileSize), int((v-float64(p.Y))*tileSize)
			if ceiling {
				boards := shade(a.room.sample("wet-boards", tx, ty), depth+7)
				view.set(x, y, boards, expedition.Point{})
				continue
			}
			surface := a.room.sample(floor, tx, ty)
			if palette != "" {
				surface = a.signature.sample(palette+"-floor", tx, ty)
			}
			if outdoors && tile.Remembered {
				surface = mixAmbushColor(surface, view.RGBAAt(x, y), 128)
			}
			view.set(x, y, shade(surface, depth), p)
		}
	}
	view.eye, view.forward, view.walls = origin, forward, walls
	a.perspectiveFigures(view, data, eye, forward, walls, overrides, live)
	return view
}

type billboard struct {
	at       expedition.Point
	actor    bool
	distance float64
	center   int
	image    *image.RGBA
	bottom   int
}

func (a artwork) perspectiveFigures(view *perspective, data world.WestgateScene, eye expedition.Point, forward direction, walls [viewWidth]wallHit, overrides map[string]string, live bool) {
	var figures []billboard
	add := func(p expedition.Point, actor bool, paint func() *image.RGBA) {
		offset := direction{float64(p.X - eye.X), float64(p.Y - eye.Y)}
		depth := offset.dot(forward)
		if depth <= 0 || depth >= viewFar {
			return
		}
		center := int(viewCenter + offset.dot(forward.right())*viewFocal/depth)
		if center < -viewWidth/2 || center >= 3*viewWidth/2 {
			return
		}
		picture := paint()
		bottom := 0
		for y := range picture.Bounds().Dy() {
			for x := range picture.Bounds().Dx() {
				if picture.RGBAAt(x, y).A >= 128 {
					bottom = y + 1
					break
				}
			}
		}
		figures = append(figures, billboard{p, actor, depth, center, picture, bottom})
	}
	for y, row := range data.Tiles {
		for x, tile := range row {
			p := expedition.Point{X: x + 1, Y: y + 1}
			if data.Site == expedition.AmbushSite || tile.Kind == expedition.Door || tile.Kind == expedition.Rail {
				continue
			}
			if _, feature := terrain(tile, p, data); feature != "" {
				add(p, false, func() *image.RGBA {
					img := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
					a.room.draw(img, feature, image.Point{})
					return img
				})
			}
		}
	}
	for _, actor := range data.Actors {
		if actor.Escaped || actor.Destroyed || actor.Crew == expedition.Safe {
			continue
		}
		add(actor.At, true, func() *image.RGBA { return a.billboardArt(data, actor, overrides[actor.ID]) })
	}
	slices.SortStableFunc(figures, func(a, b billboard) int { return cmp.Compare(b.distance, a.distance) })
	for _, figure := range figures {
		side := max(1, int(viewFocal*.91/figure.distance))
		left, floor := figure.center-side/2, int(viewHorizon+eyeHeight*viewFocal/figure.distance)
		pixels := figure.image.Bounds().Dx()
		top := floor - figure.bottom*side/pixels
		for x := max(0, left); x < min(viewWidth, left+side); x++ {
			if figure.distance >= walls[x].depth {
				continue
			}
			for y := max(0, top); y < min(viewHeight, floor); y++ {
				c := figure.image.RGBAAt((x-left)*pixels/side, (y-top)*pixels/side)
				if c.A < 128 {
					continue
				}
				if live && figure.actor {
					view.hits[y*viewWidth+x] = figure.at
				} else {
					view.set(x, y, shade(c, figure.distance), figure.at)
				}
			}
		}
	}
}

func (p *perspective) mark(dst *image.RGBA, focus expedition.Point, path, area []expedition.Point, threat *expedition.Threat) {
	selected := color.RGBA{R: 255, G: 223, B: 140, A: 255}
	warning := color.RGBA{R: 255, G: 163, B: 99, A: 255}
	for y := 1; y < viewHeight-1; y++ {
		for x := 1; x < viewWidth-1; x++ {
			i := y*viewWidth + x
			point := p.hits[i]
			edge := p.hits[i-1] != point || p.hits[i+1] != point || p.hits[i-viewWidth] != point || p.hits[i+viewWidth] != point
			if edge && point == focus {
				dst.SetRGBA(x, y, selected)
			} else if edge && (slices.Contains(area, point) || threat != nil && (slices.Contains(threat.Cells, point) || len(threat.Cells) == 0 && threat.At == point)) {
				dst.SetRGBA(x, y, warning)
			} else if point != focus && x%5 == 0 && y%5 == 0 && slices.Contains(path, point) {
				dst.SetRGBA(x, y, selected)
			}
		}
	}
}

// billboardArt is the picture a figure shows in first person.
func (a artwork) billboardArt(data world.WestgateScene, actor expedition.Actor, frame string) *image.RGBA {
	if painted := paintedCreature(actor, creaturePose(actor, data.Threat, frame)); painted != nil {
		return painted
	}
	if look, ok := battleIdentity(actor); ok && (actor.Figure != nil || !hasPinnedFounderArt(a.pieces, a.actorSpecs, look)) {
		if a.showsFallen(actor, data.Threat, frame) {
			return fallen(composedIcon(actor, look), true)
		}
		return composedIcon(actor, look)
	}
	img := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	a.drawActor(img, image.Point{}, actor, data.Threat, frame)
	return img
}
