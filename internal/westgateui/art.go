package westgateui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
	imagescale "golang.org/x/image/draw"
)

const tileSize = 32

type atlasLayout struct {
	Columns int      `json:"atlas_columns"`
	Tiles   []string `json:"atlas_tiles"`
}

type atlas struct {
	bitmap    image.Image
	cells     map[string]image.Point
	overrides map[string]image.Image
	dyes      map[string]map[uint32]bool
	// painted holds the bestiary's painted tiles, each key's variants at
	// 128 pixels; they win over the 32-pixel cells.
	painted map[string][]image.Image
	// overlays are painted effects laid over the ground: stains, puddles,
	// shadows under walls, pools of light, chosen square by square.
	overlays []overlayRule
}

type roomArt struct {
	atlasLayout
	Layers struct {
		Decals []struct {
			Tile  string   `json:"tile"`
			Cells [][2]int `json:"cells"`
		} `json:"decals"`
	} `json:"layers"`
}

type actorArt struct {
	atlasLayout
	Portraits map[string]string `json:"portraits"`
	Frames    map[string]struct {
		Layers []string `json:"layers"`
	} `json:"frames"`
	Animations map[string]struct {
		Frames []struct {
			ID      string `json:"id"`
			DelayMS int    `json:"duration_ms"`
		} `json:"frames"`
		Still string `json:"still"`
	} `json:"animations"`
}

type artwork struct {
	room         atlas
	signature    atlas
	pieces       atlas
	runners      [4]image.Image
	ambushGround map[string]*image.RGBA
	fog          *image.Gray
	decals       map[expedition.Point][]string
	actorSpecs   actorArt
	portraits    map[string][]byte
}

func loadArt() (artwork, error) {
	var assets artwork
	var room roomArt
	if err := readManifest("tiles/westgate-pump-house/room.json", &room); err != nil {
		return assets, err
	}
	if err := readManifest("tiles/westgate-actors/pieces.json", &assets.actorSpecs); err != nil {
		return assets, err
	}
	var err error
	if assets.fog, err = loadBattleFog(); err != nil {
		return assets, err
	}
	if assets.room, err = loadAtlas("tiles/westgate-pump-house/tiles.png", room.atlasLayout); err != nil {
		return assets, err
	}
	assets.room = assets.room.withPainted("pump-house")
	if assets.pieces, err = loadAtlas("tiles/westgate-actors/pieces.png", assets.actorSpecs.atlasLayout); err != nil {
		return assets, err
	}
	assets.decals = make(map[expedition.Point][]string)
	for _, decal := range room.Layers.Decals {
		for _, cell := range decal.Cells {
			point := expedition.Point{X: cell[0], Y: cell[1]}
			assets.decals[point] = append(assets.decals[point], decal.Tile)
		}
	}
	return assets, nil
}

func readManifest(name string, dst any) error {
	data, err := art.WestgateAssets.ReadFile(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func loadAtlas(name string, layout atlasLayout) (atlas, error) {
	return loadAtlasFrom(art.WestgateAssets, name, layout)
}

func loadAtlasFrom(source fs.ReadFileFS, name string, layout atlasLayout) (atlas, error) {
	data, err := source.ReadFile(name)
	if err != nil {
		return atlas{}, err
	}
	bitmap, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return atlas{}, err
	}
	if layout.Columns < 1 || len(layout.Tiles) == 0 {
		return atlas{}, fmt.Errorf("empty tile layout in %s", name)
	}
	cells := make(map[string]image.Point, len(layout.Tiles))
	for i, tile := range layout.Tiles {
		origin := image.Pt(i%layout.Columns*tileSize, i/layout.Columns*tileSize)
		if !image.Rect(0, 0, tileSize, tileSize).Add(origin).In(bitmap.Bounds()) {
			return atlas{}, fmt.Errorf("tile %s exceeds %s", tile, name)
		}
		cells[tile] = origin
	}
	return atlas{bitmap: bitmap, cells: cells}, nil
}

func (a atlas) draw(dst draw.Image, key string, at image.Point) {
	rect := image.Rect(0, 0, tileSize, tileSize).Add(at)
	if replacement := a.overrides[key]; replacement != nil {
		draw.Draw(dst, rect, replacement, replacement.Bounds().Min, draw.Over)
		return
	}
	if variants := a.painted[key]; len(variants) > 0 {
		src := variants[0]
		imagescale.ApproxBiLinear.Scale(dst, rect, src, src.Bounds(), draw.Over, nil)
		return
	}
	if src, ok := a.cells[key]; ok {
		draw.Draw(dst, rect, a.bitmap, src, draw.Over)
	} else if key == "bridge-south" {
		// The 32-pixel kit has one bridge for both halves of the channel.
		a.draw(dst, "bridge", at)
	}
}

func terrain(t expedition.Tile, p expedition.Point, view world.WestgateScene) (floor, fixture string) {
	if view.Site == world.OrchardSite {
		switch t.Object {
		case expedition.OrchardShelter:
			return "stone", "shelter"
		case expedition.OrchardStair:
			return "stair", "stair-rubble"
		case expedition.OrchardBridge:
			return "bridge", "gate-closed"
		case expedition.OrchardSpillway:
			if view.CrossingOpen {
				return "stone", "spillway-open"
			}
			return "stone", "spillway-set"
		case expedition.OrchardSalvage:
			if view.LockerOpened {
				return "stone", ""
			}
			return "stone", "salvage"
		}
	}
	if t.Trap == expedition.TrapArmed {
		return "stone", "pin-set"
	}
	switch t.Kind {
	case "":
		return "", ""
	case expedition.Wall:
		return "wall", ""
	case expedition.Water:
		if p.Y == 6 {
			return "water-south", ""
		}
		return "water-north", ""
	case expedition.Bridge:
		if p.Y == 6 {
			return "bridge-south", ""
		}
		return "bridge", ""
	case expedition.Crossing:
		return "drained-stone", ""
	case expedition.Stair:
		return "stair", ""
	case expedition.Door:
		if !t.Passable {
			return "stone", "door-closed"
		}
		return "stone", "door-open"
	case expedition.Rail:
		return "wet-boards", "rail"
	case expedition.Bollard:
		return "stone", "bollard"
	case expedition.Bin:
		return "stone", "bin"
	case expedition.Boards:
		return "wet-boards", ""
	case expedition.Fixture:
		switch t.Object {
		case expedition.PinID:
			if view.PinFreed {
				return "wet-boards", "pin-free"
			}
			return "wet-boards", "pin-set"
		case expedition.WinchID:
			if view.CrossingOpen {
				return "wet-boards", "winch-turned"
			}
			return "wet-boards", "winch-rest"
		case expedition.LockerID:
			return "stone", "locker"
		}
	}
	return "stone", ""
}

func (a actorArt) frameFor(actor expedition.Actor, threat *expedition.Threat) string {
	switch actor.Kind {
	case "fighter":
		return "fighter-sword"
	case "cleric":
		return "cleric-mace"
	case "wizard":
		return "wizard-staff"
	case "thief":
		return "thief-dagger"
	case "engineer", "worker":
		return "worker"
	case "drake", "mooring-drake":
		if threat != nil && threat.Actor == actor.ID {
			return a.Animations["mooring-drake-shove"].Still
		}
		return "mooring-drake-idle"
	case "collector":
		return "reed-slinger-1"
	case "slinger", "reed-slinger":
		return "reed-slinger-" + strconv.Itoa(actor.Appearance&1)
	default:
		return "silt-runner-idle"
	}
}

func battleIdentity(actor expedition.Actor) (founder.VisualIdentity, bool) {
	if actor.Figure != nil {
		look, err := expedition.FigureLook(*actor.Figure)
		return look, err == nil
	}
	class := founder.Class(actor.Kind)
	if look := actor.Founder; look != nil {
		return founder.VisualIdentity{Class: class, Ancestry: look.Ancestry, Gender: look.Gender,
			KitID: look.KitID, ArmorID: look.ArmorID, Shield: look.Shield,
			WeaponID: look.Weapon.ID, WeaponSeed: look.WeaponSeed, Appearance: look.Appearance}, true
	}
	if actor.Team != expedition.Party {
		return founder.VisualIdentity{}, false
	}
	kits := founder.Kits(class)
	if len(kits) == 0 {
		return founder.VisualIdentity{}, false
	}
	kit := kits[0]
	return founder.VisualIdentity{Class: class, Ancestry: founder.Human, Gender: founder.DefaultGender,
		KitID: kit.ID, WeaponID: kit.Weapon.ID}, true
}

func paintBattleIcon(dst draw.Image, at image.Point, size int, sprite image.Image) {
	target := image.Rect(0, 0, size, size).Add(at)
	imagescale.ApproxBiLinear.Scale(dst, target, sprite, sprite.Bounds(), draw.Over, nil)
}

func (a artwork) drawActor(dst draw.Image, at image.Point, actor expedition.Actor, threat *expedition.Threat, frame string) {
	if a.showsFallen(actor, threat, frame) {
		_, person := battleIdentity(actor)
		layDown(dst, at, tileSize, person, func(tile *image.RGBA) { a.drawStanding(tile, image.Point{}, actor, threat, frame) })
		return
	}
	a.drawStanding(dst, at, actor, threat, frame)
}

// drawStanding draws a figure in its own pose, alive or fallen.
func (a artwork) drawStanding(dst draw.Image, at image.Point, actor expedition.Actor, threat *expedition.Threat, frame string) {
	if sprite := ambushActorSprite(a.runners, actor); sprite != nil {
		paintBattleIcon(dst, at, tileSize, sprite)
		return
	}
	if icon := figureIcon(actor); icon != nil {
		paintBattleIcon(dst, at, tileSize, icon)
		return
	}
	if painted := paintedCreature(actor, creaturePose(actor, threat, frame)); painted != nil {
		paintBattleIcon(dst, at, tileSize, painted)
		return
	}
	if signatureFrame := signatureActorFrame(actor, threat, frame); signatureFrame != "" {
		a.signature.draw(dst, signatureFrame, at)
		return
	}
	switch actor.Kind {
	case "orchard-keeper":
		a.room.draw(dst, "keeper", at)
		return
	case "pruner", "boar":
		a.room.draw(dst, actor.Kind, at)
		return
	}
	if look, ok := battleIdentity(actor); ok {
		sprite := founderIdentitySprite(a.pieces, a.actorSpecs, look)
		if sprite.Bounds().Dx() == tileSize {
			drawFounderAt(dst, at, sprite, look.Ancestry)
		} else {
			paintBattleIcon(dst, at, tileSize, sprite)
		}
		return
	}
	if frame == "" {
		frame = a.actorSpecs.frameFor(actor, threat)
	}
	for _, layer := range a.actorSpecs.Frames[frame].Layers {
		if actor.Carried != nil && strings.Contains(layer, ".held-") {
			continue
		}
		a.pieces.draw(dst, layer, at)
	}
	if actor.Carried != nil {
		drawRecoveredWeapon(dst, at, actor.Carried.ID, actor.Carried.Seed)
	}
}

func (a artwork) scene(data world.WestgateScene, camera image.Rectangle, actorOverrides map[string]string) *image.RGBA {
	return a.sceneAt(data, camera, actorOverrides, tileSize)
}

func (a artwork) sceneAt(data world.WestgateScene, camera image.Rectangle, actorOverrides map[string]string, size int) *image.RGBA {
	dst := a.groundAt(data, camera, size)
	a.drawLanternLight(dst, data, camera, size)
	for _, actor := range sceneFigures(data, camera) {
		at := image.Pt((actor.At.X-camera.Min.X)*size, (actor.At.Y-camera.Min.Y)*size)
		tile := a.litFigure(data, actor.At, a.figureTile(data, actor, actorOverrides[actor.ID], size), size)
		draw.Draw(dst, tile.Bounds().Add(at), tile, image.Point{}, draw.Over)
	}
	if walls := a.wallOccluderAt(data, camera, size); walls != nil {
		draw.Draw(dst, dst.Bounds(), walls, image.Point{}, draw.Over)
	}
	if mark := a.threatMark(data, camera, size); mark != nil {
		at := image.Pt((data.Threat.At.X-camera.Min.X)*size, (data.Threat.At.Y-camera.Min.Y)*size)
		draw.Draw(dst, mark.Bounds().Add(at), mark, image.Point{}, draw.Over)
	}
	return dst
}

// groundAt paints the board without its figures: terrain, fixtures, fog and
// the spell and threat areas, at size pixels a square.
func (a artwork) groundAt(data world.WestgateScene, camera image.Rectangle, size int) *image.RGBA {
	res := a.groundRes(data)
	dst := image.NewRGBA(image.Rect(0, 0, camera.Dx()*res, camera.Dy()*res))
	if back := a.backdropFor(data); back != nil {
		a.paintBackdrop(dst, back, data, camera)
	} else if data.Site == expedition.AmbushSite && a.ambushGround != nil {
		a.paintAmbushGround(dst, data, camera)
	} else {
		a.paintBattleTiles(dst, data, camera, res)
	}
	for _, area := range data.Areas {
		drawSpellCellsAt(dst, camera, area.Cells, color.NRGBA{R: 113, G: 197, B: 79, A: 114}, res)
	}
	if data.Threat != nil && len(data.Threat.Cells) > 0 {
		drawSpellCellsAt(dst, camera, data.Threat.Cells, color.NRGBA{R: 241, G: 111, B: 49, A: 139}, res)
	}
	if res == tileSize {
		return scaleTile(dst, camera.Size().Mul(size))
	}
	if res == size {
		return dst
	}
	out := image.NewRGBA(image.Rectangle{Max: camera.Size().Mul(size)})
	imagescale.ApproxBiLinear.Scale(out, out.Bounds(), dst, dst.Bounds(), draw.Src, nil)
	return out
}

// groundRes is how many pixels a square of ground is painted at: the
// painted tiles' own 128 where a site has them, else the older 32.
func (a artwork) groundRes(data world.WestgateScene) int {
	switch {
	case a.backdropFor(data) != nil:
		return sheetCell
	case data.Site == expedition.AmbushSite && a.ambushGround != nil:
		return tileSize
	case scenePalette(data) != "":
		if len(a.signature.painted) > 0 {
			return sheetCell
		}
		return tileSize
	case len(a.room.painted) > 0:
		return sheetCell
	}
	return tileSize
}

// sceneFigures lists the figures standing on the visible board, in drawing
// order: on the ambush road the fallen lie under the living.
func sceneFigures(data world.WestgateScene, camera image.Rectangle) []expedition.Actor {
	actors := data.Actors
	if data.Site == expedition.AmbushSite {
		actors = slices.Clone(actors)
		slices.SortStableFunc(actors, func(a, b expedition.Actor) int {
			switch {
			case a.Condition() == expedition.Dead && b.Condition() != expedition.Dead:
				return -1
			case a.Condition() != expedition.Dead && b.Condition() == expedition.Dead:
				return 1
			default:
				return 0
			}
		})
	}
	var shown []expedition.Actor
	for _, actor := range actors {
		if image.Pt(actor.At.X, actor.At.Y).In(camera) && !actor.Escaped && !actor.Destroyed && actor.Crew != expedition.Safe {
			shown = append(shown, actor)
		}
	}
	return shown
}

// figureTile draws one figure on a transparent square of size pixels. Art
// made for 32-pixel squares is enlarged without smoothing; founders without
// pinned art are drawn at full resolution.
func (a artwork) figureTile(data world.WestgateScene, actor expedition.Actor, frame string, size int) *image.RGBA {
	if painted := paintedCreature(actor, creaturePose(actor, data.Threat, frame)); painted != nil {
		tile := image.NewRGBA(image.Rect(0, 0, size, size))
		paintBattleIcon(tile, image.Point{}, size, painted)
		return tile
	}
	if size != tileSize {
		if look, ok := battleIdentity(actor); ok && (actor.Figure != nil || !hasPinnedFounderArt(a.pieces, a.actorSpecs, look)) {
			tile := image.NewRGBA(image.Rect(0, 0, size, size))
			paintBattleIcon(tile, image.Point{}, size, composedIcon(actor, look))
			if a.showsFallen(actor, data.Threat, frame) {
				tile = fallen(tile, true)
			}
			if data.Site == world.DuelSite {
				drawDuelSide(tile, image.Point{}, size, actor.DuelSide)
			}
			return tile
		}
	}
	tile := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	a.drawActor(tile, image.Point{}, actor, data.Threat, frame)
	if data.Site == world.DuelSite {
		drawDuelSide(tile, image.Point{}, tileSize, actor.DuelSide)
	}
	return scaleTile(tile, image.Pt(size, size))
}

// threatMark is the marker over a square a foe is about to strike, or nil.
func (a artwork) threatMark(data world.WestgateScene, camera image.Rectangle, size int) *image.RGBA {
	if data.Threat == nil || len(data.Threat.Cells) != 0 || !image.Pt(data.Threat.At.X, data.Threat.At.Y).In(camera) {
		return nil
	}
	return a.roomTile("threat", size)
}

// roomTile is one tile of the pump-house atlas at size pixels.
func (a artwork) roomTile(key string, size int) *image.RGBA {
	tile := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	a.room.draw(tile, key, image.Point{})
	return scaleTile(tile, image.Pt(size, size))
}

// scaleTile enlarges 32-pixel art to size without smoothing.
func scaleTile(src *image.RGBA, size image.Point) *image.RGBA {
	if src.Bounds().Size() == size {
		return src
	}
	dst := image.NewRGBA(image.Rectangle{Max: size})
	imagescale.NearestNeighbor.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

func (a artwork) paintBattleTiles(dst *image.RGBA, data world.WestgateScene, camera image.Rectangle, res int) {
	_, _, raised := a.raisedWalls(data)
	defer func() {
		if raised {
			a.paintRaisedWalls(dst, data, camera, res, false)
		}
	}()
	for y := camera.Min.Y; y < camera.Max.Y; y++ {
		for x := camera.Min.X; x < camera.Max.X; x++ {
			p := expedition.Point{X: x, Y: y}
			at := image.Pt((p.X-camera.Min.X)*res, (p.Y-camera.Min.Y)*res)
			tile := data.Tiles[y-1][x-1]
			if tile.Kind == "" {
				a.paintBattleFogAt(dst, at, p, res)
				continue
			}
			if raised && wallBlock(data, p) {
				continue // painted with the raised walls, after the floor
			}
			// A way through a raised wall is drawn with the walls, over
			// its floor.
			_, _, door := a.raisedDoor(data, p)
			base, feature := terrain(tile, p, data)
			ground := a.groundKey(data, p)
			if prefix := scenePalette(data); prefix != "" {
				a.signature.drawAt(dst, ground, at, res, p)
				a.signature.drawOverlays(dst, at, res, p, ground, a.groundNeighbours(data, p))
				if !door {
					a.drawSignatureObject(dst, at, prefix, tile, res, p)
				}
			} else {
				floor := base
				if ground == "wall-top" {
					floor = ground
				}
				a.room.drawAt(dst, floor, at, res, p)
				a.room.drawOverlays(dst, at, res, p, ground, a.groundNeighbours(data, p))
			}
			if data.Site != world.DuelSite {
				for _, decal := range a.decals[p] {
					a.room.drawAt(dst, decal, at, res, p)
				}
			}
			if door {
				feature = ""
			}
			if feature == "door-open" || feature == "door-closed" {
				a.room.drawAt(dst, "jamb", at, res, p)
			}
			if scenePalette(data) == "" || tile.Exit {
				a.room.drawAt(dst, feature, at, res, p)
			}
			if tile.Remembered {
				drawRememberedAt(dst, at, res)
			}
		}
	}
}

func drawDuelSide(dst draw.Image, at image.Point, size int, team expedition.Team) {
	marker := color.NRGBA{R: 80, G: 199, B: 221, A: 255}
	if team == expedition.Foes {
		marker = color.NRGBA{R: 243, G: 161, B: 90, A: 255}
	}
	rect := image.Rect(7*size/tileSize, size-4*size/tileSize, size-7*size/tileSize, size-2*size/tileSize)
	draw.Draw(dst, rect.Add(at), image.NewUniform(marker), image.Point{}, draw.Over)
}

func tileOffset(camera image.Rectangle, p expedition.Point) image.Point {
	return image.Pt((p.X-camera.Min.X)*tileSize, (p.Y-camera.Min.Y)*tileSize)
}

func pngBytes(img image.Image) ([]byte, error) {
	var result bytes.Buffer
	if err := png.Encode(&result, img); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}

func drawRouteDot(dst draw.Image, point image.Point) {
	source := image.NewUniform(color.NRGBA{R: 253, G: 224, B: 139, A: 255})
	rect := image.Rect(point.X-2, point.Y-2, point.X+3, point.Y+3)
	draw.Draw(dst, rect, source, image.Point{}, draw.Over)
}
