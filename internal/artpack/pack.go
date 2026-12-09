// Package artpack validates replacements for the built-in Westgate art slots.
package artpack

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/world"
)

const (
	Format         = "realms.westgate-art.v1"
	MaxAssetBytes  = 512 << 10
	MaxPackBytes   = 4 << 20
	MaxRequestSize = 7 << 20 // JSON metadata and base64 for MaxPackBytes.
)

var (
	ErrInvalid = errors.New("invalid art pack")
	namespace  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	version    = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

type slot struct {
	size   image.Point
	dye    bool
	opaque bool
	grip   []image.Point
}

func IsDyeLayer(key string) bool {
	switch key {
	case "fighter.body", "cleric.body", "wizard.body", "thief.body.idle", "thief.body.bow":
		return true
	}
	return false
}

func registry() (map[string]slot, error) {
	var room struct {
		Tiles  []string `json:"atlas_tiles"`
		Legend map[string]struct {
			Tile string `json:"tile"`
		} `json:"legend"`
		Drained struct {
			Tile string `json:"tile"`
		} `json:"drained_ground"`
	}
	var pieces struct {
		Tiles     []string          `json:"atlas_tiles"`
		Portraits map[string]string `json:"portraits"`
		Equipment map[string]struct {
			Layer string `json:"layer"`
			Grip  [2]int `json:"grip"`
		} `json:"equipment"`
		Frames map[string]struct {
			Layers  []string `json:"layers"`
			Anchors struct {
				Main []int `json:"main_hand"`
				Off  []int `json:"off_hand"`
			} `json:"anchors"`
		} `json:"frames"`
	}
	if err := readBuiltin("tiles/westgate-pump-house/room.json", &room); err != nil {
		return nil, err
	}
	if err := readBuiltin("tiles/westgate-actors/pieces.json", &pieces); err != nil {
		return nil, err
	}
	known := make(map[string]slot, len(room.Tiles)+len(pieces.Tiles)+len(pieces.Portraits))
	for _, tile := range room.Tiles {
		known["room."+tile] = slot{size: image.Pt(32, 32)}
	}
	for _, ground := range room.Legend {
		known["room."+ground.Tile] = slot{size: image.Pt(32, 32), opaque: true}
	}
	known["room."+room.Drained.Tile] = slot{size: image.Pt(32, 32), opaque: true}
	for _, layer := range pieces.Tiles {
		known["actor."+layer] = slot{size: image.Pt(32, 32), dye: IsDyeLayer(layer)}
	}
	for creature := range pieces.Portraits {
		known["portrait."+creature] = slot{size: image.Pt(320, 200)}
	}
	for _, item := range pieces.Equipment {
		id := "actor." + item.Layer
		check := known[id]
		check.grip = append(check.grip, image.Pt(item.Grip[0], item.Grip[1]))
		known[id] = check
	}
	for _, frame := range pieces.Frames {
		for _, layer := range frame.Layers {
			if !(strings.Contains(layer, ".held-") || strings.HasSuffix(layer, ".hands")) {
				continue
			}
			id := "actor." + layer
			check := known[id]
			hands := [][]int{frame.Anchors.Main}
			if strings.Contains(layer, ".held-bow") || strings.HasSuffix(layer, ".hands") {
				hands = append(hands, frame.Anchors.Off)
			}
			for _, point := range hands {
				if len(point) == 2 {
					check.grip = append(check.grip, image.Pt(point[0], point[1]))
				}
			}
			known[id] = check
		}
	}
	return known, nil
}

func readBuiltin(name string, result any) error {
	raw, err := art.WestgateAssets.ReadFile(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, result)
}

var builtinSlots = sync.OnceValues(registry)

// Validate returns a normalized copy and an immutable content-derived revision.
func Validate(skin world.ArtSkin) (world.ArtSkin, string, error) {
	known, err := builtinSlots()
	if err != nil {
		return world.ArtSkin{}, "", err
	}
	if skin.Format != Format || !namespace.MatchString(skin.Namespace) || len(skin.Version) > 32 || !version.MatchString(skin.Version) {
		return world.ArtSkin{}, "", fmt.Errorf("%w: expected format %s, a namespace and major.minor.patch version", ErrInvalid, Format)
	}
	if len(skin.Assets) == 0 || len(skin.Assets) > len(known) {
		return world.ArtSkin{}, "", fmt.Errorf("%w: expected at least one replacement and at most %d", ErrInvalid, len(known))
	}
	seen := make(map[string]bool, len(skin.Assets))
	total := 0
	normalized := skin
	normalized.Assets = make([]world.ArtAsset, 0, len(skin.Assets))
	for _, asset := range skin.Assets {
		check, ok := known[asset.ID]
		if !ok || seen[asset.ID] {
			return world.ArtSkin{}, "", fmt.Errorf("%w: unknown or repeated artwork ID %q", ErrInvalid, asset.ID)
		}
		seen[asset.ID] = true
		total += len(asset.PNG)
		if total > MaxPackBytes {
			return world.ArtSkin{}, "", fmt.Errorf("%w: total image payload exceeds %d bytes", ErrInvalid, MaxPackBytes)
		}
		asset.Origin = strings.TrimSpace(asset.Origin)
		asset.PermittedUse = strings.TrimSpace(asset.PermittedUse)
		if asset.Origin == "" || asset.PermittedUse == "" || len(asset.Origin) > 512 || len(asset.PermittedUse) > 512 {
			return world.ArtSkin{}, "", fmt.Errorf("%w: %s needs a short origin and permitted-use record", ErrInvalid, asset.ID)
		}
		colors, err := validateImage(asset, check)
		if err != nil {
			return world.ArtSkin{}, "", fmt.Errorf("%w: %s: %v", ErrInvalid, asset.ID, err)
		}
		asset.DyeColors = colors
		normalized.Assets = append(normalized.Assets, asset)
	}
	slices.SortFunc(normalized.Assets, func(a, b world.ArtAsset) int { return strings.Compare(a.ID, b.ID) })
	canonical, err := json.Marshal(normalized)
	if err != nil {
		return world.ArtSkin{}, "", err
	}
	sum := sha256.Sum256(canonical)
	return normalized, hex.EncodeToString(sum[:]), nil
}

func validateImage(asset world.ArtAsset, check slot) ([]string, error) {
	if len(asset.PNG) == 0 || len(asset.PNG) > MaxAssetBytes {
		return nil, fmt.Errorf("PNG must contain at most %d bytes", MaxAssetBytes)
	}
	conf, err := png.DecodeConfig(bytes.NewReader(asset.PNG))
	if err != nil || (image.Point{X: conf.Width, Y: conf.Height}) != check.size {
		return nil, fmt.Errorf("expected a %d by %d PNG", check.size.X, check.size.Y)
	}
	img, err := png.Decode(bytes.NewReader(asset.PNG))
	if err != nil {
		return nil, fmt.Errorf("decode PNG: %w", err)
	}
	for _, p := range check.grip {
		if color.NRGBAModel.Convert(img.At(p.X, p.Y)).(color.NRGBA).A == 0 {
			return nil, fmt.Errorf("grip at %s must stay visible", p)
		}
	}
	if check.dye != (len(asset.DyeColors) != 0) || len(asset.DyeColors) > 16 {
		return nil, errors.New("dye colors are required for customizable hero bodies and reserved for those layers")
	}
	present := make(map[uint32]bool)
	for y := 0; y < check.size.Y; y++ {
		for x := 0; x < check.size.X; x++ {
			p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if check.opaque && p.A != 255 {
				return nil, errors.New("a terrain base must fill the entire tile")
			}
			if p.A != 0 {
				present[uint32(p.R)<<16|uint32(p.G)<<8|uint32(p.B)] = true
			}
		}
	}
	if len(present) == 0 {
		return nil, errors.New("artwork has no visible pixels")
	}
	var colors []string
	for _, value := range asset.DyeColors {
		value = strings.ToLower(value)
		key, ok := RGB(value)
		if !ok || !present[key] || slices.Contains(colors, value) {
			return nil, fmt.Errorf("dye color %q must identify a distinct visible #rrggbb swatch", value)
		}
		colors = append(colors, value)
	}
	slices.Sort(colors)
	return colors, nil
}

// RGB decodes a swatch for applying an individual adventurer's palette.
func RGB(value string) (uint32, bool) {
	if len(value) != 7 || value[0] != '#' {
		return 0, false
	}
	decoded, err := hex.DecodeString(value[1:])
	if err != nil {
		return 0, false
	}
	return uint32(decoded[0])<<16 | uint32(decoded[1])<<8 | uint32(decoded[2]), true
}
