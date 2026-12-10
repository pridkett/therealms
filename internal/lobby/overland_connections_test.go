package lobby

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestOverlandTerrainVariantsAndSharedSeams(t *testing.T) {
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	for _, terrain := range []string{"plains", "farmland", "hills", "wetland", "woods", "mountain", "water"} {
		t.Run(terrain, func(t *testing.T) {
			variants := map[int]bool{}
			for q := -16; q <= -8; q++ {
				for r := -4; r <= 4; r++ {
					tile := frontier.Tile{At: travel.Hex{Q: q, R: r}, Terrain: terrain}
					variants[overlandArtwork(tile, world.Settlement{})] = true
				}
			}
			if len(variants) != 4 {
				t.Fatalf("got %d swatches, want four", len(variants))
			}
			for _, edge := range atlas.Edges {
				a := frontier.Tile{At: travel.Hex{Q: -2, R: 3}, Terrain: terrain}
				b := frontier.Tile{At: travel.Hex{Q: a.At.Q + edge.Neighbor[0], R: a.At.R + edge.Neighbor[1]}, Terrain: terrain}
				bounds := image.Rectangle{Max: atlas.size}
				left, right := image.NewNRGBA(bounds), image.NewNRGBA(bounds)
				swatch := int(a.Ground()) * overlandVariants
				atlas.paintGround(left, bounds, a, swatch, 1<<edge.Index)
				atlas.paintGround(right, bounds, b, swatch+1, 1<<((edge.Index+3)%6))
				delta := overlandTileOffset(b.At).Sub(overlandTileOffset(a.At))
				start, end := atlas.polygon[edge.Index], atlas.polygon[(edge.Index+1)%6]
				for part := 0; part <= 6; part++ {
					onSeam := start.Add(end.Sub(start).Mul(part).Div(6))
					// Diagonal sides use exact lattice points when the step
					// is integral in both axes.
					if end.Sub(start).X*part%6 != 0 || end.Sub(start).Y*part%6 != 0 {
						continue
					}
					other := onSeam.Sub(delta)
					first, second := left.NRGBAAt(onSeam.X, onSeam.Y), right.NRGBAAt(other.X, other.Y)
					if first.A != 255 || first != second {
						t.Fatalf("edge %d at %v: paint mismatch %v vs %v", edge.Index, onSeam, first, second)
					}
				}
			}
		})
	}
}

func TestOverlandUsesConnectionHintsWithoutRevealingFog(t *testing.T) {
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	at := travel.Hex{}
	north := travel.Hex{R: -1}
	mountain := frontier.Tile{At: at, Terrain: "mountain", Landscape: &frontier.Landscape{Join: 1}}
	m := newOverlandMap(world.TravelView{Location: world.Location{Hex: travel.Landmark{At: at}}},
		screen.Menu{}, []frontier.Tile{mountain}, "")
	if m.landscapeFor(atlas, mountain).Join != 1 {
		t.Fatal("the projected ridge stopped before the fog boundary")
	}
	if _, known := m.terrain[north]; known {
		t.Fatal("a connection hint surveyed the neighboring hex")
	}
	box := image.Rectangle{Max: atlas.size}
	unjoined, joined := image.NewNRGBA(box), image.NewNRGBA(box)
	art := overlandArtwork(mountain, world.Settlement{})
	atlas.paintGround(unjoined, box, mountain, art, 0)
	atlas.paintGround(joined, box, mountain, art, mountain.Landscape.Join)
	seam := image.Pt(atlas.anchor.X, 0)
	rock := landscapeSample(atlas.terrain[overlandRockSwatch], seam)
	if c := joined.NRGBAAt(seam.X, seam.Y); c != rock || c == unjoined.NRGBAAt(seam.X, seam.Y) {
		t.Fatalf("the ridge did not extend visually into the shared edge: %v", c)
	}
}

func TestOverlandChannelJoinsAndStaysInsideItsReach(t *testing.T) {
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	box := image.Rectangle{Max: atlas.size}
	upper, lower := image.NewNRGBA(box), image.NewNRGBA(box)
	ground := color.NRGBA{R: 84, G: 95, B: 34, A: 255}
	for y := 0; y < atlas.size.Y; y++ {
		for x := 0; x < atlas.size.X; x++ {
			upper.SetNRGBA(x, y, ground)
			lower.SetNRGBA(x, y, ground)
		}
	}
	atlas.paintChannel(upper, box, travel.Hex{}, 1<<3, 0)
	atlas.paintChannel(lower, box, travel.Hex{R: 1}, 1, 2)
	x := atlas.anchor.X
	out, in := upper.NRGBAAt(x, atlas.size.Y-1), lower.NRGBAAt(x, 0)
	if out == ground || out != in {
		t.Fatalf("river mouth does not match its next reach: %v vs %v", out, in)
	}
	if left := lower.NRGBAAt(x-17, 0); left != ground {
		t.Fatalf("river covered terrain outside its banks: %v", left)
	}
}

func TestOverlandOpenWaterHasNoSuperimposedRiverStripe(t *testing.T) {
	atlas, err := loadRegionalAtlas()
	if err != nil {
		t.Fatal(err)
	}
	origin := travel.Hex{}
	south := travel.Hex{R: 1}
	tiles := []frontier.Tile{
		{At: origin, Terrain: "water", Landscape: &frontier.Landscape{Join: 1 << 3}},
		{At: south, Terrain: "water", Landscape: &frontier.Landscape{Join: 1}},
	}
	view := world.TravelView{Location: world.Location{Hex: travel.Landmark{At: origin}}}
	chart := newOverlandMap(view, screen.Menu{}, tiles, "")
	cursor := overlandCursor{hex: origin, focused: true}
	size := image.Pt(640, 400)
	lake := paintOverland(size, atlas, chart, cursor).Image.(*image.NRGBA)
	tiles[0].Landscape.River = 1 << 3
	tiles[1].Landscape.River = 1
	withChannel := paintOverland(size, atlas, chart, cursor).Image.(*image.NRGBA)
	if !bytes.Equal(lake.Pix, withChannel.Pix) {
		t.Fatal("an open lake drew river banks over its continuous water surface")
	}
}
