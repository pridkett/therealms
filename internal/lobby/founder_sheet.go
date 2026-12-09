package lobby

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/westgateui"
	imagescale "golang.org/x/image/draw"
)

var abilityNames = [...]string{"Strength", "Dexterity", "Constitution", "Intelligence", "Wisdom", "Charisma"}

const (
	scoreMinus door.Key = 0x1000
	scorePlus  door.Key = scoreMinus + 6
)

var (
	sheetPaper  = color.NRGBA{224, 208, 173, 255}
	sheetIvory  = color.NRGBA{246, 232, 199, 255}
	sheetShade  = color.NRGBA{218, 200, 165, 255}
	sheetBorder = color.NRGBA{161, 134, 91, 255}
	sheetInk    = color.NRGBA{46, 44, 40, 255}
	sheetAccent = color.NRGBA{129, 68, 48, 255}
)

func scoreFields(scores *founder.Scores) [6]*int {
	return [6]*int{&scores.Strength, &scores.Dexterity, &scores.Constitution, &scores.Intelligence, &scores.Wisdom, &scores.Charisma}
}

func canAdjustScore(value, delta, total int) bool {
	next := value + delta
	return next >= founder.MinScore && next <= founder.MaxScore && (delta < 0 || total+delta <= founder.ScoreBudget)
}

func sheetShortcut(key, focus door.Key) door.Key {
	if key == 'A' {
		return '1'
	}
	if focus >= '1' && focus <= '6' {
		i := focus - '1'
		switch key {
		case door.KeyLeft, '-':
			return scoreMinus + i
		case door.KeyRight, '+', '=':
			return scorePlus + i
		}
	}
	return 0
}

func (e *founderEditor) chooseDraft(draft founder.Draft, details founder.Sheet, items []screen.Item) (door.Key, error) {
	var portrait image.Image
	notice := e.message
	focus := e.draftFocus
	if focus == 0 || (focus == 'M' && !hasPreparation(draft.Class)) {
		focus = 'N'
	}
	key, focused, err := founderGraphicChoice(e.terminal, focus, func(size image.Point, focus door.Key) (founderFrame, error) {
		if portrait == nil {
			var err error
			portrait, err = sheetPortrait(draft)
			if err != nil {
				return founderFrame{}, err
			}
		}
		current := *e.state.Pending
		preview, err := current.Preview()
		if err != nil {
			return founderFrame{}, err
		}
		return paintCharacterSheet(size, current, preview, portrait, focus, notice), nil
	}, sheetShortcut, func(action, focus door.Key) (door.Key, bool, error) {
		var err error
		e.message = ""
		switch {
		case action >= '1' && action <= '6':
			return action, true, nil
		case action >= scoreMinus && action < scorePlus+6:
			err = e.adjustDraftAbility(*e.state.Pending, action)
			focus = e.draftFocus
		case action == 'R':
			err = e.rollDraftAbility()
		default:
			return focus, false, nil
		}
		notice = e.message
		return focus, e.state.Pending != nil, err
	})
	if errors.Is(err, screen.ErrUnavailable) {
		draft = *e.state.Pending
		details, err = draft.Preview()
		if err != nil {
			return 0, err
		}
		if ability := slices.IndexFunc(items, func(item screen.Item) bool { return item.Key == 'A' }); ability >= 0 {
			items[ability].Detail = fmt.Sprintf("%d of %d points allocated.", draft.Scores.Total(), founder.ScoreBudget)
		}
		index, err := e.choose("Edit hero", terminalText(draft.Name)+" / "+classLabel(draft.Class), sheetLines(details), items, 0)
		if err != nil || index < 0 {
			return 0, err
		}
		return door.Key(items[index].Key), nil
	}
	e.message, e.draftFocus = "", focused
	return key, err
}

func sheetPortrait(draft founder.Draft) (image.Image, error) {
	data, err := westgateui.DetailedFounderPortrait(draft.VisualIdentity())
	if err != nil {
		return nil, err
	}
	portrait, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return portrait, nil
}

// The battle preview includes a uniform staging border around the sprite.
func cropBattleIcon(portrait image.Image) image.Image {
	cropper, ok := portrait.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return portrait
	}
	bounds := portrait.Bounds()
	background := portrait.At(bounds.Min.X, bounds.Min.Y)
	var subject image.Rectangle
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if portrait.At(x, y) != background {
				subject = subject.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if subject.Empty() {
		return portrait
	}
	return cropper.SubImage(subject.Inset(-4).Intersect(bounds))
}

func paintCharacterSheet(size image.Point, draft founder.Draft, details founder.Sheet, portrait image.Image, focus door.Key, notice string) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	pad := p.u(19)
	body := image.Rect(pad, p.u(73), size.X-pad, size.Y-p.u(64))
	left := image.Rect(body.Min.X, body.Min.Y, body.Min.X+body.Dx()*42/100, body.Max.Y)
	right := image.Rect(left.Max.X+p.u(12), body.Min.Y, body.Max.X, body.Max.Y)
	name := draft.Name
	if name == "" {
		name = "Unnamed adventurer"
	}
	f := founderFrame{Image: p.NRGBA, text: []string{"Edit hero", draft.Name + " / " + classLabel(draft.Class)}}
	f.text = append(f.text, sheetLines(details)...)

	p.write(image.Rect(pad, p.u(8), body.Max.X, p.u(28)), "CHARACTER SHEET", 13, true, founderGold, false)
	rename := image.Rect(body.Max.X-p.u(101), p.u(27), body.Max.X, p.u(61))
	p.write(image.Rect(pad, p.u(28), rename.Min.X-p.u(8), p.u(67)), name, 35, true, founderPaper, false)
	p.sheetButton(&f, rename, 'N', focus, "Rename")

	p.paintSheetIdentity(&f, left, draft, details, portrait, focus)
	p.paintSheetAbilities(&f, right, draft, focus)

	footer := image.Rect(body.Min.X, body.Max.Y+p.u(9), body.Max.X, size.Y-p.u(19))
	weights := [...]int{30, 25, 22, 23}
	start := footer.Min.X
	for i, action := range []struct {
		key   door.Key
		label string
	}{{'R', "Roll dice"}, {'S', "Save hero"}, {'D', "Discard draft"}, {'B', "Keep draft"}} {
		stop := start + footer.Dx()*weights[i]/100
		button := image.Rect(start, footer.Min.Y, stop-p.u(4), footer.Max.Y)
		p.sheetButton(&f, button, action.key, focus, action.label)
		if action.key == 'R' {
			p.die(image.Pt(button.Max.X-p.u(38), button.Min.Y+p.u(9)), p.u(13), 4)
			p.die(image.Pt(button.Max.X-p.u(21), button.Min.Y+p.u(12)), p.u(13), 5)
		}
		start = stop
	}
	if notice == "" {
		notice = "Select an ability with 1–6. Use − / + or the left and right arrows to adjust."
	}
	p.write(image.Rect(pad, size.Y-p.u(17), body.Max.X, size.Y-p.u(2)), notice, 12, false, founderMuted, false)
	f.text = append(f.text, "[R] Roll dice   [S] Save hero   [D] Discard draft   [B] Keep draft", notice)
	return f
}

func (p *founderPainter) paintSheetIdentity(f *founderFrame, box image.Rectangle, draft founder.Draft, sheet founder.Sheet, portrait image.Image, focus door.Key) {
	p.panel(box, founderPanel, founderLine)
	in := box.Inset(p.u(7))
	upper := image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+in.Dy()*42/100)
	figure := image.Rect(upper.Min.X, upper.Min.Y, upper.Min.X+upper.Dx()*48/100, upper.Max.Y)
	edge := founderLine
	if focus == 'V' {
		edge = founderGold
	}
	p.panel(figure, color.NRGBA{22, 27, 35, 255}, edge)
	art := image.Rect(figure.Min.X+p.u(7), figure.Min.Y+p.u(4), figure.Max.X-p.u(7), figure.Max.Y-p.u(17))
	p.illustration(art, portrait, imagescale.ApproxBiLinear)
	p.write(image.Rect(figure.Min.X, figure.Max.Y-p.u(16), figure.Max.X, figure.Max.Y-p.u(2)), "V   PORTRAIT", 10, true, founderMuted, true)
	f.controls = append(f.controls, founderControl{figure, 'V', 'V'})
	f.order = append(f.order, 'V')

	stats := image.Rect(figure.Max.X+p.u(8), upper.Min.Y, upper.Max.X, upper.Max.Y)
	rows := [][2]string{{"HIT POINTS", fmt.Sprintf("%d / %d", sheet.HP, sheet.HitPoints)},
		{"DEFENSE", fmt.Sprint(sheet.Defense)}, {"ACTION POINTS", fmt.Sprint(sheet.ActionPoints)},
		{"WEAPON ATTACK", fmt.Sprintf("%+d · d%d%+d · %d AP", sheet.Aim, sheet.DamageSides, sheet.DamageBonus, sheet.StrikeAP)}}
	for i, stat := range rows {
		y := stats.Min.Y + stats.Dy()*i/len(rows)
		row := image.Rect(stats.Min.X, y, stats.Max.X, stats.Min.Y+stats.Dy()*(i+1)/len(rows)-p.u(3))
		p.fill(row, founderWell)
		p.write(image.Rect(row.Min.X+p.u(5), row.Min.Y+p.u(1), row.Max.X-p.u(4), row.Min.Y+row.Dy()*43/100), stat[0], 10, true, founderMuted, false)
		fontSize := 18
		if i == len(rows)-1 {
			fontSize = 13
		}
		p.write(image.Rect(row.Min.X+p.u(5), row.Min.Y+row.Dy()*40/100, row.Max.X-p.u(4), row.Max.Y), stat[1], fontSize, true, founderPaper, false)
	}

	kitLabel := draft.KitID
	for _, kit := range founder.Kits(draft.Class) {
		if kit.ID == draft.KitID {
			kitLabel = kit.Name
			break
		}
	}
	spells := fmt.Sprintf("%d prepared", len(draft.Prepared))
	if len(draft.Prepared) == 1 {
		spells = fmt.Sprintf("%s ×%d", titleWord(string(draft.Prepared[0].Spell)), draft.Prepared[0].Uses)
	}
	if !hasPreparation(draft.Class) {
		spells = "No spell slots"
	}
	cards := []struct {
		key          door.Key
		label, value string
		active       bool
	}{
		{'C', "CLASS", classLabel(draft.Class), true}, {'Y', "GENDER", draft.Gender.Label(), true},
		{'X', "ANCESTRY", draft.Ancestry.Label(), true}, {'G', "BACKGROUND", titleWord(string(draft.Background)) + " / " + titleWord(string(draft.BackgroundSkill)), true},
		{'K', "STARTING KIT", kitLabel, true}, {'M', "SPELLS", spells, hasPreparation(draft.Class)},
		{'H', "APPEARANCE", titleWord(draft.Appearance.Face) + " / " + titleWord(draft.Appearance.Palette), true}, {'I', "BATTLE ICON", "Preview in combat", true},
	}
	gridTop := upper.Max.Y + p.u(7)
	for i, item := range cards {
		x, y := i%2, i/2
		w, h := (in.Dx()-p.u(4))/2, (in.Max.Y-gridTop)/((len(cards)+1)/2)
		card := image.Rect(in.Min.X+x*(w+p.u(4)), gridTop+y*h, in.Min.X+x*(w+p.u(4))+w, gridTop+(y+1)*h-p.u(4))
		bg, edge, valueInk := founderWell, founderLine, founderPaper
		if item.key == focus {
			bg, edge = founderFocus, founderGold
		}
		if !item.active {
			valueInk = founderDim
		}
		p.panel(card, bg, edge)
		inside := card.Inset(p.u(5))
		p.write(image.Rect(inside.Min.X, inside.Min.Y, inside.Max.X, inside.Min.Y+p.u(10)), fmt.Sprintf("%c   %s", item.key, item.label), 10, true, founderMuted, false)
		p.write(image.Rect(inside.Min.X, inside.Min.Y+p.u(12), inside.Max.X, inside.Max.Y+p.u(2)), item.value, 13, true, valueInk, false)
		if item.active {
			f.controls = append(f.controls, founderControl{card, item.key, item.key})
			f.order = append(f.order, item.key)
		}
		f.text = append(f.text, fmt.Sprintf("[%c] %s   %s", item.key, item.label, item.value))
	}
}

func (p *founderPainter) paintSheetAbilities(f *founderFrame, box image.Rectangle, draft founder.Draft, focus door.Key) {
	p.panel(box, sheetPaper, sheetBorder)
	in := box.Inset(p.u(10))
	total := draft.Scores.Total()
	budget := fmt.Sprintf("%d / %d allocated", total, founder.ScoreBudget)
	if left := founder.ScoreBudget - total; left > 0 {
		budget = fmt.Sprintf("%d points left", left)
	} else if left < 0 {
		budget = fmt.Sprintf("%d over budget", -left)
	}
	p.write(image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(28)), "Ability scores", 23, true, sheetInk, false)
	p.write(image.Rect(in.Min.X+in.Dx()*55/100, in.Min.Y, in.Max.X, in.Min.Y+p.u(26)), budget, 13, true, sheetAccent, true)
	f.text = append(f.text, fmt.Sprintf("Ability scores   %d/%d points allocated", total, founder.ScoreBudget))
	listStart := in.Min.Y + p.u(35)
	step := (in.Max.Y - listStart) / len(abilityNames)
	for i, score := range scoreFields(&draft.Scores) {
		key := door.Key('1' + i)
		y := listStart + step*i
		row := image.Rect(in.Min.X, y, in.Max.X, y+step-p.u(3))
		bg, edge := sheetIvory, sheetShade
		if focus == key {
			edge = sheetAccent
		}
		p.panel(row, bg, edge)
		labelEnd := row.Min.X + row.Dx()*37/100
		p.write(image.Rect(row.Min.X+p.u(5), row.Min.Y, labelEnd, row.Max.Y), fmt.Sprintf("%d  %s", i+1, abilityNames[i]), 14, true, sheetInk, false)
		mod := image.Rect(row.Max.X-p.u(39), row.Min.Y, row.Max.X-p.u(3), row.Max.Y)
		p.write(mod, fmt.Sprintf("%+d", founder.AbilityModifier(*score)), 15, false, sheetAccent, true)
		control := row.Inset(p.u(4))
		control.Min.X = mod.Min.X - p.u(92)
		control.Max.X = mod.Min.X - p.u(2)
		minus := image.Rect(control.Min.X, control.Min.Y, control.Min.X+p.u(25), control.Max.Y)
		plus := image.Rect(control.Max.X-p.u(25), control.Min.Y, control.Max.X, control.Max.Y)
		p.write(image.Rect(minus.Max.X, row.Min.Y, plus.Min.X, row.Max.Y), fmt.Sprint(*score), 22, true, sheetInk, true)
		p.abilityButton(f, minus, key, scoreMinus+door.Key(i), "−", canAdjustScore(*score, -1, total))
		p.abilityButton(f, plus, key, scorePlus+door.Key(i), "+", canAdjustScore(*score, 1, total))
		sliderBox := image.Rect(labelEnd+p.u(1), row.Min.Y+row.Dy()/3, control.Min.X-p.u(4), row.Max.Y-row.Dy()/3)
		screen.NewSlider(sliderBox, founder.MinScore, founder.MaxScore, *score).
			WithLimit(min(founder.MaxScore, *score+max(0, founder.ScoreBudget-total))).
			Paint(p.NRGBA, screen.SliderStyle{Track: sheetShade, Available: sheetBorder, Fill: sheetBorder, Thumb: sheetAccent, Limit: sheetAccent})
		f.controls = append(f.controls, founderControl{row, key, key})
		f.order = append(f.order, key)
		f.text = append(f.text, fmt.Sprintf("%s %d (%+d)", abilityNames[i], *score, founder.AbilityModifier(*score)))
	}
}

func (p *founderPainter) abilityButton(f *founderFrame, box image.Rectangle, focus, action door.Key, label string, enabled bool) {
	fill, ink := sheetShade, sheetBorder
	if enabled {
		fill, ink = sheetPaper, sheetAccent
		f.controls = append(f.controls, founderControl{box, focus, action})
	}
	p.panel(box, fill, sheetBorder)
	p.write(box, label, 19, true, ink, true)
}

func (p *founderPainter) sheetButton(f *founderFrame, box image.Rectangle, key, focus door.Key, label string) {
	bg, edge, ink := founderPanel, founderLine, founderPaper
	if key == 'S' {
		bg, edge, ink = founderGold, founderGold, founderInk
	}
	if focus == key {
		edge = founderGold
		if key == 'S' {
			edge = founderPaper
		} else {
			bg = founderFocus
		}
	}
	p.panel(box, bg, edge)
	p.write(image.Rect(box.Min.X+p.u(9), box.Min.Y, box.Max.X-p.u(5), box.Max.Y), fmt.Sprintf("%c   %s", key, label), 14, true, ink, false)
	f.controls = append(f.controls, founderControl{box, key, key})
	if !slices.Contains(f.order, key) {
		f.order = append(f.order, key)
	}
}

func (p *founderPainter) die(origin image.Point, size, pips int) {
	p.panel(image.Rectangle{Min: origin, Max: origin.Add(image.Pt(size, size))}, founderGold, sheetAccent)
	step, radius := size/4, max(1, size/9)
	positions := []image.Point{{X: step, Y: step}, {X: size - step, Y: step}, {X: step, Y: size - step}, {X: size - step, Y: size - step}}
	if pips == 5 {
		positions = append(positions, image.Pt(size/2, size/2))
	}
	for _, at := range positions {
		pt := origin.Add(at)
		p.fill(image.Rect(pt.X-radius, pt.Y-radius, pt.X+radius+1, pt.Y+radius+1), sheetAccent)
	}
}
