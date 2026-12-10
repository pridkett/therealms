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
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
	imagescale "golang.org/x/image/draw"
)

const (
	overlandTileScale = 2
	overlandStrideX   = 36 * overlandTileScale
	overlandStrideY   = 42 * overlandTileScale
	overlandFogSwatch = 12
)

type regionalAtlas struct {
	size, anchor image.Point
	polygon      []image.Point
	mask         *image.Alpha
	terrain      [20]*image.NRGBA
	materials    [3]image.Image
	overlays     sync.Map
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
	terrain, err := readOverlandArt(dir+"painted-terrain.png", image.Pt(512, 560))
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
	materials, err := readOverlandArt(dir+"painted-materials.png", image.Pt(288, 96))
	if err != nil {
		return nil, err
	}
	for i := range atlas.materials {
		tile := image.NewNRGBA(image.Rect(0, 0, 96, 96))
		draw.Draw(tile, tile.Bounds(), materials, image.Pt(i*96, 0), draw.Src)
		atlas.materials[i] = tile
	}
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
	variant := int(overlandVariation(tile.At) % 3)
	switch {
	case tile.Service == "temple":
		return 14
	case tile.At == travel.PumpHouse:
		return 18
	case tile.Service == "market":
		return 17
	case site.Kind == world.SettlementTown:
		return 13
	case site.Kind == world.SettlementOutpost:
		return 16
	case site.Kind == world.SettlementRuins:
		if variant == 0 {
			return 15
		}
		return 19
	case tile.At == expedition.OrchardGrounds:
		return 10
	case tile.Terrain == "woods":
		return 1 + variant
	case tile.Terrain == "mountain":
		return 4 + variant
	case tile.Terrain == "hills":
		return 7
	case tile.Terrain == "farmland":
		return 8
	case tile.Terrain == "water" || tile.Terrain == "ocean" || tile.Terrain == "river":
		return 9
	case tile.Terrain == "wetland":
		return 10
	case variant == 1:
		return 11
	default:
		return 0
	}
}

func (m overlandMap) paintTerrain(p *founderPainter, atlas *regionalAtlas, frame *overlandFrame, cursor overlandCursor, route []travel.Hex) {
	center := cursor.chartCenter(m.view.Location.Hex.At)
	radius := cursor.radius()
	panel := frame.chart
	p.fill(panel, founderInk)
	if panel.Empty() {
		return
	}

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
			artwork := atlas.terrain[overlandArtwork(tile, m.sites[at])]
			draw.DrawMask(native, box, artwork, image.Point{}, atlas.mask, image.Point{}, draw.Over)
		}
	}
	for i, cell := range frame.cells {
		tile, known := m.terrain[cell.at]
		if !known {
			continue
		}
		road, river := m.overlandEdges(atlas, tile)
		box := image.Rectangle{Min: origins[i], Max: origins[i].Add(atlas.size)}
		variant := int(overlandVariation(cell.at) % 3)
		if river != 0 {
			draw.Draw(native, box, atlas.overlay(routeArt{edges: river, material: 2, bend: variant}), image.Point{}, draw.Over)
		}
		if road != 0 {
			material := variant % 2
			if m.sites[cell.at].Kind == world.SettlementTown || tile.Service != "" {
				material = 1
			}
			key := routeArt{edges: road, material: material, bend: variant,
				building: overlandArtwork(tile, m.sites[cell.at]) >= 13}
			draw.Draw(native, box, atlas.overlay(key), image.Point{}, draw.Over)
		}
	}
	imagescale.CatmullRom.Scale(p.NRGBA, panel, native, native.Bounds(), draw.Over, nil)
	clipped := *p
	clipped.NRGBA = p.NRGBA.SubImage(panel).(*image.NRGBA)
	m.paintOverlandRoutes(&clipped, frame.cells, cursor, route)
}

func (a *regionalAtlas) paintFog(dst *image.NRGBA, box image.Rectangle, at travel.Hex) {
	fog := a.terrain[overlandFogSwatch]
	// Reflect the cloud texture across a larger world-space grid, so drifting
	// fog reads as a continuous bank while the map pans.
	mirror := func(value, period int) int {
		value = ((value % (period * 2)) + period*2) % (period * 2)
		return min(value, period*2-1-value)
	}
	x0, y0 := at.Q*overlandStrideX, (at.Q+at.R*2)*overlandStrideY/2
	visible := box.Intersect(dst.Bounds()).Sub(box.Min)
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		fy := mirror((y0+y)>>1, a.size.Y)
		for x := visible.Min.X; x < visible.Max.X; x++ {
			if a.mask.AlphaAt(x, y).A == 0 {
				continue
			}
			fx := mirror((x0+x)>>1, a.size.X)
			dst.SetNRGBA(box.Min.X+x, box.Min.Y+y, fog.NRGBAAt(fx, fy))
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
	if key.material == 2 {
		bankWidth, laneWidth = 21, 15
		bank = color.NRGBA{R: 24, G: 54, B: 45, A: 220}
	}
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
