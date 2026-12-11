package westgateui

import (
	"encoding/json"
	"image"
	"image/draw"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// scenePalette is the tile set a signature room is drawn with, or "" for
// any other encounter. Rooms name their own; older scenes fall back by site.
func scenePalette(data world.WestgateScene) string {
	if data.Look != "" {
		return data.Look
	}
	return signaturePalette(data.Site)
}

func signaturePalette(site string) string {
	switch site {
	case expedition.AmbushSite:
		return "ambush"
	case expedition.TannerySite:
		return "tannery"
	case expedition.LibrarySite:
		return "archive"
	case expedition.FerrySite:
		return "ferry"
	case expedition.CastleSite:
		return "castle"
	default:
		return ""
	}
}

func loadSignatureArt(assets artwork, site string) (artwork, error) {
	if site == expedition.AmbushSite {
		return loadAmbushArt(assets)
	}
	const directory = "tiles/signature-encounters/"
	raw, err := art.SignatureAssets.ReadFile(directory + "tiles.json")
	if err != nil {
		return artwork{}, err
	}
	var manifest actorArt
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return artwork{}, err
	}
	assets.signature, err = loadAtlasFrom(art.SignatureAssets, directory+"tiles.png", manifest.atlasLayout)
	assets.signature = assets.signature.withPainted("signature")
	assets.actorSpecs.Animations["troll-rise"] = manifest.Animations["troll-rise"]
	assets.decals = nil
	return assets, err
}

func (a artwork) drawSignatureTerrain(dst draw.Image, at image.Point, palette string, tile expedition.Tile, res int, p expedition.Point, face bool) {
	floor := palette + "-floor"
	if tile.Kind == expedition.Wall && tile.Object != "lowered-portcullis" {
		// The painted walls are seen from the front, so only a wall with
		// open floor below it shows its face; the rest of the mass is top.
		floor = palette + "-wall"
		if top := palette + "-wall-top"; !face && len(a.signature.painted[top]) > 0 {
			floor = top
		}
	}
	a.signature.drawAt(dst, floor, at, res, p)
	if tile.Object != "" {
		a.signature.drawAt(dst, tile.Object, at, res, p)
	} else if tile.Cover {
		a.signature.drawAt(dst, palette+"-cover", at, res, p)
	}
}

func signatureActorFrame(actor expedition.Actor, threat *expedition.Threat, frame string) string {
	switch actor.Kind {
	case "vat-troll":
		if actor.Condition() != expedition.Conscious {
			return "troll-fallen"
		}
		if frame == "troll-rising" {
			return frame
		}
		return actor.Kind
	case "apparition":
		if actor.Condition() != expedition.Conscious {
			return "apparition-fallen"
		}
		return actor.Kind
	case "bellwater-watch":
		if actor.Condition() != expedition.Conscious {
			return "watch-fallen"
		}
		return actor.Kind
	case "sunbreak-dragon":
		if threat != nil && threat.Actor == actor.ID {
			return "dragon-tell"
		}
		return actor.Kind
	}
	return ""
}
