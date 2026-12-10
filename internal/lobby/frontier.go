package lobby

import (
	"bytes"
	"errors"
	"image"
	"image/png"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func showSurvey(terminal *door.Session, tiles []frontier.Tile, center travel.Hex, caption string) error {
	bitmap, err := paintSurvey(tiles, center)
	if err != nil {
		return err
	}
	panel := screen.Splash{PNG: bitmap, Caption: caption, Theme: screen.Amber}
	if err := panel.Show(menuPort{terminal}, terminal.GetKey); !errors.Is(err, screen.ErrUnavailable) {
		return err
	}
	var visible []string
	for _, tile := range tiles {
		if tile.Landmark != "" {
			visible = append(visible, tile.Landmark)
		}
		for _, site := range overlandSites(tile.At) {
			if site.Name != tile.Landmark {
				visible = append(visible, site.Name)
			}
		}
	}
	_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Surveyed landmarks", Info: visible, Theme: screen.Amber,
		Items: []screen.Item{{Key: 'B', Label: "Back"}},
	})
	return err
}

func paintSurvey(tiles []frontier.Tile, center travel.Hex) ([]byte, error) {
	atlas, err := loadRegionalAtlas()
	if err != nil {
		return nil, err
	}
	view := world.TravelView{Location: world.Location{Hex: travel.Landmark{At: center}}}
	chart := newOverlandMap(view, screen.Menu{}, tiles, "")
	p := newFounderPainter(image.Pt(640, 440))
	defer p.close()
	frame := overlandFrame{chart: p.NRGBA.Bounds()}
	chart.paintTerrain(p, atlas, &frame, overlandCursor{hex: center, scale: overlandSurveyed}, nil)
	var result bytes.Buffer
	if err := png.Encode(&result, p.NRGBA); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}

func absHex(n int) int {
	return max(n, -n)
}
