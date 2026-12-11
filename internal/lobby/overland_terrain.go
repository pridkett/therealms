package lobby

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
	imagescale "golang.org/x/image/draw"
)

const (
	overlandTileScale = 2
	overlandStrideX   = 36 * overlandTileScale
	overlandStrideY   = 42 * overlandTileScale
	overlandVariants  = 4

	overlandCanopySwatch  = 28
	overlandRockSwatch    = 29
	overlandTurfSwatch    = 30
	overlandCropsSwatch   = 31
	overlandFogSwatch     = 32
	overlandTownSwatch    = 33
	overlandAbbeySwatch   = 34
	overlandArchSwatch    = 35
	overlandOutpostSwatch = 36
	overlandMarketSwatch  = 37
	overlandMillSwatch    = 38
	overlandRuinsSwatch   = 39
)

type regionalAtlas struct {
	size, anchor image.Point
	polygon      []image.Point
	mask         *image.Alpha
	terrain      [40]*image.NRGBA
	materials    [2]image.Image
	overlays     sync.Map
	connections  terrainConnections
	Edges        []regionalEdge
}

type regionalEdge struct {
	Index    int    `json:"index"`
	Neighbor [2]int `json:"neighbor_delta"`
	Delta    [2]int `json:"pixel_delta"`
}

var loadRegionalAtlas = sync.OnceValues(func() (*regionalAtlas, error) {
	const dir = "tiles/regional-terrain/"
	var spec struct {
		Size    [2]int         `json:"tile_pixels"`
		Anchor  [2]int         `json:"anchor"`
		Polygon [][2]int       `json:"polygon"`
		Edges   []regionalEdge `json:"edges"`
	}
	raw, err := art.RegionalAssets.ReadFile(dir + "manifest.json")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, err
	}
	atlas := &regionalAtlas{
		size:   image.Pt((spec.Size[0]-1)*overlandTileScale+1, (spec.Size[1]-1)*overlandTileScale+1),
		anchor: image.Pt(spec.Anchor[0], spec.Anchor[1]).Mul(overlandTileScale),
		Edges:  spec.Edges,
	}
	for _, vertex := range spec.Polygon {
		atlas.polygon = append(atlas.polygon, image.Pt(vertex[0], vertex[1]).Mul(overlandTileScale))
	}
	rect := image.Rectangle{Max: atlas.size}
	atlas.mask = image.NewAlpha(rect)
	for y := 0; y < atlas.size.Y; y++ {
		for x := 0; x < atlas.size.X; x++ {
			if overlandContains(atlas.polygon, image.Pt(x, y)) {
				atlas.mask.SetAlpha(x, y, color.Alpha{A: 255})
			}
		}
	}
	terrain, err := readOverlandArt(dir+"painted-terrain.png", image.Pt(512, 1120))
	if err != nil {
		return nil, err
	}
	for i := range atlas.terrain {
		origin := image.Pt(i%4*128, i/4*112)
		tile := image.NewNRGBA(rect)
		imagescale.CatmullRom.Scale(tile, rect, terrain, image.Rectangle{Min: origin, Max: origin.Add(image.Pt(128, 112))}, draw.Src, nil)
		if i == overlandFogSwatch {
			for y := 0; y < atlas.size.Y; y++ {
				for x := 0; x < atlas.size.X; x++ {
					gray := color.GrayModel.Convert(tile.NRGBAAt(x, y)).(color.Gray)
					shade := uint8(25 + int(gray.Y)*5/12)
					tile.SetNRGBA(x, y, color.NRGBA{R: shade, G: shade, B: shade, A: 255})
				}
			}
		}
		atlas.terrain[i] = tile
	}
	materials, err := readOverlandArt(dir+"painted-materials.png", image.Pt(192, 96))
	if err != nil {
		return nil, err
	}
	for i := range atlas.materials {
		tile := image.NewNRGBA(image.Rect(0, 0, 96, 96))
		draw.Draw(tile, tile.Bounds(), materials, image.Pt(i*96, 0), draw.Src)
		atlas.materials[i] = tile
	}
	atlas.connections.init(atlas)
	return atlas, nil
})

func readOverlandArt(path string, size image.Point) (image.Image, error) {
	raw, err := art.RegionalAssets.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bitmap, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if bitmap.Bounds().Size() != size {
		return nil, fmt.Errorf("%s: got dimensions %v, want %v", path, bitmap.Bounds().Size(), size)
	}
	return bitmap, nil
}

func overlandVariation(at travel.Hex) uint64 {
	hash := uint64(at.Q)*0x9e3779b97f4a7c15 ^ uint64(at.R)*0xd1b54a32d192ed03
	return hash ^ (hash >> 31)
}

func overlandArtwork(tile frontier.Tile, site world.Settlement) int {
	variant := int(overlandVariation(tile.At) % overlandVariants)
	switch {
	case tile.Service == "temple":
		return overlandAbbeySwatch
	case tile.At == travel.PumpHouse:
		return overlandMillSwatch
	case tile.Service == "market":
		return overlandMarketSwatch
	case site.Kind == world.SettlementTown:
		return overlandTownSwatch
	case site.Kind == world.SettlementOutpost:
		return overlandOutpostSwatch
	case site.Kind == world.SettlementRuins:
		if variant == 0 {
			return overlandArchSwatch
		}
		return overlandRuinsSwatch
	default:
		return int(tile.Ground())*overlandVariants + variant
	}
}

func (m overlandMap) landscapeFor(atlas *regionalAtlas, tile frontier.Tile) frontier.Landscape {
	if tile.Landscape != nil {
		return *tile.Landscape
	}
	// Older workers and local chart projections can still join surveyed terrain.
	var result frontier.Landscape
	for _, edge := range atlas.Edges {
		at := travel.Hex{Q: tile.At.Q + edge.Neighbor[0], R: tile.At.R + edge.Neighbor[1]}
		if near, known := m.terrain[at]; known && near.Ground() == tile.Ground() {
			result.Join |= 1 << edge.Index
		}
	}
	return result
}

func (m overlandMap) paintTerrain(p *founderPainter, atlas *regionalAtlas, frame *overlandFrame, cursor overlandCursor, route []travel.Hex) {
	center := cursor.chartCenter(m.view.Location.Hex.At)
	radius := cursor.radius()
	panel := frame.chart
	p.fill(panel, founderInk)
	if panel.Empty() {
		return
	}
	// The painted ground depends only on the chart's view, not on what the
	// pointer highlights, so hover repaints reuse it.
	key := overlandGroundKey{atlas: atlas, center: center, radius: radius, panel: panel, size: p.Bounds().Size()}
	if !m.ground.restore(key, p.NRGBA, frame) {
		m.paintGround(p, atlas, frame, center, radius)
		m.ground.save(key, p.NRGBA, frame)
	}
	clipped := *p
	clipped.NRGBA = p.NRGBA.SubImage(panel).(*image.NRGBA)
	frame.trail = marchRoute{points: m.paintOverlandRoutes(&clipped, atlas, frame.projection, frame.cells, cursor, route),
		spacing: p.u(22), radius: p.u(3), clip: panel}
	m.paintOverlandPlaceLabels(&clipped, frame)
}

func (m overlandMap) paintGround(p *founderPainter, atlas *regionalAtlas, frame *overlandFrame, center travel.Hex, radius int) {
	panel := frame.chart

	// Choose a hex scale by height and fill additional columns on wider terminals.
	nativeSize := atlas.size.Add(image.Pt(radius*2*overlandStrideX, radius*2*overlandStrideY))
	ratio := min(float64(panel.Dx())/float64(nativeSize.X), float64(panel.Dy())/float64(nativeSize.Y))
	nativeSize = image.Pt(int(float64(panel.Dx())/ratio), int(float64(panel.Dy())/ratio))
	native := image.NewNRGBA(image.Rectangle{Max: nativeSize})
	project := func(pt image.Point) image.Point {
		x := math.Floor(float64(pt.X*panel.Dx()) / float64(nativeSize.X))
		y := math.Floor(float64(pt.Y*panel.Dy()) / float64(nativeSize.Y))
		return panel.Min.Add(image.Pt(int(x), int(y)))
	}
	frame.projection = overlandProjection{
		stepX: float64(overlandStrideX*panel.Dx()) / float64(nativeSize.X),
		stepY: float64(overlandStrideY*panel.Dy()) / float64(nativeSize.Y),
	}
	start := nativeSize.Sub(atlas.size).Div(2)
	// Include intersecting hexes outside the first and last full rows and columns.
	qLimit := (nativeSize.X + atlas.size.X) / (2 * overlandStrideX)
	rLimit := (nativeSize.Y + atlas.size.Y + qLimit*overlandStrideY) / (2 * overlandStrideY)
	origins := make([]image.Point, 0, (qLimit*2+1)*(rLimit*2+1))
	for q := -qLimit; q <= qLimit; q++ {
		for r := -rLimit; r <= rLimit; r++ {
			origin := start.Add(image.Pt(q*overlandStrideX, q*overlandStrideY/2+r*overlandStrideY))
			box := image.Rectangle{Min: origin, Max: origin.Add(atlas.size)}
			visible := box.Intersect(native.Bounds())
			if visible.Empty() {
				continue
			}
			// At a clipped corner the bounding box can intersect without any
			// terrain in view. The hex is widest on its horizontal centerline.
			closest := origin.Add(atlas.anchor)
			closest.X = min(max(closest.X, visible.Min.X), visible.Max.X-1)
			closest.Y = min(max(closest.Y, visible.Min.Y), visible.Max.Y-1)
			sample := closest.Sub(origin)
			if atlas.mask.AlphaAt(sample.X, sample.Y).A == 0 {
				continue
			}
			at := travel.Hex{Q: center.Q + q, R: center.R + r}
			tile, known := m.terrain[at]
			shape := make([]image.Point, len(atlas.polygon))
			for i, vertex := range atlas.polygon {
				shape[i] = project(origin.Add(vertex))
			}
			frame.cells = append(frame.cells, overlandCell{at: at, center: project(origin.Add(atlas.anchor)), outline: shape})
			origins = append(origins, origin)
			if !known {
				atlas.paintFog(native, box, at)
				continue
			}
			artwork := overlandArtwork(tile, m.sites[at])
			atlas.paintGround(native, box, tile, artwork, m.landscapeFor(atlas, tile).Join)
		}
	}
	for i, cell := range frame.cells {
		tile, known := m.terrain[cell.at]
		if !known {
			continue
		}
		road := m.overlandRoadEdges(atlas, tile)
		box := image.Rectangle{Min: origins[i], Max: origins[i].Add(atlas.size)}
		variant := int(overlandVariation(cell.at) % 3)
		if tile.Landscape != nil && tile.Landscape.River != 0 && tile.Ground() != frontier.OpenWater {
			atlas.paintChannel(native, box, tile.At, tile.Landscape.River, variant)
		}
		if road != 0 {
			material := variant % 2
			if m.sites[cell.at].Kind == world.SettlementTown || tile.Service != "" {
				material = 1
			}
			key := routeArt{edges: road, material: material, bend: variant,
				building: overlandArtwork(tile, m.sites[cell.at]) >= overlandTownSwatch}
			draw.Draw(native, box, atlas.overlay(key), image.Point{}, draw.Over)
		}
	}
	imagescale.CatmullRom.Scale(p.NRGBA, panel, native, native.Bounds(), draw.Over, nil)
}

func (a *regionalAtlas) paintFog(dst *image.NRGBA, box image.Rectangle, at travel.Hex) {
	fog := a.terrain[overlandFogSwatch]
	// Sample the same cloud wherever this coordinate falls in the viewport.
	world := overlandTileOffset(at)
	visible := box.Intersect(dst.Bounds()).Sub(box.Min)
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		for x := visible.Min.X; x < visible.Max.X; x++ {
			if a.mask.AlphaAt(x, y).A == 0 {
				continue
			}
			c := landscapeSample(fog, world.Add(image.Pt(x, y)).Div(2))
			dst.SetNRGBA(box.Min.X+x, box.Min.Y+y, c)
		}
	}
}

type routeArt struct {
	edges, material, bend int
	building              bool
}

func (a *regionalAtlas) overlay(key routeArt) image.Image {
	if cached, ok := a.overlays.Load(key); ok {
		return cached.(image.Image)
	}
	rect := image.Rectangle{Max: a.size}
	overlay := image.NewNRGBA(rect)
	fill := image.NewNRGBA(rect)
	bankWidth, laneWidth := 11, 7
	bank := color.NRGBA{R: 65, G: 52, B: 31, A: 180}
	junction := a.anchor.Add(image.Pt((key.bend-1)*5, (1-key.bend)*3))
	for _, edge := range a.Edges {
		if key.edges&(1<<edge.Index) == 0 {
			continue
		}
		direction := image.Pt(edge.Delta[0], edge.Delta[1]).Mul(overlandTileScale / 2)
		edgePoint := a.anchor.Add(direction)
		shoulder := a.anchor.Add(direction.Mul(3).Div(4))
		inner := junction
		if key.building {
			inner = a.anchor.Add(direction.Div(2))
		}
		overlandLine(overlay, inner, shoulder, bankWidth, bank)
		overlandLine(overlay, shoulder, edgePoint, bankWidth, bank)
		overlandLine(fill, inner, shoulder, laneWidth, color.White)
		overlandLine(fill, shoulder, edgePoint, laneWidth, color.White)
	}
	draw.DrawMask(overlay, rect, a.materials[key.material], image.Point{}, fill, image.Point{}, draw.Over)
	result := image.NewNRGBA(rect)
	draw.DrawMask(result, rect, overlay, image.Point{}, a.mask, image.Point{}, draw.Over)
	a.overlays.Store(key, result)
	return result
}

type townSpriteKey struct {
	artwork int
	size    image.Point
}

// townSprite is a hex's art clipped to the hex and scaled to size. Badges
// redraw on every pointer move, so each size is scaled once.
func (a *regionalAtlas) townSprite(artwork int, size image.Point) image.Image {
	key := townSpriteKey{artwork, size}
	if cached, ok := a.overlays.Load(key); ok {
		return cached.(image.Image)
	}
	clipped := image.NewNRGBA(image.Rectangle{Max: a.size})
	draw.DrawMask(clipped, clipped.Rect, a.terrain[artwork], image.Point{}, a.mask, image.Point{}, draw.Src)
	sprite := image.NewNRGBA(image.Rectangle{Max: size})
	imagescale.CatmullRom.Scale(sprite, sprite.Rect, clipped, clipped.Rect, draw.Src, nil)
	a.overlays.Store(key, sprite)
	return sprite
}
