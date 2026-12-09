package lobby

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
	"golang.org/x/image/font"
)

var (
	operatorJade = color.NRGBA{141, 206, 184, 255}
	operatorRose = color.NRGBA{240, 157, 136, 255}
)

func showWorldStatus(session *door.Session, status world.OperatorStatus, realmName string) error {
	if realmName == "" {
		realmName = status.WorldID
	}
	for {
		action, _, err := founderGraphicChoice(session, 'B', func(size image.Point, focus door.Key) (founderFrame, error) {
			return paintWorldStatus(size, focus, status, realmName), nil
		}, nil, nil)
		if errors.Is(err, screen.ErrUnavailable) {
			return screen.InfoTheme(menuPort{session}, session.GetKey, "World status", append([]string{realmName}, worldStatusDetails(status)...), screen.Amber)
		}
		if err != nil || action != 'D' {
			return err
		}
		if err := showOperatorDetails(session, "World status details", realmName, "Back to world status", worldStatusDetails(status)); err != nil {
			return err
		}
	}
}

func worldStatusDetails(status world.OperatorStatus) []string {
	calendar := status.Calendar
	lines := []string{
		fmt.Sprintf("Board day %s. Reset %s (%s).", calendar.BoardDay, calendar.BoardReset, calendar.BoardZone),
		"Last rollover " + adminTime(calendar.LastRollover),
		"Next board reset " + adminTime(nextOperatorReset(calendar)),
		"Campaign clock " + adminTime(calendar.CampaignTime),
		"Current movement " + describeMovement(status.MovementRules),
	}
	if next := status.NextMovementRules; next != nil {
		lines = append(lines, "Movement from board day "+next.EffectiveOn+" will grant "+describeMovement(*next))
	}
	lines = append(lines,
		fmt.Sprintf("Rulers per BBS user %s (%d account overrides)", operatorRulerLimit(status.DefaultRulerLimit), status.RulerOverrides),
		fmt.Sprintf("Campaign effects %d pending, %d overdue", status.PendingCampaign, status.OverdueCampaign))
	if status.NextCampaign != nil {
		lines = append(lines, "Next campaign effect "+adminTime(*status.NextCampaign))
	}
	lines = append(lines, fmt.Sprintf("Active controllers %d", len(status.Controllers)))
	for _, controller := range status.Controllers {
		lines = append(lines, fmt.Sprintf("%s, board day %s, since %s", terminalText(controller.RulerName),
			controller.BoardDay, adminTime(controller.StartedAt)))
	}
	for _, pack := range status.ContentPacks {
		if pack.Error != "" {
			lines = append(lines, "Content error "+terminalText(pack.Error))
		} else {
			lines = append(lines, fmt.Sprintf("Content pack %s %s (rules %s)", pack.Namespace, pack.Version, pack.Rules))
		}
	}
	return lines
}

func paintWorldStatus(size image.Point, focus door.Key, status world.OperatorStatus, realmName string) founderFrame {
	p, main, footer := newOperatorDashboard(size, "World status", realmName)
	defer p.close()
	frame := founderFrame{Image: p.NRGBA, text: append([]string{"World status", realmName}, worldStatusDetails(status)...)}
	gap := p.u(10)
	x, y := main.Min.X+main.Dx()/2, main.Min.Y+main.Dy()*55/100
	calendar := operatorCard(p, image.Rect(main.Min.X, main.Min.Y, x-gap/2, y-gap/2), "Board calendar", founderGold)
	movement := operatorCard(p, image.Rect(x+gap/2, main.Min.Y, main.Max.X, y-gap/2), "Overland movement", operatorJade)
	campaign := operatorCard(p, image.Rect(main.Min.X, y+gap/2, x-gap/2, main.Max.Y), "Campaign effects", founderGold)
	players := operatorCard(p, image.Rect(x+gap/2, y+gap/2, main.Max.X, main.Max.Y), "Players and rulers", founderGold)

	p.write(operatorLine(p, calendar, 0, 30), status.Calendar.BoardDay, 27, true, founderPaper, false)
	p.write(operatorLine(p, calendar, 32, 21), "Next board reset "+adminTime(nextOperatorReset(status.Calendar)), 15, false, founderMuted, false)
	if day := status.Calendar.NextRollover.Sub(status.Calendar.LastRollover); day > 0 {
		elapsed := status.Calendar.CampaignTime.Sub(status.Calendar.LastRollover)
		fraction := float64(elapsed) / float64(day)
		operatorMeter(p, operatorLine(p, calendar, 57, 8), fraction, founderGold)
		p.write(operatorLine(p, calendar, 68, 15), "Progress through the board day", 12, false, founderMuted, false)
	}

	current := status.MovementRules.Allowance()
	if next := status.NextMovementRules; next != nil {
		largest := max(1, current, next.Allowance())
		p.write(operatorLine(p, movement, 0, 20), fmt.Sprintf("Active  %d units/day · %d max per step", current, status.MovementRules.UnitsPerHex), 15, true, operatorJade, false)
		operatorMeter(p, operatorLine(p, movement, 24, 7), float64(current)/float64(largest), operatorJade)
		p.write(operatorLine(p, movement, 37, 18), fmt.Sprintf("Scheduled  %d units/day · %d max per step", next.Allowance(), next.UnitsPerHex), 15, true, founderGold, false)
		operatorMeter(p, operatorLine(p, movement, 59, 7), float64(next.Allowance())/float64(largest), founderGold)
		p.write(operatorLine(p, movement, 70, 16), "Starts on board day "+next.EffectiveOn, 13, false, founderMuted, false)
	} else {
		p.write(operatorLine(p, movement, 0, 33), fmt.Sprintf("%d units per day", current), 26, true, founderPaper, false)
		p.write(operatorLine(p, movement, 33, 22), fmt.Sprintf("Maximum %d units per step", status.MovementRules.UnitsPerHex), 15, false, founderMuted, false)
	}

	attention := operatorJade
	if status.OverdueCampaign > 0 {
		attention = operatorRose
	}
	operatorCounters(p, campaign, fmt.Sprintf("%d pending", status.PendingCampaign), fmt.Sprintf("%d overdue", status.OverdueCampaign), attention)
	if status.NextCampaign != nil {
		p.write(operatorLine(p, campaign, 36, 18), "Next effect "+adminTime(*status.NextCampaign), 14, false, founderMuted, false)
	}

	paintOperatorMetrics(p, players, strconv.Itoa(len(status.Controllers)), operatorRulerLimit(status.DefaultRulerLimit), status.RulerOverrides)
	paintOperatorActions(p, footer, &frame, focus, []screen.Item{
		{Key: 'D', Label: "View details"}, {Key: 'B', Label: "Back to Administration"},
	})
	return frame
}

func nextOperatorReset(calendar world.Calendar) time.Time {
	if !calendar.NextWallRollover.IsZero() {
		return calendar.NextWallRollover
	}
	return calendar.NextRollover
}

func newOperatorDashboard(size image.Point, title, subtitle string) (*founderPainter, image.Rectangle, image.Rectangle) {
	p := newFounderPainter(size)
	paintFounderBackdrop(p)
	width := min(size.X-p.u(40), p.u(1040))
	left, right := (size.X-width)/2, (size.X+width)/2
	p.write(image.Rect(left, p.u(14), right, p.u(52)), title, 32, true, founderPaper, false)
	p.write(image.Rect(left, p.u(55), right, p.u(74)), adventureLabel(subtitle), 16, false, founderGold, false)
	paintFounderRule(p, left, right, p.u(83))
	main := image.Rect(left, p.u(95), right, size.Y-p.u(66))
	footer := image.Rect(left, size.Y-p.u(54), right, size.Y-p.u(18))
	return p, main, footer
}

func operatorCard(p *founderPainter, bounds image.Rectangle, title string, accent color.Color) image.Rectangle {
	paintFounderPanel(p, bounds)
	inside := bounds.Inset(p.u(12))
	paintFounderDiamond(p, image.Pt(inside.Min.X+p.u(4), inside.Min.Y+p.u(10)), p.u(4), accent)
	p.write(operatorLine(p, image.Rect(inside.Min.X+p.u(15), inside.Min.Y, inside.Max.X, inside.Max.Y), 0, 20), title, 16, true, accent, false)
	inside.Min.Y += p.u(26)
	return inside
}

func operatorLine(p *founderPainter, box image.Rectangle, offset, height int) image.Rectangle {
	y := box.Min.Y
	if offset > 0 {
		y += p.u(offset)
	}
	return image.Rect(box.Min.X, y, box.Max.X, y+p.u(height)).Intersect(box)
}

func operatorMeter(p *founderPainter, box image.Rectangle, fraction float64, tint color.Color) {
	p.panel(box, founderWell, founderLine)
	track := box.Inset(p.u(1))
	track.Max.X = track.Min.X + int(float64(track.Dx())*min(1, max(0, fraction)))
	p.fill(track, tint)
}

func operatorCounters(p *founderPainter, box image.Rectangle, value, other string, accent color.Color) {
	box = operatorLine(p, box, 0, 31)
	split := box.Min.X + box.Dx()*55/100
	p.write(image.Rect(box.Min.X, box.Min.Y, split-p.u(5), box.Max.Y), value, 19, true, founderPaper, false)
	p.fill(image.Rect(split, box.Min.Y+p.u(4), split+p.u(1), box.Max.Y-p.u(4)), founderBrass)
	p.write(image.Rect(split+p.u(8), box.Min.Y, box.Max.X, box.Max.Y), other, 18, true, accent, false)
}

func paintOperatorMetrics(p *founderPainter, box image.Rectangle, controllers, limit string, overrides int64) {
	split := box.Min.X + box.Dx()*43/100
	p.fill(image.Rect(split, box.Min.Y+p.u(3), split+p.u(1), box.Min.Y+p.u(38)), founderBrass)
	left := image.Rect(box.Min.X, box.Min.Y, split-p.u(6), box.Max.Y)
	right := image.Rect(split+p.u(8), box.Min.Y, box.Max.X, box.Max.Y)
	p.write(operatorLine(p, left, 0, 16), "Active controllers", 13, false, founderMuted, false)
	p.write(operatorLine(p, right, 0, 16), "Ruler limit per BBS user", 13, false, founderMuted, false)
	p.write(operatorLine(p, left, 16, 24), controllers, 20, true, founderPaper, false)
	size := 20
	for size > 11 && font.MeasureString(p.face(size, true), limit).Ceil() > right.Dx() {
		size--
	}
	p.write(operatorLine(p, right, 16, 24), limit, size, true, founderGold, false)
	p.write(operatorLine(p, right, 41, 17), fmt.Sprintf("%d account overrides", overrides), 13, false, founderMuted, false)
}

func showOperatorDetails(session *door.Session, title, realmName, back string, notes []string) error {
	page, pages := 0, 0
	_, _, err := founderGraphicChoice(session, 'B', func(size image.Point, focus door.Key) (founderFrame, error) {
		p, main, footer := newOperatorDashboard(size, title, realmName)
		defer p.close()
		paintFounderPanel(p, main)
		body := main.Inset(p.u(14))
		lines := wrapAdventureNotes(p, notes, body.Dx())
		row := p.u(21)
		capacity := max(1, body.Dy()/row)
		pages = max(1, (len(lines)+capacity-1)/capacity)
		page = min(page, pages-1)
		frame := founderFrame{Image: p.NRGBA, text: []string{title, realmName}}
		for i, line := range lines[page*capacity : min(len(lines), (page+1)*capacity)] {
			y := body.Min.Y + i*row
			p.write(image.Rect(body.Min.X, y, body.Max.X, y+row), line, 15, false, founderPaper, false)
			frame.text = append(frame.text, line)
		}
		var actions []screen.Item
		if page > 0 {
			actions = append(actions, screen.Item{Key: 'P', Label: "Previous page"})
		}
		if page+1 < pages {
			actions = append(actions, screen.Item{Key: 'N', Label: "Next page"})
		}
		if pages > 1 {
			p.write(footer, fmt.Sprintf("Page %d of %d", page+1, pages), 13, false, founderMuted, false)
			footer.Min.X += p.u(92)
		}
		paintOperatorActions(p, footer, &frame, focus, append(actions, screen.Item{Key: 'B', Label: back}))
		return frame, nil
	}, func(key, _ door.Key) door.Key {
		switch {
		case key == door.KeyPgUp && page > 0:
			return 'P'
		case key == door.KeyPgDn && page+1 < pages:
			return 'N'
		default:
			return 0
		}
	}, func(action, _ door.Key) (door.Key, bool, error) {
		switch action {
		case 'P':
			page = max(0, page-1)
		case 'N':
			page = min(pages-1, page+1)
		default:
			return 'B', false, nil
		}
		return 'B', true, nil
	})
	if errors.Is(err, screen.ErrUnavailable) {
		return screen.InfoTheme(menuPort{session}, session.GetKey, title, notes, screen.Amber)
	}
	return err
}

func paintOperatorActions(p *founderPainter, box image.Rectangle, frame *founderFrame, focus door.Key, items []screen.Item) {
	gap := p.u(9)
	width := min(p.u(220), (box.Dx()-(len(items)-1)*gap)/len(items))
	left := box.Max.X - len(items)*width - (len(items)-1)*gap
	for _, item := range items {
		bounds := image.Rect(left, box.Min.Y, left+width, box.Max.Y)
		key := door.Key(item.Key)
		paintAdventureMenuRow(p, bounds, item, key == focus)
		frame.controls = append(frame.controls, founderControl{box: bounds, focus: key, action: key})
		frame.order = append(frame.order, key)
		frame.text = append(frame.text, item.Label)
		left += width + gap
	}
}
