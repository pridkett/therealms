package westgateui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"strings"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/world"
)

func loadSceneArt(ctx context.Context, client *world.Client, worldID, revision string) (artwork, error) {
	assets, err := loadArt()
	if err != nil || revision == "" || revision == world.BuiltinArtRevision {
		return assets, err
	}
	skin, err := client.ArtSkin(ctx, worldID, revision)
	if err != nil {
		return artwork{}, fmt.Errorf("load pinned art %s: %w", revision, err)
	}
	return applySkin(assets, revision, skin)
}

func applySkin(assets artwork, revision string, snapshot world.ArtSkinSnapshot) (artwork, error) {
	skin, checked, err := artpack.Validate(world.ArtSkin{
		Format: artpack.Format, Namespace: snapshot.Namespace, Version: snapshot.Version, Assets: snapshot.Assets,
	})
	if err != nil {
		return artwork{}, err
	}
	if checked != revision || snapshot.Revision != revision {
		return artwork{}, fmt.Errorf("artwork content does not match pinned revision %s", revision)
	}
	assets.room.overrides = make(map[string]image.Image)
	assets.pieces.overrides = make(map[string]image.Image)
	assets.pieces.dyes = make(map[string]map[uint32]bool)
	assets.portraits = make(map[string][]byte)
	for _, asset := range skin.Assets {
		kind, key, _ := strings.Cut(asset.ID, ".")
		if kind == "portrait" {
			assets.portraits[key] = asset.PNG
			continue
		}
		bitmap, err := png.Decode(bytes.NewReader(asset.PNG))
		if err != nil {
			return artwork{}, fmt.Errorf("decode %s: %w", asset.ID, err)
		}
		if kind == "room" {
			assets.room.overrides[key] = bitmap
			continue
		}
		assets.pieces.overrides[key] = bitmap
		if len(asset.DyeColors) > 0 {
			dyes := make(map[uint32]bool, len(asset.DyeColors))
			for _, value := range asset.DyeColors {
				code, _ := artpack.RGB(value)
				dyes[code] = true
			}
			assets.pieces.dyes[key] = dyes
		}
	}
	return assets, nil
}

func (a artwork) portrait(kind string) ([]byte, error) {
	switch kind {
	case "drake":
		kind = "mooring-drake"
	case "slinger":
		kind = "reed-slinger"
	case "runner":
		kind = "silt-runner"
	}
	if replacement := a.portraits[kind]; replacement != nil {
		return replacement, nil
	}
	if path := a.actorSpecs.Portraits[kind]; path != "" {
		return art.WestgateAssets.ReadFile("tiles/westgate-actors/" + path)
	}
	return nil, nil
}
