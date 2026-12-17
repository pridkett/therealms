package lobby

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

// A dashboard lives for one status snapshot. Only the controls change
// while browsing, so keep the painted status cards and landscape.
type operatorDashboard struct {
	status    world.OperatorStatus
	realmName string
	items     []screen.Item
	feedback  operatorFeedback
	base      *image.NRGBA
	area      image.Rectangle
}

func (d *operatorDashboard) paint(pane *actionPane, size, cells image.Point, focus door.Key) founderFrame {
	if d.base == nil || d.base.Bounds().Size() != size {
		d.base, d.area = operatorBackground(size, d.status, d.realmName, d.feedback)
	}
	p := newFounderPainter(size)
	defer p.close()
	copy(p.Pix, d.base.Pix)
	frame := founderFrame{Image: p.NRGBA, text: operatorDashboardLines(d.status, d.realmName, d.items, d.feedback)}
	pane.paint(p, &frame, cells, d.area, d.items, focus)
	return frame
}

func operatorBackground(size image.Point, status world.OperatorStatus, realmName string, feedback operatorFeedback) (*image.NRGBA, image.Rectangle) {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	pad := p.u(24)
	left, right := pad, size.X-pad
	p.write(image.Rect(left, p.u(13), right, p.u(51)), "The Realms Administration", 30, true, founderPaper, false)
	realmRight := right
	if status.Calendar.BoardDay != "" {
		realmRight = right - p.u(190)
		p.write(image.Rect(realmRight, p.u(52), right, p.u(73)),
			"Board day · "+status.Calendar.BoardDay, 15, false, founderMuted, false)
	}

	paintFounderRule(p, left, right, p.u(81))
	bodyY, bottom := p.u(95), size.Y-p.u(42)
	split := left + (right-left)*42/100
	body := image.Rect(split+p.u(15), bodyY, right, bottom)
	p.write(image.Rect(left, p.u(52), realmRight-p.u(6), p.u(73)), "Realm · "+realmName, 17, true, founderGold, false)
	paintOperatorOverview(p, body, status)
	footer := image.Rect(left, bottom+p.u(5), right, size.Y-p.u(9))
	if feedback.text != "" {
		p.panel(footer, founderWell, founderBrass)
		ink := color.NRGBA{149, 220, 191, 255}
		if feedback.failed {
			ink = color.NRGBA{251, 172, 157, 255}
		}
		p.write(footer.Inset(p.u(6)), adventureLabel(feedback.text), 14, true, ink, false)
	} else {
		p.write(footer, "Arrows to browse  ·  Enter or click to open  ·  Esc to go back", 13, false, founderMuted, false)
	}
	return p.NRGBA, image.Rect(left, bodyY, split, bottom)
}

func paintOperatorAction(p *founderPainter, box image.Rectangle, item screen.Item, selected bool) {
	paper, border, ink := founderPanel, founderLine, founderPaper
	if selected {
		paper, border, ink = founderFocus, founderGold, founderGold
	}
	p.panel(box, paper, border)
	badgeInset := min(p.u(6), max(p.u(1), (box.Dy()-p.u(18))/2))
	badge := image.Rect(box.Min.X+p.u(6), box.Min.Y+badgeInset, box.Min.X+p.u(30), box.Max.Y-badgeInset)
	p.panel(badge, founderWell, border)
	p.write(badge, string(item.Key), 14, true, ink, true)
	label := image.Rect(badge.Max.X+p.u(8), box.Min.Y, box.Max.X-p.u(7), box.Max.Y)
	labelText := item.Label
	if labelText == rulerLimitTitle {
		labelText = "Rulers per BBS user"
	}
	p.write(label, labelText, 16, true, ink, false)
}

func paintOperatorOverview(p *founderPainter, body image.Rectangle, status world.OperatorStatus) {
	paintFounderPanel(p, body)
	in := body.Inset(p.u(12))
	today := color.NRGBA{132, 214, 198, 255}
	warn := color.NRGBA{241, 178, 115, 255}
	mail, mailInk := "Sender needs attention", warn
	switch status.Mail.Binding.State {
	case doormail.Ready:
		mail, mailInk = "Afterbaud delivery ready", today
	case doormail.Disabled:
		mail, mailInk = "Afterbaud delivery disabled", founderMuted
	}
	active := status.MovementRules
	type overviewTile struct {
		label, value, detail string
		accent               color.NRGBA
	}
	tiles := []overviewTile{
		{"Active movement", fmt.Sprintf("%d units per day", active.Allowance()), fmt.Sprintf("%d maximum per overland step", active.UnitsPerHex), today},
		{"Rulers per BBS user", operatorRulerLimit(status.DefaultRulerLimit), fmt.Sprintf("%d account overrides", status.RulerOverrides), founderGold},
		{"BBS mail", mail, fmt.Sprintf("%d pending copies · %d failed", status.Mail.Pending, status.Mail.Failed), mailInk},
	}
	if next := status.NextMovementRules; next != nil {
		scheduled := overviewTile{
			"Scheduled movement", fmt.Sprintf("%d units per day · %d max", next.Allowance(), next.UnitsPerHex),
			"Starts on board day " + next.EffectiveOn, founderGold,
		}
		tiles = slices.Insert(tiles, 1, scheduled)
	}
	gap := p.u(5)
	height := (in.Dy() - (len(tiles)-1)*gap) / len(tiles)
	for i, tile := range tiles {
		y := in.Min.Y + i*(height+gap)
		card := image.Rect(in.Min.X, y, in.Max.X, y+height)
		p.panel(card, founderWell, founderLine)
		p.fill(image.Rect(card.Min.X, card.Min.Y+p.u(4), card.Min.X+p.u(3), card.Max.Y-p.u(4)), tile.accent)
		inner := image.Rect(card.Min.X+p.u(11), card.Min.Y, card.Max.X-p.u(7), card.Max.Y)
		third := inner.Dy() / 3
		p.write(image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+third), tile.label, 13, true, tile.accent, false)
		p.write(image.Rect(inner.Min.X, inner.Min.Y+third, inner.Max.X, inner.Min.Y+2*third), tile.value, 19, true, founderPaper, false)
		p.write(image.Rect(inner.Min.X, inner.Min.Y+2*third, inner.Max.X, inner.Max.Y), tile.detail, 13, false, founderMuted, false)
	}
}

func operatorDashboardLines(status world.OperatorStatus, realmName string, items []screen.Item, feedback operatorFeedback) []string {
	lines := []string{
		"The Realms Administration",
		"Realm · " + realmName,
		"Active movement " + describeMovement(status.MovementRules),
	}
	if status.Calendar.BoardDay != "" {
		lines = append(lines, "Board day "+status.Calendar.BoardDay)
	}
	if next := status.NextMovementRules; next != nil {
		lines = append(lines, "Scheduled movement for board day "+next.EffectiveOn+" · "+describeMovement(*next))
	}
	if at := nextOperatorReset(status.Calendar); !at.IsZero() {
		if zone, err := time.LoadLocation(status.Calendar.BoardZone); err == nil {
			at = at.In(zone)
		}
		lines = append(lines, "Next board reset "+at.Format("2006-01-02 15:04 MST"))
	}
	lines = append(lines, "Rulers per BBS user "+operatorRulerLimit(status.DefaultRulerLimit))
	if feedback.text != "" {
		lines = append(lines, adventureLabel(feedback.text))
	}
	for _, item := range items {
		lines = append(lines, fmt.Sprintf("[%c] %s", item.Key, item.Label))
	}
	return lines
}
