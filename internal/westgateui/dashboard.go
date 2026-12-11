package westgateui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/realmspaint"
	imagescale "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

var (
	battleGold  = color.NRGBA{R: 240, G: 193, B: 111, A: 255}
	battlePaper = color.NRGBA{R: 251, G: 235, B: 205, A: 255}
	battleMuted = color.NRGBA{R: 175, G: 198, B: 192, A: 255}
	battleWell  = color.NRGBA{R: 13, G: 25, B: 33, A: 255}
	battleFocus = color.NRGBA{R: 48, G: 54, B: 47, A: 255}
	battleJade  = color.NRGBA{R: 148, G: 189, B: 166, A: 255}
	battleWound = color.NRGBA{R: 223, G: 142, B: 108, A: 255}
	battleDim   = color.NRGBA{R: 126, G: 146, B: 151, A: 255}
	runnerAmber = color.NRGBA{R: 224, G: 153, B: 99, A: 255}
	runnerSlate = color.NRGBA{R: 159, G: 187, B: 214, A: 255}
)

type battleTarget struct {
	box image.Rectangle
	at  expedition.Point
}

type battleControl struct {
	box image.Rectangle
	key door.Key
}

type dashboardPainter struct {
	*image.RGBA
	faces map[[2]int]font.Face
	// screen sizes the type and rules when the painter is not the whole
	// screen, such as one sprite square.
	screen image.Point
}

func (p *dashboardPainter) u(n int) int {
	if p.screen != (image.Point{}) {
		return battleUnits(p.screen, n)
	}
	return battleUnits(p.Bounds().Size(), n)
}

func (p *dashboardPainter) typeface(size int, bold bool) font.Face {
	key := [2]int{p.u(size), 0}
	if bold {
		key[1] = 1
	}
	if p.faces[key] == nil {
		p.faces[key] = realmspaint.Face(key[0], bold)
	}
	return p.faces[key]
}

func (p *dashboardPainter) text(box image.Rectangle, text string, size int, bold bool, ink color.Color, centered bool) {
	if box.Empty() {
		return
	}
	face := p.typeface(size, bold)
	line := text
	if font.MeasureString(face, line).Ceil() > box.Dx() {
		runes := []rune(line)
		for len(runes) != 0 {
			runes = runes[:len(runes)-1]
			line = string(runes) + "…"
			if font.MeasureString(face, line).Ceil() <= box.Dx() {
				break
			}
		}
	}
	x := box.Min.X
	if centered {
		x += (box.Dx() - font.MeasureString(face, line).Ceil()) / 2
	}
	metrics := face.Metrics()
	y := box.Min.Y + (box.Dy()-metrics.Height.Ceil())/2 + metrics.Ascent.Ceil()
	drawer := font.Drawer{Dst: p.SubImage(box).(*image.RGBA), Src: image.NewUniform(ink), Face: face, Dot: fixed.P(x, y)}
	drawer.DrawString(line)
}

func (b *board) paintDashboard(field image.Image, readout battleReadout) image.Image {
	v := b.layout
	p := dashboardPainter{RGBA: image.NewRGBA(image.Rectangle{Max: v.geometry.Pixels}), faces: make(map[[2]int]font.Face)}
	defer func() {
		for _, face := range p.faces {
			_ = face.Close()
		}
	}()
	realmspaint.Backdrop(p.RGBA, p.u)
	header := v.chrome.header
	turnWidth := min(header.Dx()/2, font.MeasureString(p.typeface(15, true), readout.turn).Ceil()+p.u(18))
	titleBox := image.Rect(header.Min.X, header.Min.Y, header.Max.X-turnWidth, header.Max.Y)
	turnBox := image.Rect(titleBox.Max.X, header.Min.Y, header.Max.X, header.Max.Y)
	p.text(titleBox, readout.title, 29, true, battlePaper, false)
	p.text(turnBox, readout.turn, 15, true, battleGold, true)
	realmspaint.Rule(p.RGBA, header.Min.X, header.Max.X, header.Max.Y-1, p.u)

	realmspaint.Panel(p.RGBA, v.chrome.mapWell, p.u)
	realmspaint.Fill(p.RGBA, v.chrome.mapWell.Inset(p.u(6)), battleWell)
	if v.perspective {
		imagescale.ApproxBiLinear.Scale(p.RGBA, v.mapPixels, field, field.Bounds(), draw.Over, nil)
	} else {
		draw.Draw(p.RGBA, v.mapPixels, field, field.Bounds().Min, draw.Over)
		if !b.spriteMode {
			b.paintRunnerMarkers(&p)
		}
	}
	roster, goals := b.splitRoster(&p, v.chrome.roster)
	b.paintCombatants(&p, roster)
	b.paintGoals(&p, goals)
	b.paintTurnReadout(&p, v.chrome.dashboard, readout)
	b.paintBattleButtons(&p, v.chrome.actions)
	return p.RGBA
}

func (b *board) paintTurnReadout(p *dashboardPainter, box image.Rectangle, readout battleReadout) {
	realmspaint.Panel(p.RGBA, box, p.u)
	inner := box.Inset(p.u(8))
	top, bottom := inner.Min.Y, inner.Max.Y
	statsWidth := inner.Dx() * 53 / 100
	stats := image.Rect(inner.Min.X, top, inner.Min.X+statsWidth, bottom)
	act, found := b.dataActor(b.data.Active)
	if found {
		nameWidth := stats.Dx() * 43 / 100
		name := image.Rect(stats.Min.X, top, stats.Min.X+nameWidth, bottom)
		nameBox := image.Rect(name.Min.X, top, name.Max.X-p.u(3), top+p.u(22))
		p.text(nameBox, act.Name, 17, true, battlePaper, false)
		attr := fmt.Sprintf("Defense %d", act.Defense)
		p.text(image.Rect(name.Min.X, nameBox.Max.Y, name.Max.X, bottom), attr, 12, false, battleMuted, false)
		mid := name.Max.X + (stats.Max.X-name.Max.X)/2
		ap := image.Rect(name.Max.X, top, mid-p.u(6), bottom)
		hp := image.Rect(mid, top, stats.Max.X-p.u(7), bottom)
		ink := battleGold
		if act.AP == 0 {
			ink = battleWound
		}
		p.gauge(ap, "AP", act.AP, act.MaxAP, ink, 26)
		p.gauge(hp, "HP", act.HP, act.MaxHP, battleJade, 23)
	}
	detail := image.Rect(stats.Max.X+p.u(7), top, inner.Max.X, bottom)
	if !found {
		detail.Min.X = inner.Min.X
	} else {
		rule := image.Rect(stats.Max.X, top+p.u(3), stats.Max.X+1, bottom-p.u(3))
		realmspaint.Fill(p.RGBA, rule, realmspaint.Brass)
	}
	line := detail.Dy() / 3
	p.text(image.Rect(detail.Min.X, top, detail.Max.X, top+line), b.focusText(), 13, true, battleGold, false)
	ink := battlePaper
	if b.status == noMoveAP {
		ink = battleWound
	}
	p.text(image.Rect(detail.Min.X, top+line, detail.Max.X, top+2*line), readout.message, 12, false, ink, false)
	p.text(image.Rect(detail.Min.X, top+2*line, detail.Max.X, bottom), "Arrows select · Enter acts or moves", 12, false, battleMuted, false)
}

func (p *dashboardPainter) gauge(box image.Rectangle, label string, current, limit int, ink color.Color, size int) {
	labelBox := image.Rect(box.Min.X, box.Min.Y, box.Max.X, box.Min.Y+p.u(15))
	p.text(labelBox, label, 12, true, battleMuted, false)
	value := image.Rect(box.Min.X, labelBox.Max.Y, box.Max.X, box.Max.Y-p.u(7))
	p.text(value, fmt.Sprintf("%d/%d", max(0, current), limit), size, true, ink, false)
	bar := image.Rect(box.Min.X, box.Max.Y-p.u(5), box.Max.X, box.Max.Y)
	realmspaint.Fill(p.RGBA, bar, battleWell)
	bar.Max.X = bar.Min.X + bar.Dx()*min(max(0, current), limit)/max(1, limit)
	realmspaint.Fill(p.RGBA, bar, ink)
}

func (b *board) dataActor(id string) (expedition.Actor, bool) {
	if n := slices.IndexFunc(b.data.Actors, func(a expedition.Actor) bool { return a.ID == id }); n >= 0 {
		return b.data.Actors[n], true
	}
	return expedition.Actor{}, false
}

func combatantStatus(a expedition.Actor) string {
	switch {
	case a.Crew == expedition.Safe:
		return "Safe"
	case a.Crew == expedition.Waiting && a.Condition() == expedition.Conscious:
		return "Waiting for an escort"
	case a.Crew == expedition.Escorting && a.Condition() == expedition.Conscious:
		return "Following"
	case a.Condition() == expedition.Dead || a.Destroyed:
		return "Defeated"
	case a.Escaped:
		return "Withdrawn"
	case a.Condition() != expedition.Conscious:
		return string(a.Condition())
	default:
		return fmt.Sprintf("HP %d/%d", a.HP, a.MaxHP)
	}
}

func (b *board) scrollCombatants(steps int) {
	next := min(max(0, len(b.data.Actors)-len(b.rosterRows)), max(0, b.rosterTop+steps))
	if next != b.rosterTop {
		b.rosterTop, b.statusDirty = next, true
	}
}

func (b *board) paintCombatants(p *dashboardPainter, box image.Rectangle) {
	realmspaint.Panel(p.RGBA, box, p.u)
	pane := box.Inset(p.u(9))
	title := image.Rect(pane.Min.X, pane.Min.Y, pane.Max.X, pane.Min.Y+p.u(24))
	p.text(title, "Combatants", 17, true, battleGold, false)
	rowHeight := p.u(34)
	top := title.Max.Y + p.u(3)
	capacity := max(1, (pane.Max.Y-top)/rowHeight)
	if len(b.data.Actors) > capacity {
		capacity = max(1, (pane.Max.Y-top-p.u(15))/rowHeight)
	}
	b.rosterTop = min(b.rosterTop, max(0, len(b.data.Actors)-capacity))
	end := min(len(b.data.Actors), b.rosterTop+capacity)
	b.rosterRows = b.rosterRows[:0]
	for i, actor := range b.data.Actors[b.rosterTop:end] {
		y := top + i*rowHeight
		row := image.Rect(pane.Min.X, y, pane.Max.X, y+rowHeight-p.u(2))
		b.paintCombatant(p, row, actor)
		at := actor.At
		if actor.Escaped || actor.Destroyed {
			at = expedition.Point{}
		}
		b.rosterRows = append(b.rosterRows, battleTarget{row, at})
	}
	if len(b.data.Actors) > capacity {
		footer := image.Rect(pane.Min.X, pane.Max.Y-p.u(15), pane.Max.X, pane.Max.Y)
		p.text(footer, fmt.Sprintf("%d–%d of %d   PgUp/PgDn", b.rosterTop+1, end, len(b.data.Actors)), 11, false, battleMuted, false)
	}
}

func (b *board) paintCombatant(p *dashboardPainter, row image.Rectangle, actor expedition.Actor) {
	active := actor.ID == b.data.Active
	boundary := realmspaint.Bronze
	ink := battlePaper
	if active || actor.At == b.focus {
		realmspaint.Fill(p.RGBA, row, battleFocus)
		boundary = realmspaint.Brass
	}
	if active {
		ink, boundary = battleGold, battleGold
	}
	realmspaint.Edge(p.RGBA, row, boundary)
	team := battleMuted
	switch actor.Team {
	case expedition.Party:
		team = battleJade
	case expedition.Foes:
		team = battleWound
	}
	realmspaint.Fill(p.RGBA, image.Rect(row.Min.X+1, row.Min.Y+p.u(4), row.Min.X+p.u(3), row.Max.Y-p.u(4)), team)
	portrait := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	b.assets.drawActor(portrait, image.Point{}, actor, nil, "")
	icon := image.Rect(row.Min.X+p.u(2), row.Min.Y+p.u(2), row.Min.X+p.u(30), row.Min.Y+p.u(30))
	imagescale.ApproxBiLinear.Scale(p.RGBA, icon, portrait, portrait.Bounds(), draw.Over, nil)
	left, right := icon.Max.X+p.u(3), row.Max.X-p.u(5)
	middle := row.Min.Y + row.Dy()/2
	name := actor.Name
	if letter, badge, ok := runnerMark(actor); ok {
		p.text(image.Rect(left, row.Min.Y, left+p.u(12), middle+1), letter, 11, true, badge, false)
		left += p.u(13)
	}
	p.text(image.Rect(left, row.Min.Y, right, middle+1), name, 13, true, ink, false)
	left = icon.Max.X + p.u(3)
	state := combatantStatus(actor)
	stateInk := battleMuted
	if state == "Defeated" {
		stateInk = battleWound
	}
	if order := slices.Index(b.data.Initiative, actor.ID); order >= 0 && actor.Condition() == expedition.Conscious {
		pos := fmt.Sprintf("#%d", order+1)
		p.text(image.Rect(right-p.u(18), middle, right, row.Max.Y), pos, 12, true, ink, true)
		right -= p.u(18)
	}
	p.text(image.Rect(left, middle, right, row.Max.Y), state, 12, false, stateInk, false)
}

func (b *board) paintBattleButtons(p *dashboardPainter, box image.Rectangle) {
	b.hitButtons = b.hitButtons[:0]
	middle := box.Min.Y + box.Dy()/2
	b.paintButtonRow(p, image.Rect(box.Min.X, box.Min.Y, box.Max.X, middle-p.u(2)),
		[]button{{'X', "X Attack"}, {'C', "C Cast"}, {'G', "G Guard"}, {'D', "D Defend"}, {'W', "W Wait"}})
	b.paintButtonRow(p, image.Rect(box.Min.X, middle+p.u(2), box.Max.X, box.Max.Y), b.buttons())
}

func (b *board) paintButtonRow(p *dashboardPainter, box image.Rectangle, buttons []button) {
	gap := p.u(3)
	width := box.Dx() - gap*(len(buttons)-1)
	face := p.typeface(12, true)
	weights := make([]int, len(buttons))
	sum := 0
	for i, button := range buttons {
		weights[i] = font.MeasureString(face, button.label).Ceil() + p.u(16)
		sum += weights[i]
	}
	x, carried := box.Min.X, 0
	for i, button := range buttons {
		carried += weights[i]
		right := box.Min.X + i*gap + width*carried/sum
		keyBox := image.Rect(x, box.Min.Y, right, box.Max.Y)
		realmspaint.Fill(p.RGBA, keyBox, battleWell)
		realmspaint.Edge(p.RGBA, keyBox, realmspaint.Brass)
		keyWidth := p.u(15)
		hotkey := string(rune(button.key))
		p.text(image.Rect(x+p.u(2), box.Min.Y, x+keyWidth, box.Max.Y), hotkey, 13, true, battleGold, true)
		p.text(image.Rect(x+keyWidth+p.u(1), box.Min.Y, right-p.u(3), box.Max.Y),
			strings.TrimSpace(strings.TrimPrefix(button.label, hotkey)), 12, true, battlePaper, false)
		b.hitButtons = append(b.hitButtons, battleControl{keyBox, button.key})
		x = right + gap
	}
}

func runnerMark(actor expedition.Actor) (label string, ink color.NRGBA, found bool) {
	switch actor.ID {
	case "brush-runner":
		return "B", runnerAmber, true
	case "ridge-runner":
		return "R", runnerSlate, true
	default:
		return "", color.NRGBA{}, false
	}
}

func (b *board) paintRunnerMarkers(p *dashboardPainter) {
	for _, actor := range b.data.Actors {
		cell := image.Pt(actor.At.X, actor.At.Y)
		if !cell.In(b.layout.camera) || actor.Destroyed || actor.Escaped {
			continue
		}
		tile := b.layout.tilePixels
		paintRunnerMark(p, b.layout.mapPixels.Min.Add(cell.Sub(b.layout.camera.Min).Mul(tile)), tile, actor)
	}
}

// paintRunnerMark labels a roadside runner in the top corner of its square,
// with a cross once it has fallen.
func paintRunnerMark(p *dashboardPainter, at image.Point, tile int, actor expedition.Actor) {
	mark, ink, ok := runnerMark(actor)
	if !ok {
		return
	}
	plate := image.Rect(at.X+1, at.Y+1, at.X+min(tile-1, p.u(13)), at.Y+min(tile-1, p.u(13)))
	if actor.Condition() == expedition.Dead {
		ink = battleDim
	}
	realmspaint.Fill(p.RGBA, plate, battleWell)
	realmspaint.Edge(p.RGBA, plate, ink)
	p.text(plate, mark, 10, true, ink, true)
	if actor.Condition() == expedition.Dead {
		cross := plate.Add(image.Pt(tile-plate.Dx()-2, 0))
		realmspaint.Fill(p.RGBA, cross, battleWell)
		p.text(cross, "×", 13, true, battleWound, true)
	}
}
