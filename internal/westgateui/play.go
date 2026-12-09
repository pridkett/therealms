package westgateui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

type menuPort struct{ *door.Session }

func (p menuPort) ScreenProfile() door.ScreenProfile { return p.TerminalProfile() }

type board struct {
	ctx    context.Context
	port   *door.Session
	client *world.Client
	scope  world.Scope
	data   world.WestgateScene
	assets artwork

	focus      expedition.Point
	path       expedition.MovePreview
	spell      expedition.SpellPreview
	layout     viewport
	placedView viewport
	base       screen.ImageID
	background *image.RGBA
	repaint    bool
	focusDirty bool
	status     string
	sound      effects
	cues       []expedition.Event
	reduced    bool
	animation  *animation
	lastFrame  string
	menu       []expedition.Command
	menuKind   string
}

type animation struct {
	key, actor string
	started    time.Time
}

// Play opens the current encounter. The worker owns all commands and dice.
// Closing this view leaves the saved action, turn and wounds in place.
func Play(ctx context.Context, session *door.Session, client *world.Client, scope world.Scope, scene world.WestgateScene, sound *doorsound.Player) error {
	assets, err := loadArt()
	if err != nil {
		return err
	}
	b := &board{
		ctx: ctx, port: session, client: client, scope: scope, data: scene, assets: assets,
		focus: sceneFocus(scene), sound: effects{player: sound, revision: scene.Revision},
	}
	for ctx.Err() == nil {
		if b.data.Result != nil {
			return showResult(session, b.data.Result)
		}
		b.base = 0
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
		order, ok, err := chooseAction(session, b.data, b.menu)
		if err != nil {
			return err
		}
		if ok {
			if err := b.order(order); err != nil {
				return err
			}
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

func (b *board) run(terminal *screen.KittyScreen) error {
	b.port.Print("\x1b[0m\x1b[2J")
	for b.ctx.Err() == nil {
		g := b.port.Geometry()
		if g.Cells.X < 20 || g.Cells.Y < 9 {
			return ErrSmall
		}
		b.layout = arrange(g, b.layout.camera, b.focus)
		if b.layout != b.placedView {
			b.repaint, b.focusDirty = true, true
		}
		if err := b.paint(terminal); err != nil {
			return err
		}
		if len(b.cues) > 0 {
			b.sound.play(b.data.Revision, b.cues)
			b.cues = nil
		}
		if b.data.Result != nil {
			return nil
		}
		key, ready, err := b.port.KeyWithin(50 * time.Millisecond)
		if err != nil {
			return err
		}
		if !ready {
			if b.animationFrame() != b.lastFrame {
				b.repaint, b.focusDirty = true, true
			}
			continue
		}
		if key == door.KeyResize || b.port.Geometry() != g {
			continue
		}
		if stop, err := b.key(key); stop || err != nil {
			return err
		}
	}
	return nil
}

var ErrSmall = errors.New("enlarge the terminal to at least 20 columns and 9 rows")

func (b *board) paint(terminal *screen.KittyScreen) error {
	if b.repaint {
		frame := b.animationFrame()
		var overrides map[string]string
		if frame != "" {
			overrides = map[string]string{b.animation.actor: frame}
		}
		b.background = b.assets.scene(b.data, b.layout.camera, overrides)
		if b.layout != b.placedView {
			b.port.Print("\x1b[0m\x1b[2J")
		}
		b.lastFrame = frame
		b.repaint, b.focusDirty = false, true
	}
	if b.focusDirty {
		if err := b.paintMap(terminal); err != nil {
			if b.port.Geometry() != b.layout.geometry {
				b.repaint = true
				return nil
			}
			return err
		}
		b.placedView = b.layout
		b.focusDirty = false
		return b.paintStatus()
	}
	return nil
}

func (b *board) paintMap(terminal *screen.KittyScreen) error {
	if err := terminal.Release(b.base); err != nil {
		return err
	}
	b.base = 0
	camera := b.layout.camera
	frame := image.NewRGBA(b.background.Bounds())
	draw.Draw(frame, frame.Bounds(), b.background, image.Point{}, draw.Src)
	for _, p := range b.path.Steps {
		if p != b.focus && image.Pt(p.X, p.Y).In(camera) {
			at := tileOffset(camera, p)
			drawRouteDot(frame, at.Add(image.Pt(16, 16)))
		}
	}
	if b.spell.Spell == "" {
		if _, err := b.previewSpell(b.focus); err != nil {
			return err
		}
	}
	drawSpellCells(frame, camera, b.spell.Cells, color.NRGBA{R: 248, G: 157, B: 60, A: 95})
	b.assets.room.draw(frame, "focus", tileOffset(camera, b.focus))
	encoded, err := pngBytes(frame)
	if err != nil {
		return err
	}
	b.base, err = terminal.Draw(encoded, b.layout.panel)
	return err
}

type button struct {
	key   door.Key
	label string
}

func buttons(g door.Geometry) []button {
	result := []button{{'A', "A Actions"}, {'E', "E End turn"}, {'R', "R Roster"}, {'Q', "Q Return"}}
	if g.Cells.X >= 60 {
		result = append(result, button{'S', "S Sound"}, button{'M', "M Motion"})
	}
	if g.Cells.X >= 72 {
		result = append(result, button{'I', "I Inspect"})
	}
	return result
}

func (b *board) paintStatus() error {
	cols, rows := b.layout.geometry.Cells.X, b.layout.geometry.Cells.Y
	header := fmt.Sprintf("Westgate Pump House   Round %d", b.data.Round)
	for _, actor := range b.data.Actors {
		if actor.ID == b.data.Active {
			header += fmt.Sprintf("   %s  HP %d/%d  AP %d/%d", terminalText(actor.Name), actor.HP, actor.MaxHP, actor.AP, actor.MaxAP)
			break
		}
	}
	if casting := castStatus(b.data.Actors, b.data.Active); casting != "" {
		header += "  /  " + terminalText(casting)
	}
	message := b.status
	if message == "" && len(b.data.Recent) > 0 {
		message = b.data.Recent[len(b.data.Recent)-1].Text
	}
	if message == "" {
		message = castStatus(b.data.Actors, b.data.Active)
		if message == "" {
			message = "Free the locking pin, drain the channel and bring both engineers out."
		}
	}
	if b.data.Threat != nil {
		message = fmt.Sprintf("Drake shove aimed at %d,%d. %s", b.data.Threat.At.X, b.data.Threat.At.Y, message)
	}
	var bar []string
	for _, action := range buttons(b.layout.geometry) {
		bar = append(bar, "["+action.label+"]")
	}
	paint := func(row int, value string) {
		b.port.Print(fmt.Sprintf("\x1b[%d;1H\x1b[0m\x1b[2K%s", row, fit(value, cols-1)))
	}
	paint(1, header)
	paint(rows-2, b.focusText())
	paint(rows-1, terminalText(message))
	paint(rows, strings.Join(bar, " "))
	return b.port.Flush()
}

func fit(text string, width int) string {
	return text[:min(len(text), max(0, width))]
}

func (b *board) focusText() string {
	p := b.focus
	if b.spell.Spell != "" {
		return b.aimText()
	}
	var parts []string
	for _, actor := range b.data.Actors {
		if actor.At == p && !actor.Escaped && !actor.Destroyed {
			parts = append(parts, terminalText(actor.Name)+" "+string(actor.Condition()))
		}
	}
	if len(parts) == 0 {
		tile := b.data.Tiles[p.Y-1][p.X-1]
		name := string(tile.Kind)
		if tile.Object != "" {
			name = strings.ReplaceAll(tile.Object, "-", " ")
		}
		parts = append(parts, name)
	}
	if b.path.Cost > 0 {
		parts = append(parts, fmt.Sprintf("Move %d AP", b.path.Cost))
	}
	for _, option := range b.data.Actions {
		if option.At == p && option.Kind != expedition.Move {
			parts = append(parts, actionLabel(option, b.data))
		}
	}
	return fmt.Sprintf("%d,%d  %s", p.X, p.Y, strings.Join(parts, " / "))
}

func (b *board) key(key door.Key) (bool, error) {
	if col, row, wheel, click := key.Mouse(); click && wheel == 0 {
		if point, ok := b.layout.hit(col, row); ok {
			alreadyAimed := b.spell.Spell != "" && b.spell.Center == point
			if err := b.point(point); err != nil {
				return false, err
			}
			if b.releaseAt(point) && !alreadyAimed {
				return false, nil
			}
			return b.commitFocus()
		}
		if row == b.layout.geometry.Cells.Y {
			start := 1
			for _, action := range buttons(b.layout.geometry) {
				end := start + len(action.label) + 2
				if col >= start && col < end {
					return b.key(action.key)
				}
				start = end + 1
			}
		}
		return false, nil
	}
	if col, row, hover := key.MouseHover(); hover {
		if point, ok := b.layout.hit(col, row); ok {
			return false, b.point(point)
		}
		return false, nil
	}
	p := b.focus
	switch key.Upper() {
	case door.KeyEsc, 'Q':
		return true, nil
	case 'R':
		b.menuKind = "roster"
		return true, nil
	case 'I':
		b.menuKind = "inspect"
		return true, nil
	case 'A':
		for _, action := range b.data.Actions {
			if action.Kind != expedition.Move && action.Kind != expedition.ReleaseSpell {
				b.menu = append(b.menu, action)
			}
		}
		b.menuKind = "actions"
		return true, nil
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
			b.animation = nil
			b.status = "Reduced motion on."
		} else {
			b.status = "Reduced motion off."
		}
		b.repaint, b.focusDirty = true, true
	case door.KeyEnter:
		return b.commitFocus()
	case door.KeyTab:
		for _, action := range b.data.Actions {
			if action.Kind != expedition.Move && action.At != (expedition.Point{}) && action.At != p {
				return false, b.point(action.At)
			}
		}
	case door.KeyLeft:
		p.X = max(1, p.X-1)
	case door.KeyRight:
		p.X = min(expedition.Width, p.X+1)
	case door.KeyUp:
		p.Y = max(1, p.Y-1)
	case door.KeyDown:
		p.Y = min(expedition.Height, p.Y+1)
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
		path, err := b.client.PreviewWestgate(b.ctx, world.WestgatePreview{Scope: b.scope, Revision: b.data.Revision, At: p})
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
	var choices []expedition.Command
	for _, action := range b.data.Actions {
		if action.At == b.focus {
			choices = append(choices, action)
		}
	}
	switch len(choices) {
	case 0:
		b.status, b.focusDirty = "No action is available at that square.", true
		return false, nil
	case 1:
		return false, b.order(choices[0])
	default:
		b.menu, b.menuKind = choices, "actions"
		return true, nil
	}
}

func (b *board) order(order expedition.Command) error {
	request := world.WestgateOrder{Scope: b.scope, CommandID: rand.Text(), Revision: b.data.Revision, SiteRevision: &b.data.SiteRevision, Order: order}
	receipt, err := b.client.OrderWestgate(b.ctx, request)
	if err != nil && b.ctx.Err() == nil {
		var remote *world.RemoteError
		if !errors.As(err, &remote) {
			receipt, err = b.client.OrderWestgate(b.ctx, request)
		}
	}
	if err != nil {
		var remote *world.RemoteError
		if !errors.As(err, &remote) {
			return err
		}
		if remote.Code == "westgate_revision" {
			scene, refreshErr := b.client.Westgate(b.ctx, b.scope)
			if refreshErr != nil {
				return refreshErr
			}
			b.data = scene
			b.spell = expedition.SpellPreview{}
		}
		b.repaint, b.focusDirty, b.status = true, true, remote.Message
		return nil
	}
	oldActive := b.data.Active
	b.data, b.cues = receipt.Scene, receipt.Events
	if oldActive != b.data.Active {
		b.focus = sceneFocus(b.data)
	}
	b.startAnimation(receipt.Events)
	b.path, b.spell, b.status = expedition.MovePreview{}, expedition.SpellPreview{}, ""
	b.repaint, b.focusDirty = true, true
	return nil
}

func (b *board) startAnimation(events []expedition.Event) {
	b.animation = nil
	if b.reduced {
		return
	}
	for _, event := range events {
		switch event.Kind {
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
