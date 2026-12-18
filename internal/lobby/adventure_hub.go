package lobby

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

var adventureGroups = [...]struct {
	label string
	keys  string
}{
	{"Adventures", "WEKTORC"},
	{"Company", "PQYHDZ"},
	{"Realm", "INJFUMV"},
}

type adventureHub struct {
	ruler, boardDay, notice string
	remaining               int
	company                 world.FounderState
	position                world.TravelView
	items                   []screen.Item
}

func adventureHubItems(scene world.WestgateScene, companyReady bool) []screen.Item {
	westgate := "Westgate Pump House"
	switch {
	case scene.Result != nil:
		westgate = "Westgate expedition report"
	case scene.Revision > 0:
		westgate = "Resume Westgate Pump House"
	}
	party := "Party"
	if !companyReady {
		party = "Continue founding"
	}
	return []screen.Item{
		{Key: 'W', Label: westgate},
		{Key: 'E', Label: "Drowned Orchard"},
		{Key: 'K', Label: "Encounter sites"},
		{Key: 'T', Label: "Overland map"},
		{Key: 'O', Label: "Mission board"},
		{Key: 'R', Label: "Camp"},
		{Key: 'C', Label: "Westgate records"},
		{Key: 'M', Label: "Messages"},
		{Key: 'U', Label: "Contacts"},
		{Key: 'V', Label: "People of the March"},
		{Key: 'J', Label: "Expedition rendezvous"},
		{Key: 'D', Label: "Relief commander"},
		{Key: 'F', Label: "Duels"},
		{Key: 'Y', Label: "Home temple"},
		{Key: 'H', Label: "Recruitment"},
		{Key: 'N', Label: "Town governor"},
		{Key: 'P', Label: party},
		{Key: 'Q', Label: "Company equipment"},
		{Key: 'Z', Label: "Court and reserves", Disabled: !companyReady},
		{Key: 'B', Label: "Back to your rulers"},
	}
}

func chooseAdventureHub(terminal *door.Session, hub adventureHub, start door.Key) (int, door.Key, error) {
	active := adventureGroupFor(start)
	shown := start
	if hub.index(start) < 0 {
		shown = hub.firstIn(active)
	}
	key, _, err := founderGraphicChoice(menuDisplay{Session: terminal}, shown, func(size image.Point, focus door.Key) (founderFrame, error) {
		if hub.index(focus) >= 0 && focus != 'B' && focus != '!' {
			shown = focus
		}
		return paintAdventureHub(size, hub, active, shown, focus), nil
	}, func(key, focus door.Key) door.Key {
		if hub.index(key) >= 0 || key >= '1' && key < door.Key('1'+len(adventureGroups)) {
			return key
		}
		return 0
	}, func(action, focus door.Key) (door.Key, bool, error) {
		if action < '1' || action >= door.Key('1'+len(adventureGroups)) {
			return focus, false, nil
		}
		active = int(action - '1')
		shown = hub.firstIn(active)
		return shown, true, nil
	})
	if errors.Is(err, screen.ErrUnavailable) {
		info := []string{hub.movement()}
		info = append(info, hub.positionLabels()...)
		if hub.notice != "" {
			info = append(info, hub.notice)
		}
		items := slices.Clone(hub.items)
		for i, item := range items {
			if item.Key != 'B' {
				items[i].Detail = adventureDescription(item, hub.company.Confirmed)
			}
		}
		index, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: hub.ruler, Subtitle: "Board day " + hub.boardDay,
			Info: info, Theme: screen.Amber, Items: items, Default: hub.index(start),
		})
		return index, shown, err
	}
	return hub.index(key), shown, err
}

func adventureGroupFor(key door.Key) int {
	for i, group := range adventureGroups {
		if strings.ContainsRune(group.keys, rune(key)) {
			return i
		}
	}
	return 0
}

func (hub adventureHub) index(key door.Key) int {
	return slices.IndexFunc(hub.items, func(item screen.Item) bool {
		return door.Key(item.Key) == key && !item.Disabled
	})
}

func (hub adventureHub) firstIn(group int) door.Key {
	for _, key := range adventureGroups[group].keys {
		if hub.index(door.Key(key)) >= 0 {
			return door.Key(key)
		}
	}
	return 'B'
}

func (hub adventureHub) movement() string {
	return fmt.Sprintf("Movement remaining: %d", hub.remaining)
}

func (hub adventureHub) companyStatus() string {
	if !hub.company.Confirmed {
		return "Company not yet founded"
	}
	heroes := len(hub.company.Heroes)
	ready := 0
	for _, hero := range hub.company.Heroes {
		if hero.HP > 0 && !hero.Destroyed {
			ready++
		}
	}
	return fmt.Sprintf("%d of %d adventurers conscious", ready, heroes)
}

func (hub adventureHub) positionLabels() []string {
	var labels []string
	if here := partyLocationLabel(hub.position.Location); here != "" {
		if hub.position.Location.Interior == "" {
			here = "Party at " + here
		}
		labels = append(labels, here)
	}
	if home := hub.position.Home; home != nil {
		caption := "Home seat · "
		if home.Relation != world.SettlementControlled {
			caption = "Former seat · "
		}
		labels = append(labels, caption+adventureLabel(home.Name))
	}
	return labels
}

func paintAdventureHub(size image.Point, hub adventureHub, active int, shown, focus door.Key) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	pad, gap := p.u(24), p.u(12)
	left, right := pad, size.X-pad
	top := p.u(13)
	p.write(image.Rect(left, top, right, top+p.u(19)), "Adventure hub", 13, true, founderGold, false)
	headerSplit := left + (right-left)*56/100
	p.write(image.Rect(left, top+p.u(17), headerSplit-gap, top+p.u(51)), hub.ruler, 34, true, founderPaper, false)
	labels := hub.positionLabels()
	if len(labels) > 0 {
		p.write(image.Rect(left, top+p.u(53), headerSplit-gap, top+p.u(72)), labels[0], 16, true, founderGold, false)
	}
	caption := hub.companyStatus()
	if len(labels) > 1 {
		caption = labels[1] + "   ·   " + caption
	}
	p.write(image.Rect(left, top+p.u(76), right, top+p.u(92)), caption, 13, false, founderMuted, false)
	status := image.Rect(headerSplit, top+p.u(6), right, top+p.u(62))
	paintAdventureStatus(p, status, hub)
	ruleY := top + p.u(97)
	paintFounderRule(p, left, right, ruleY)
	tabsTop := ruleY + gap
	if hub.notice != "" {
		notice := image.Rect(left, tabsTop, right, tabsTop+p.u(40))
		p.panel(notice, founderWell, founderBrass)
		p.paragraph(notice.Inset(p.u(3)), hub.notice, 13, founderGold)
		tabsTop = notice.Max.Y + p.u(6)
	}
	tabBottom := tabsTop + p.u(35)
	footerTop := size.Y - p.u(51)
	foot := image.Rect(left, footerTop+gap/2, right, size.Y-p.u(12))
	listWidth := (right - left) * 41 / 100
	list := image.Rect(left, tabBottom+gap, left+listWidth, footerTop)
	preview := image.Rect(list.Max.X+gap, list.Min.Y, right, footerTop)
	frame := founderFrame{Image: p.NRGBA, text: hub.projection(active, shown)}

	for i, group := range adventureGroups {
		key := door.Key('1' + i)
		x0 := left + i*(right-left)/len(adventureGroups)
		x1 := left + (i+1)*(right-left)/len(adventureGroups)
		if i+1 < len(adventureGroups) {
			x1 -= gap / 2
		}
		box := image.Rect(x0, tabsTop, x1, tabBottom)
		paintAdventureChoice(p, box, key, group.label, "", active == i || focus == key, false)
		frame.controls = append(frame.controls, founderControl{box, key, key})
		frame.order = append(frame.order, key)
	}
	paintAdventureDestinations(p, &frame, list, hub, active, focus)
	paintAdventurePreview(p, preview, hub, shown)
	back := image.Rect(foot.Min.X, foot.Min.Y, list.Max.X, foot.Max.Y)
	paintAdventureChoice(p, back, 'B', "Back to your rulers", "", focus == 'B', false)
	frame.controls = append(frame.controls, founderControl{back, 'B', 'B'})
	frame.order = append(frame.order, 'B')
	rightFoot := image.Rect(preview.Min.X, foot.Min.Y, foot.Max.X, foot.Max.Y)
	if i := hub.index('!'); i >= 0 {
		paintAdventureChoice(p, rightFoot, '!', hub.items[i].Label, "", focus == '!', false)
		frame.controls = append(frame.controls, founderControl{rightFoot, '!', '!'})
		frame.order = append(frame.order, '!')
	} else {
		p.write(rightFoot, "Hover or use arrows to preview   ·   Enter or click to open", 13, false, founderMuted, false)
	}
	return frame
}

func paintAdventureStatus(p *founderPainter, box image.Rectangle, hub adventureHub) {
	p.panel(box, founderWell, founderBrass)
	rows := box.Inset(p.u(7))
	p.write(image.Rect(rows.Min.X, rows.Min.Y, rows.Max.X, rows.Min.Y+p.u(24)),
		hub.movement(), 18, true, founderGold, false)
	p.write(image.Rect(rows.Min.X, rows.Min.Y+p.u(24), rows.Max.X, rows.Max.Y),
		"Board day "+hub.boardDay, 13, false, founderMuted, false)
}

func paintAdventureDestinations(p *founderPainter, frame *founderFrame, list image.Rectangle, hub adventureHub, active int, focus door.Key) {
	var group []screen.Item
	for _, key := range adventureGroups[active].keys {
		if at := slices.IndexFunc(hub.items, func(item screen.Item) bool { return rune(item.Key) == key }); at >= 0 {
			group = append(group, hub.items[at])
		}
	}
	step := min(list.Dy()/max(1, len(group)), p.u(92))
	for i, item := range group {
		key := door.Key(item.Key)
		top := list.Min.Y + i*step
		box := image.Rect(list.Min.X, top, list.Max.X, top+step-p.u(4))
		label, detail := item.Label, ""
		if item.Disabled {
			label += " (locked)"
		} else if step >= p.u(65) {
			detail = adventureDescription(item, hub.company.Confirmed)
		}
		paintAdventureChoice(p, box, door.Key(key), label, detail, focus == door.Key(key), item.Disabled)
		if !item.Disabled {
			frame.controls = append(frame.controls, founderControl{box, door.Key(key), door.Key(key)})
			frame.order = append(frame.order, door.Key(key))
		}
	}
}

func paintAdventureChoice(p *founderPainter, box image.Rectangle, key door.Key, label, detail string, selected, disabled bool) {
	panel, border, ink := founderPanel, founderBronze, founderPaper
	if selected {
		panel, border, ink = founderFocus, founderGold, founderGold
	}
	if disabled {
		ink = founderDim
	}
	p.panel(box, panel, border)
	keyHeight := min(p.u(26), box.Dy()-p.u(6))
	keyTop := box.Min.Y + (box.Dy()-keyHeight)/2
	keyBox := image.Rect(box.Min.X+p.u(5), keyTop, box.Min.X+p.u(28), keyTop+keyHeight)
	p.panel(keyBox, founderWell, border)
	p.write(keyBox, string(rune(key)), 14, true, ink, true)
	name := image.Rect(keyBox.Max.X+p.u(7), box.Min.Y, box.Max.X-p.u(5), box.Max.Y)
	if detail != "" {
		name.Min.Y += p.u(5)
		name.Max.Y = name.Min.Y + p.u(24)
		p.paragraph(image.Rect(name.Min.X, name.Max.Y, name.Max.X, box.Max.Y-p.u(2)), detail, 12, founderMuted)
	}
	p.write(name, adventureLabel(label), 16, true, ink, false)
}

func paintAdventurePreview(p *founderPainter, box image.Rectangle, hub adventureHub, shown door.Key) {
	at := hub.index(shown)
	if at < 0 {
		return
	}
	item := hub.items[at]
	paintFounderPanel(p, box)
	inside := box.Inset(p.u(9))
	caption := image.Rect(inside.Min.X, inside.Max.Y-p.u(108), inside.Max.X, inside.Max.Y)
	picture := adventureIllustration(shown)
	label, description := item.Label, adventureDescription(item, hub.company.Confirmed)
	if site := hub.position.Settlement; shown == 'I' && site != nil {
		picture = settlementIllustration(*site)
		label = adventureLabel(site.Name)
		description = settlementTitle(*site) + "\n" + strings.Join(settlementNotes(*site), " ")
		if picture == nil {
			caption = inside
		}
	}
	artBox := image.Rect(inside.Min.X, inside.Min.Y, inside.Max.X, caption.Min.Y)
	paintAdventureIllustration(p, artBox, picture)
	p.fill(caption, color.NRGBA{15, 25, 33, 247})
	text := caption.Inset(p.u(9))
	p.write(image.Rect(text.Min.X, text.Min.Y, text.Max.X, text.Min.Y+p.u(27)), label, 23, true, founderGold, false)
	p.paragraph(image.Rect(text.Min.X, text.Min.Y+p.u(29), text.Max.X, text.Max.Y),
		description, 14, founderPaper)
}

func (hub adventureHub) projection(active int, shown door.Key) []string {
	lines := []string{hub.ruler, "Board day " + hub.boardDay, hub.movement()}
	lines = append(lines, hub.positionLabels()...)
	if hub.notice != "" {
		lines = append(lines, hub.notice)
	}
	if at := hub.index(shown); at >= 0 {
		lines = append(lines, adventureDescription(hub.items[at], hub.company.Confirmed))
	}
	lines = append(lines, adventureGroups[active].label, hub.companyStatus())
	if i := hub.index('!'); i >= 0 {
		lines = append(lines, "[!] "+hub.items[i].Label)
	}
	for _, item := range hub.items {
		if item.Key == '!' {
			continue
		}
		lines = append(lines, fmt.Sprintf("[%c] %s", item.Key, item.Label))
	}
	return lines
}

func adventureDescription(item screen.Item, companyReady bool) string {
	switch item.Key {
	case 'W':
		switch item.Label {
		case "Westgate expedition report":
			return "Review the outcome of your last expedition and the company’s rewards."
		case "Resume Westgate Pump House":
			return "Return to your saved expedition and finish escorting the mill crew."
		}
		return "Lead a company into the flooded pump house and escort the mill crew to safety."
	case 'E':
		return "Search the flooded orchard along the ridge and find a way through its drowned paths."
	case 'K':
		return "Browse local encounters, scout their objectives, and choose a site to enter."
	case 'T':
		if item.Label == "Resume roadside ambush" {
			return "Return to the tactical battle where travel was interrupted."
		}
		return "Follow roads, discover encounter sites, and travel across surveyed terrain."
	case 'I':
		return "See who controls this settlement and which local facilities your company can visit."
	case 'O':
		return "Read local leads, accept missions, and see their objectives and rewards."
	case 'R':
		return "Rest and recover, tend the wounded, or prepare spells before the next fight."
	case 'C':
		return "Check the Westgate rescue records, crossing, and recovered expedition gear."
	case 'P':
		if !companyReady {
			return "Choose a home town and finish creating the adventurers you’ll take into the field."
		}
		return "Review adventurer sheets, customize their looks, and set the marching order."
	case 'Q':
		return "Review recovered weapons, choose their bearer, and check the town chest."
	case 'Y':
		return "Visit the home temple for healing and recovery services."
	case 'H':
		return "Meet recruits and instructors, then hire or train adventurers for the company."
	case 'D':
		return "Appoint a trusted ally to direct your heroes if you disconnect in battle."
	case 'Z':
		return "Manage active adventurers and reserves. Confirm a company to open its court."
	case 'N':
		return "Manage the home settlement’s trade, stores, and defenses."
	case 'J':
		return "Meet another ruler at a shared destination and field both companies."
	case 'F':
		return "Review duel challenges and arrange a contest with another ruler."
	case 'V':
		return "Talk with the locals, exchange letters, review promises and catch up on rumors."
	case 'U':
		return "Find other rulers, view existing alliances, and offer personal pacts."
	case 'M':
		return "Read game mail, reply to another ruler, and review expedition messages."
	default:
		return ""
	}
}
