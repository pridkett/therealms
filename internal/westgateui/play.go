package westgateui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/bbs-common/cells"
	"github.com/pridkett/bbs-common/kitty"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/pointer"
	"github.com/pridkett/therealms/internal/realmspaint"
	"github.com/pridkett/therealms/world"
	imagescale "golang.org/x/image/draw"
)

type menuPort struct{ *door.Session }

func (p menuPort) ScreenProfile() door.ScreenProfile { return p.TerminalProfile() }

type board struct {
	ctx    context.Context
	port   *door.Session
	client *world.Client
	scope  world.Scope
	data   world.WestgateScene
	duel   world.Duel
	town   func() error
	assets artwork

	focus          expedition.Point
	path           expedition.MovePreview
	spell          expedition.SpellPreview
	layout         viewport
	placedView     viewport
	frame          kitty.Frame
	text           realmspaint.TextRows
	raster         *image.NRGBA
	where          kitty.FramePlacement
	background     *image.RGBA
	occluder       *image.RGBA // raised wall tops, laid over figures behind them
	repaint        bool
	statusDirty    bool
	focusDirty     bool
	status         string
	sound          effects
	cues           []expedition.Event
	reduced        bool
	animation      *animation
	moves          *movePlayback
	notice         []string // title, then lines, of a moment the player must see
	movesShown     int
	lastFrame      string
	menu           []expedition.Command
	menuKind       string
	dialog         battleDialog
	nextSharedPoll time.Time
	firstPerson    bool
	facing         int
	projection     *perspective
	rosterTop      int
	rosterRows     []battleTarget
	hitButtons     []battleControl

	// Sprite mode: the board image holds only the ground, and figures and
	// markers are placed over it from a sprite sheet.
	sprites      spriteLayer
	spriteMode   bool
	motionDirty  bool          // sprites moved between frames of a playback
	warm         []*image.RGBA // effect frames sent ahead for warmFor
	warmFor      *movePlayback
	warmSize     int
	loopArt      map[string][]*image.RGBA // drawings of water, banners and lights
	bird         birdFlight
	ambientTick  int64
	viewKey      viewKey                    // which first-person view projection holds
	depthArt     map[string]*image.RGBA     // padded first-person sprites, by name
	billboards   map[string]billboardMaster // first-person figure art
	goalsShown   []int                      // which goals the sidebar has room for
	paintFigures bool                       // paint figures into the image even where sprites work
	ground       groundKey
	figureScene  world.WestgateScene
	figureFrames map[string]string
	figureArt    map[string]*image.RGBA
	litArt       map[litKey]*image.RGBA // figures lit where they stand
}

type animation struct {
	key, actor string
	started    time.Time
}

// Play opens the current encounter. The worker owns all commands and dice.
// Closing this view leaves the saved action, turn and wounds in place.
func Play(ctx context.Context, session *door.Session, client *world.Client, scope world.Scope, scene world.WestgateScene, sound *doorsound.Player, town func() error) error {
	return playEncounter(ctx, session, client, scope, scene, sound, world.Duel{}, town)
}

func playEncounter(ctx context.Context, session *door.Session, client *world.Client, scope world.Scope, scene world.WestgateScene, sound *doorsound.Player, duel world.Duel, town func() error) error {
	assets, err := loadSceneArt(ctx, client, scope.WorldID, scene.ArtRevision)
	if err == nil {
		if scene.Site == world.OrchardSite {
			assets, err = loadOrchardArt(assets)
		} else if scenePalette(scene) != "" {
			assets, err = loadSignatureArt(assets, scene.Site)
		}
	}
	if err != nil {
		return err
	}
	b := &board{
		ctx: ctx, port: session, client: client, scope: scope, data: scene, assets: assets, duel: duel, town: town,
		focus: sceneFocus(scene), sound: effects{player: sound, revision: scene.Revision, scored: -1},
	}
	b.useHostFrames()
	b.firstPerson = scene.Exploring
	if scene.Site == expedition.AmbushSite || scene.Approach == expedition.ApproachLoading {
		b.facing = 1
	} else {
		b.facing = 2
	}
	if b.firstPerson {
		if err := b.point(b.stepInView(b.focus, door.KeyUp)); err != nil {
			return err
		}
	}
	for ctx.Err() == nil {
		if b.data.Result != nil {
			if b.duel.ID != "" {
				return ShowDuelRecap(session, scope.RulerID, b.duel)
			}
			b.menuKind = "report"
			b.repaint, b.focusDirty = true, true
			return screen.WithKitty(session, b.run)
		}
		b.repaint, b.focusDirty = true, true
		b.menu, b.menuKind = nil, ""
		if err := screen.WithKitty(session, b.run); err != nil {
			return err
		}
		if b.data.Result != nil {
			continue
		}
		if b.menuKind == "" {
			return nil
		}
		if b.menuKind == "town" {
			if err := b.town(); err != nil {
				return err
			}
			continue
		}
		if b.menuKind == "roster" {
			if err := showRoster(session, b.data); err != nil {
				return err
			}
			continue
		}
		if b.menuKind == "inspect" {
			if err := b.inspect(); err != nil {
				return err
			}
			continue
		}
	}
	return nil
}

func sceneFocus(scene world.WestgateScene) expedition.Point {
	for _, actor := range scene.Actors {
		if actor.ID == scene.Active {
			return actor.At
		}
	}
	return expedition.Point{X: 8, Y: 6}
}

func (b *board) run(terminal *screen.KittyScreen) (err error) {
	defer func() { err = errors.Join(err, b.send(b.sprites.close()), b.frame.Close(b.send)) }()
	b.raster = nil
	b.clear()
	discardPointer := false
	for b.ctx.Err() == nil {
		if err := b.refreshShared(); err != nil {
			return err
		}
		g := b.port.Geometry()
		if g.Cells.X < 20 || g.Cells.Y < 9 {
			return ErrSmall
		}
		if b.data.Exploring {
			b.layout = arrangeView(g, b.layout.camera, b.focus, b.firstPerson)
		} else {
			b.layout = arrangeTactical(g, b.layout.camera, b.focus, b.firstPerson)
		}
		if !b.layout.camera.Empty() {
			b.layout.camera = fitCamera(b.layout.camera, siteBounds(b.data), b.focus)
		}
		if b.layout != b.placedView {
			b.repaint, b.focusDirty = true, true
			discardPointer = b.placedView.geometry.Cells.X != 0
		}
		if err := b.paint(terminal); err != nil {
			return err
		}
		b.sound.score(b.data)
		b.playCues()
		if b.data.Result != nil && b.menuKind != "report" && b.moves == nil {
			return nil
		}
		key, ready, err := b.port.KeyWithin(b.motionWait())
		if err != nil {
			return err
		}
		if ready {
			// Answer only the newest of a burst of pointer moves: each one
			// can preview a route and repaint the whole board.
			if key, err = pointer.Latest(b.port, key); err != nil {
				return err
			}
		}
		if !ready {
			discardPointer = false
			now := time.Now()
			if b.animationFrame() != b.lastFrame || b.moves != nil && (b.moves.step(now) != b.movesShown || b.moves.done(now)) {
				b.repaint, b.focusDirty = true, true
			} else if b.moves != nil && b.spriteMode || b.ambientDue(now) {
				b.motionDirty = true
			}
			continue
		}
		b.skipPlayback(key)
		if key == door.KeyResize || b.port.Geometry() != g {
			discardPointer = true
			continue
		}
		if discardPointer {
			_, _, _, click := key.Mouse()
			_, _, hover := key.MouseHover()
			if click || hover {
				continue
			}
		}
		if stop, err := b.key(key); stop || err != nil {
			return err
		}
	}
	return nil
}

var ErrSmall = errors.New("enlarge the terminal to at least 20 columns and 9 rows")

func (b *board) paint(terminal *screen.KittyScreen) error {
	if want := b.wantSprites(); want != b.spriteMode {
		b.spriteMode, b.repaint = want, true
	}
	if b.repaint {
		frame := b.animationFrame()
		var overrides map[string]string
		if frame != "" {
			overrides = map[string]string{b.animation.actor: frame}
		}
		if b.firstPerson {
			if !b.spriteMode {
				b.moves = nil // the painted view shows the receipt as is
			}
			// The view itself changes only with the receipt, the eye or the
			// facing; figures moving in it are sprites.
			key := viewKey{revision: b.data.Revision, eye: sceneFocus(b.data), facing: b.facing, frame: frame, live: b.spriteMode}
			if len(b.data.Tiles) > 0 && len(b.data.Tiles[0]) > 0 {
				key.tiles = &b.data.Tiles[0][0]
			}
			if b.projection == nil || key != b.viewKey {
				b.projection = b.assets.firstPerson(b.data, key.eye, b.facing, overrides, b.spriteMode)
				b.viewKey = key
			}
			b.figureScene, b.figureFrames = b.movingScene(), overrides
		} else if b.spriteMode {
			b.figureScene, b.figureFrames = b.movingScene(), overrides
			key := groundOf(b.data, b.layout)
			if b.background == nil || key != b.ground {
				b.background = b.assets.groundAt(b.data, b.layout.camera, b.layout.tilePixels)
				b.occluder = b.assets.wallOccluderAt(b.data, b.layout.camera, b.layout.tilePixels)
				b.ground = key
			}
		} else {
			b.background = b.assets.sceneAt(b.movingScene(), b.layout.camera, overrides, b.layout.tilePixels)
			b.occluder = nil
			b.ground = groundKey{}
		}
		if b.layout != b.placedView {
			b.clear()
		}
		b.lastFrame = frame
		b.repaint, b.focusDirty = false, true
	}
	if b.focusDirty || (b.statusDirty && b.layout.decorated()) {
		if err := b.paintMap(terminal); err != nil {
			if b.port.Geometry() != b.layout.geometry {
				b.repaint = true
				return nil
			}
			return err
		}
		b.placedView = b.layout
		b.focusDirty = false
		if !b.layout.decorated() && !b.dialogOpen() {
			return b.paintStatus()
		}
		return nil
	}
	if b.statusDirty {
		return b.paintStatus()
	}
	if b.motionDirty {
		// Only sprites moved: the board image is unchanged.
		b.motionDirty = false
		return b.presentSprites()
	}
	return nil
}

func (b *board) paintMap(terminal *screen.KittyScreen) error {
	if b.spell.Spell == "" {
		if _, err := b.previewSpell(b.focus); err != nil {
			return err
		}
	}
	if b.firstPerson {
		frame := image.NewRGBA(b.projection.Bounds())
		draw.Draw(frame, frame.Bounds(), b.projection.RGBA, image.Point{}, draw.Src)
		b.projection.mark(frame, b.focus, b.path.Steps, b.spell.Cells, b.data.Threat)
		return b.drawMap(terminal, frame)
	}
	if b.spriteMode {
		return b.drawMap(terminal, b.background)
	}
	return b.drawMap(terminal, b.renderTactical())
}

// renderTactical draws the route, aim and focus over the tactical scene.
func (b *board) renderTactical() *image.RGBA {
	camera := b.layout.camera
	frame := image.NewRGBA(b.background.Bounds())
	draw.Draw(frame, frame.Bounds(), b.background, image.Point{}, draw.Src)
	overlay := image.NewRGBA(image.Rect(0, 0, camera.Dx()*tileSize, camera.Dy()*tileSize))
	for _, p := range b.path.Steps {
		if p != b.focus && image.Pt(p.X, p.Y).In(camera) {
			at := tileOffset(camera, p)
			drawRouteDot(overlay, at.Add(image.Pt(16, 16)))
		}
	}
	outlineAim(overlay, camera, b.spell.Cells)
	b.assets.room.draw(overlay, "focus", tileOffset(camera, b.focus))
	imagescale.NearestNeighbor.Scale(frame, frame.Bounds(), overlay, overlay.Bounds(), draw.Over, nil)
	return frame
}

func (b *board) drawMap(terminal *screen.KittyScreen, frame image.Image) error {
	placement := b.layout.panel
	if b.layout.decorated() {
		readout := b.readout()
		if !b.dialogOpen() {
			if err := b.paintStatusText(readout); err != nil {
				return err
			}
		}
		frame = b.paintDashboard(frame, readout)
	}
	if b.layout.padded() && !b.dialogOpen() {
		panel := image.NewRGBA(image.Rectangle{Max: b.layout.panelPixels.Size()})
		draw.Draw(panel, b.layout.mapPixels.Sub(b.layout.panelPixels.Min), frame, frame.Bounds().Min, draw.Src)
		frame = panel
	}
	if b.dialogOpen() {
		frame = b.paintDialog(frame)
		if err := b.paintDialogText(); err != nil {
			return err
		}
		g := b.layout.geometry
		placement = screen.Placement{Col: 1, Row: 1, Cols: g.Cells.X, Rows: g.Cells.Y}
	}
	g := b.layout.geometry
	var measured image.Point
	if g.Measured {
		measured = g.Pixels
	}
	cells := image.Rect(placement.Col, placement.Row, placement.Col+placement.Cols, placement.Row+placement.Rows)
	where, ok := kitty.NewViewport(g.Cells, measured).FramePlacement(cells, placement.Z)
	if !ok {
		return errors.New("Kitty placement is outside the current terminal")
	}
	b.raster = realmspaint.NRGBA(frame, b.raster)
	// The shared frame sends only the cells that changed since the last
	// presentation, or a complete image when the placement moved.
	if _, err := b.frame.Present(b.raster, where, nil, b.send); err != nil {
		return err
	}
	b.where = where
	return b.presentSprites()
}

// useHostFrames turns on the frame features the host verified. With in-place
// edits a changed square rewrites the stored board image even when its pixels
// do not map one to one onto cells, such as before the cell size is known,
// instead of resending the whole board.
func (b *board) useHostFrames() {
	b.frame.EditInPlace = b.port.KittyFrames().Edit
}

// send writes Kitty output and flushes it to the caller.
func (b *board) send(output string) error {
	if output == "" {
		return nil
	}
	b.port.Print(output)
	return b.port.Flush()
}

// clear erases the screen. ESC [2J also removes Kitty placements, so the
// next frame is sent whole.
func (b *board) clear() {
	b.port.Print("\x1b[0m\x1b[2J")
	b.frame.Invalidate()
	b.sprites.cleared()
	b.text.Cleared()
}

// flushText writes the text rows that changed. Clients that keep one image
// per cell lose the art under them, so those cells are sent again with the
// next frame.
func (b *board) flushText() error {
	out, erased := b.text.Take(b.layout.geometry.Cells.X)
	if out == "" {
		return nil
	}
	b.port.Print(out)
	if b.raster != nil {
		w := b.where
		area := image.Rect(w.Col, w.Row, w.Col+w.Cols, w.Row+w.Rows)
		b.frame.Refresh(realmspaint.CellPixels(erased, area, b.raster.Bounds().Size())...)
		if len(erased) > 0 {
			b.sprites.disturbed()
		}
	}
	return b.port.Flush()
}

type button struct {
	key   door.Key
	label string
}

func (b *board) buttons() []button {
	var town []button
	if b.town != nil {
		town = []button{{'T', "T Town"}}
	}
	g := b.layout.geometry
	if b.data.Exploring {
		result := []button{{'A', "A Actions"}, {'H', "H Search"}, {'R', "R Roster"}, {'Q', "Q Return"}, {'V', "V View"}}
		if b.firstPerson {
			result = append(result, button{'[', "[ Left"}, button{']', "] Right"})
		}
		return result
	}
	if b.firstPerson {
		start := append([]button{{'A', "A Act"}}, town...)
		return append(start, button{'[', "[ Left"}, button{']', "] Right"}, button{'V', "V Map"},
			button{'R', "R Party"}, button{'E', "E End turn"}, button{'Q', "Q Back"})
	}
	actions, roster, back := "A Actions", "R Roster", "Q Return"
	if b.town != nil && g.Cells.X < 86 {
		actions, roster, back = "A Act", "R Party", "Q Back"
	}
	result := append([]button{{'A', actions}, {'E', "E End turn"}, {'R', roster}, {'Q', back}}, town...)
	if g.Cells.X >= 60 {
		result = append(result, button{'S', "S Sound"}, button{'M', "M Motion"})
	}
	result = append(result, button{'V', "V View"})
	if g.Cells.X >= 86 {
		result = append(result, button{'I', "I Inspect"})
	}
	return result
}

type battleReadout struct {
	title, turn, header, message string
}

func (b *board) readout() battleReadout {
	title, other := "Westgate Pump House", "Ally"
	if b.data.Title != "" {
		title = b.data.Title
	}
	if b.duel.ID != "" {
		other = "Opponent"
	}
	turn := fmt.Sprintf("Round %d", b.data.Round)
	header := title + "   " + turn
	if len(b.data.Participants) > 0 {
		if b.waitingForAlly() {
			header = other + "'s turn   " + header
			turn += "  ·  " + other + "'s turn"
		} else if b.data.BattleDeadlines != nil && b.data.BattleDeadlines.ActingFor != "" {
			header = "Relief turn   " + header
			turn += "  ·  Relief turn"
		} else {
			header = "Your turn   " + header
			turn += "  ·  Your turn"
		}
	}
	for _, actor := range b.data.Actors {
		if actor.ID == b.data.Active {
			header += fmt.Sprintf("   %s  HP %d/%d  AP %d/%d", actor.Name, actor.HP, actor.MaxHP, actor.AP, actor.MaxAP)
			break
		}
	}
	if b.data.Exploring {
		mode := "Explore"
		if b.data.Searching {
			mode = "Search"
		}
		header = fmt.Sprintf("%s   %s   %d movement left", title, mode, b.data.Remaining)
	}
	if casting := castStatus(b.data.Actors, b.data.Active); casting != "" {
		header += "  /  " + casting
	}
	if b.firstPerson {
		header += "  /  Facing " + headingNames[b.facing]
	}
	message := b.status
	if message == "" && len(b.data.Recent) > 0 {
		message = b.data.Recent[len(b.data.Recent)-1].Text
	}
	if message == "" {
		message = castStatus(b.data.Actors, b.data.Active)
		if message == "" {
			if b.duel.ID != "" {
				message = "Move and act on your turn. Return to the duel menu to yield."
			} else if b.data.Site == world.OrchardSite {
				message = "Open the spillway and guide both pruners to the western shelter."
			} else if b.data.Objective != "" {
				message = b.data.Objective
			} else if b.data.Approach == expedition.ApproachToll && b.data.Round == 1 {
				message = "The toll collector wants safe passage. Focus on the collector to negotiate."
			} else {
				message = "Free the locking pin, drain the channel and bring both engineers out."
			}
		}
	}
	if b.data.Exploring && b.data.Remaining == 0 {
		message = "No movement left. Your company stays here."
	} else if b.data.Exploring && b.status == "" && len(b.data.Recent) == 0 {
		message = "Arrows or mouse select a square. Enter or click to move."
	}
	if warning := b.deadlineMessage(); warning != "" {
		message = warning + " " + message
	}
	if b.data.Threat != nil {
		if b.data.Threat.Kind == "dragon-breath" {
			message = "Dragon breath threatens the marked squares. Recesses shelter you."
			if b.status != "" {
				message = b.status + " " + message
			}
		} else {
			message = fmt.Sprintf("Drake shove aimed at %d,%d. %s", b.data.Threat.At.X, b.data.Threat.At.Y, message)
		}
	}
	return battleReadout{title: title, turn: turn, header: header, message: message}
}

func (b *board) paintStatus() error {
	if err := b.paintStatusText(b.readout()); err != nil || b.raster == nil {
		return err
	}
	// Restore any art that the status text displaced.
	if _, err := b.frame.Present(b.raster, b.where, nil, b.send); err != nil {
		return err
	}
	return b.presentSprites()
}

func (b *board) paintStatusText(readout battleReadout) error {
	b.statusDirty = false
	cols, rows := b.layout.geometry.Cells.X, b.layout.geometry.Cells.Y
	var bar []string
	for _, action := range b.buttons() {
		bar = append(bar, "["+action.label+"]")
	}
	paint := func(row int, value string) {
		b.text.Set(1, row, fit(value, cols-1))
	}
	paint(1, readout.header)
	focus := b.focusText()
	if !b.data.Exploring && !b.layout.decorated() {
		focus = "Arrows + Enter to move · A Actions"
	}
	paint(rows-2, focus)
	paint(rows-1, readout.message)
	paint(rows, strings.Join(bar, " "))
	if b.layout.decorated() {
		paint(2, b.initiativeStrip())
		for i, actor := range b.data.Actors[:min(len(b.data.Actors), rows-5)] {
			paint(i+3, actor.Name+" · "+combatantStatus(actor))
		}
	} else if col := b.layout.initiative; col > 0 {
		b.paintInitiative(col, rows-3, cols-col+1)
	} else if b.layout.turnStrip {
		paint(2, b.initiativeStrip())
	}
	return b.flushText()
}

func (b *board) hit(col, row int) (expedition.Point, bool) {
	if b.placedView.geometry != b.port.Geometry() {
		return expedition.Point{}, false
	}
	if !b.firstPerson || b.projection == nil {
		return b.placedView.hit(col, row)
	}
	p, ok := b.placedView.logicalCell(col, row, viewWidth, viewHeight)
	if !ok {
		return expedition.Point{}, false
	}
	at := b.projection.hits[p.Y*viewWidth+p.X]
	return at, inRoom(at)
}

func fit(text string, width int) string {
	return cells.Truncate(text, width, "")
}

func (b *board) focusText() string {
	p := b.focus
	if b.spell.Spell != "" {
		return fmt.Sprintf("%d,%d  %s", p.X, p.Y, b.aimText())
	}
	var parts []string
	for _, actor := range b.data.Actors {
		if actor.At == p && !actor.Escaped && !actor.Destroyed {
			label := actor.Name + " " + string(actor.Condition())
			if b.duel.ID != "" {
				if actor.RulerID == b.scope.RulerID {
					label += " / Your company"
				} else {
					label += " / Opposing company"
				}
			}
			if actor.Control != nil {
				rule, _ := expedition.SpellInfo(actor.Control.Spell)
				label += fmt.Sprintf(" / %s %d turns", rule.Name, actor.Control.TurnsLeft)
			}
			parts = append(parts, label)
		}
	}
	if len(parts) == 0 {
		tile := b.data.Tiles[p.Y-1][p.X-1]
		name := string(tile.Kind)
		if name == "" {
			name = "unexplored"
		}
		if tile.Object != "" {
			name = strings.ReplaceAll(tile.Object, "-", " ")
		}
		parts = append(parts, name)
		if tile.Trap != "" {
			trap := string(tile.Trap) + " trap"
			if tile.Trap == expedition.TrapArmed {
				trap += fmt.Sprintf(" DC %d", tile.TrapDifficulty)
			}
			parts = append(parts, trap)
		}
	}
	if b.path.Cost > 0 {
		unit := "AP"
		if b.data.Exploring {
			unit = "movement"
		}
		parts = append(parts, fmt.Sprintf("Move %d %s", b.path.Cost, unit))
	}
	for _, option := range b.data.Actions {
		if option.At == p && option.Kind != expedition.Move {
			parts = append(parts, actionLabel(option, b.data))
		}
	}
	return fmt.Sprintf("%d,%d  %s", p.X, p.Y, strings.Join(parts, " / "))
}

func (b *board) key(key door.Key) (bool, error) {
	if b.dialogOpen() {
		return b.dialogKey(key)
	}
	if col, row, wheel, click := key.Mouse(); click && b.placedView.decorated() {
		if b.placedView.geometry != b.port.Geometry() {
			return false, nil
		}
		if point, ok := b.placedView.pointer(col, row); ok {
			if wheel != 0 && point.In(b.placedView.chrome.roster) {
				b.scrollCombatants(wheel)
				return false, nil
			}
			if wheel == 0 {
				for _, row := range b.rosterRows {
					if point.In(row.box) && inRoom(row.at) {
						return false, b.point(row.at)
					}
				}
				for _, button := range b.hitButtons {
					if point.In(button.box) {
						return b.key(button.key)
					}
				}
			}
		}
	}
	if col, row, wheel, click := key.Mouse(); click && wheel != 0 && !b.firstPerson {
		if _, ok := b.hit(col, row); ok {
			return false, b.scrollMap(wheel)
		}
	}
	if col, row, wheel, click := key.Mouse(); click && wheel == 0 {
		if point, ok := b.hit(col, row); ok {
			alreadyAimed := b.spell.Spell != "" && b.spell.Center == point
			if err := b.point(point); err != nil {
				return false, err
			}
			if b.releaseAt(point) && !alreadyAimed {
				return false, nil
			}
			return b.commitFocus()
		}
		if !b.layout.decorated() && row == b.layout.geometry.Cells.Y {
			start := 1
			for _, action := range b.buttons() {
				end := start + cells.Width(action.label) + 2
				if col >= start && col < end {
					return b.key(action.key)
				}
				start = end + 1
			}
		}
		return false, nil
	}
	if col, row, hover := key.MouseHover(); hover {
		if point, ok := b.hit(col, row); ok {
			return false, b.point(point)
		}
		return false, nil
	}
	p := b.focus
	switch key.Upper() {
	case door.KeyEsc, 'Q':
		return true, nil
	case 'T':
		if b.town != nil {
			b.menuKind = "town"
			return true, nil
		}
	case 'R':
		b.menuKind = "roster"
		return true, nil
	case 'I':
		b.menuKind = "inspect"
		return true, nil
	case 'A':
		if b.waitingForAlly() {
			b.status, b.focusDirty = "The other ruler is choosing an action.", true
			return false, nil
		}
		var choices []expedition.Command
		for _, action := range b.data.Actions {
			if action.Kind != expedition.Move && action.Kind != expedition.ReleaseSpell {
				choices = append(choices, action)
			}
		}
		return false, b.openActions(choices, b.actionTitle())
	case 'X', 'C', 'G', 'D', 'W':
		if !b.data.Exploring {
			return false, b.combatShortcut(key.Upper())
		}
	case 'H':
		if i := slices.IndexFunc(b.data.Actions, func(c expedition.Command) bool { return c.Kind == expedition.SearchMode }); i >= 0 {
			return false, b.order(b.data.Actions[i])
		}
	case 'E':
		if i := slices.IndexFunc(b.data.Actions, func(c expedition.Command) bool { return c.Kind == expedition.EndTurn }); i >= 0 {
			return false, b.order(b.data.Actions[i])
		}
	case 'S':
		b.status = b.sound.player.ToggleMute()
		b.focusDirty = true
	case 'M':
		b.reduced = !b.reduced
		if b.reduced {
			b.animation, b.moves = nil, nil
			b.status = "Reduced motion on."
		} else {
			b.status = "Reduced motion off."
		}
		b.repaint, b.focusDirty = true, true
	case 'V':
		b.firstPerson = !b.firstPerson
		b.repaint, b.focusDirty = true, true
		if b.firstPerson {
			return false, b.point(b.stepInView(sceneFocus(b.data), door.KeyUp))
		}
	case '[', ']':
		if b.firstPerson {
			turn := 1
			if key == '[' {
				turn = -1
			}
			b.facing = (b.facing + turn + len(headings)) % len(headings)
			b.repaint, b.focusDirty = true, true
			return false, b.point(b.stepInView(sceneFocus(b.data), door.KeyUp))
		}
	case door.KeyEnter:
		return b.commitFocus()
	case door.KeyPgUp, door.KeyPgDn:
		if b.layout.decorated() {
			direction := 1
			if key == door.KeyPgUp {
				direction = -1
			}
			b.scrollCombatants(direction * max(1, len(b.rosterRows)))
		}
	case door.KeyTab:
		for _, action := range b.data.Actions {
			if action.Kind != expedition.Move && action.At != (expedition.Point{}) && action.At != p {
				return false, b.point(action.At)
			}
		}
	case door.KeyLeft, door.KeyRight, door.KeyUp, door.KeyDown:
		p = b.stepInView(p, key)
		if b.moveLacksAP(p) {
			b.status, b.focusDirty = noMoveAP, true
		} else if b.status == noMoveAP {
			b.status = ""
		}
	}
	return false, b.point(p)
}

func (b *board) point(p expedition.Point) error {
	if p == b.focus {
		return nil
	}
	b.focus, b.path, b.spell, b.focusDirty = p, expedition.MovePreview{}, expedition.SpellPreview{}, true
	if ready, err := b.previewSpell(p); ready || err != nil {
		return err
	}
	for _, action := range b.data.Actions {
		if action.Kind != expedition.Move || action.At != p {
			continue
		}
		path, err := b.previewMove(world.WestgatePreview{Scope: b.scope, Revision: b.data.Revision, At: p})
		if err != nil {
			var remote *world.RemoteError
			if !errors.As(err, &remote) {
				return err
			}
			b.status = remote.Message
			return nil
		}
		b.path = path
		break
	}
	return nil
}

func (b *board) commitFocus() (bool, error) {
	if b.waitingForAlly() {
		b.status, b.focusDirty = "Your ally is choosing an action.", true
		return false, nil
	}
	var choices []expedition.Command
	for _, action := range b.data.Actions {
		if action.At == b.focus {
			choices = append(choices, action)
		}
	}
	switch len(choices) {
	case 0:
		b.status, b.focusDirty = "No action is available at that square.", true
		if b.moveLacksAP(b.focus) {
			b.status = noMoveAP
		}
		return false, nil
	case 1:
		return false, b.order(choices[0])
	default:
		return false, b.openActions(choices, b.actionTitle())
	}
}

func (b *board) order(order expedition.Command) error {
	request := world.WestgateOrder{Scope: b.scope, CommandID: rand.Text(), Revision: b.data.Revision, SiteRevision: &b.data.SiteRevision, Order: order}
	receipt, err := b.sendOrder(request)
	if err != nil && b.ctx.Err() == nil {
		var remote *world.RemoteError
		if !errors.As(err, &remote) {
			receipt, err = b.sendOrder(request)
		}
	}
	if err != nil {
		var remote *world.RemoteError
		if !errors.As(err, &remote) {
			return err
		}
		if remote.Code == "westgate_revision" || remote.Code == "site_revision" || remote.Code == "duel_revision" {
			scene, refreshErr := b.refreshScene()
			if refreshErr != nil {
				return refreshErr
			}
			b.installScene(scene, nil)
		}
		b.repaint, b.focusDirty, b.status = true, true, remote.Message
		return nil
	}
	wasExploring := b.data.Exploring
	b.installScene(receipt.Scene, receipt.Events)
	if order.Kind == expedition.StartSpell {
		b.firstPerson = false
	}
	if wasExploring && !b.data.Exploring {
		b.firstPerson = false
		b.focus = sceneFocus(b.data)
		b.status = "Contact in the pump house. Roll initiative."
	} else if b.firstPerson && (wasExploring || order.Kind == expedition.Move) {
		return b.point(b.stepInView(sceneFocus(b.data), door.KeyUp))
	}
	return nil
}

func (b *board) startAnimation(events []expedition.Event) {
	b.animation = nil
	for _, event := range events {
		if event.Kind == "troll_fell" || event.Kind == "troll_rose" || event.Kind == "troll_stirs" {
			b.status = event.Text
		}
		if event.Title != "" {
			b.showNotice(event.Title, event.Text)
		}
		if b.reduced {
			continue
		}
		switch event.Kind {
		case "troll_rose":
			b.animation = &animation{key: "troll-rise", actor: event.Actor, started: time.Now()}
		case "drake_surfaces":
			b.animation = &animation{key: "mooring-drake-rise", actor: event.Actor, started: time.Now()}
		case "shove_windup":
			b.animation = &animation{key: "mooring-drake-shove", actor: event.Actor, started: time.Now()}
		}
	}
}

func (b *board) animationFrame() string {
	if b.animation == nil {
		return ""
	}
	spec := b.assets.actorSpecs.Animations[b.animation.key]
	elapsed := time.Since(b.animation.started)
	for _, frame := range spec.Frames {
		elapsed -= time.Duration(frame.DelayMS) * time.Millisecond
		if elapsed < 0 {
			return frame.ID
		}
	}
	return ""
}
