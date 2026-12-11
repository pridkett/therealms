package lobby

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
	imagescale "golang.org/x/image/draw"
	"golang.org/x/image/font"
)

// The bestiary lists every creature and person the shipped encounters field,
// with its portrait, numbers and battle icons, and says where each picture
// came from. It makes plain which art is painted and which still awaits it.

// bestiaryKey is the focus key of the i-th entry: private-use runes, which
// no keyboard sends.
func bestiaryKey(i int) door.Key { return door.Key(0xF0000 + i) }

type bestiaryBook struct {
	entries []expedition.BestiaryEntry
	art     map[string]westgateui.BestiaryArt
}

func (b *bestiaryBook) artFor(e expedition.BestiaryEntry) westgateui.BestiaryArt {
	if a, ok := b.art[e.ID]; ok {
		return a
	}
	a, _ := westgateui.LoadBestiaryArt(e, 128)
	b.art[e.ID] = a
	return a
}

func runOperatorBestiary(session *door.Session) error {
	entries, err := expedition.Bestiary()
	if err != nil {
		return err
	}
	book := &bestiaryBook{entries: entries, art: make(map[string]westgateui.BestiaryArt)}
	_, _, err = chooseFounderCanvas(session, bestiaryKey(0), image.Pt(60, 20),
		func(size image.Point, focus door.Key) (founderFrame, error) {
			return book.paint(size, focus), nil
		}, nil,
		func(action, focus door.Key) (door.Key, bool, error) {
			// Choosing an entry only shows it; Back leaves.
			return action, action != 'B', nil
		})
	if errors.Is(err, screen.ErrUnavailable) {
		return showBestiaryText(session, entries)
	}
	return err
}

func (b *bestiaryBook) paint(size image.Point, focus door.Key) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	pad := p.u(24)
	left, right := pad, size.X-pad
	p.write(image.Rect(left, p.u(13), right, p.u(51)), "Bestiary", 30, true, founderPaper, false)
	painted := 0
	for _, e := range b.entries {
		if b.artFor(e).IconSource != westgateui.BestiaryScriptDrawn {
			painted++
		}
	}
	p.write(image.Rect(left, p.u(52), right, p.u(73)),
		fmt.Sprintf("%d creatures and people · %d with painted battle art", len(b.entries), painted), 15, false, founderMuted, false)
	paintFounderRule(p, left, right, p.u(81))
	top, bottom := p.u(95), size.Y-p.u(42)
	split := left + (right-left)*30/100
	frame := founderFrame{Image: p.NRGBA}

	// The list, scrolled to keep the focused entry in view.
	selected := max(0, int(focus-bestiaryKey(0)))
	if selected >= len(b.entries) {
		selected = 0
	}
	row := p.u(40)
	capacity := max(1, (bottom-top)/row)
	first := min(max(0, selected-capacity/2), max(0, len(b.entries)-capacity))
	for i := first; i < min(len(b.entries), first+capacity); i++ {
		e := b.entries[i]
		y := top + (i-first)*row
		box := image.Rect(left, y, split, y+row-p.u(4))
		paper, border, ink := founderPanel, founderLine, founderPaper
		if i == selected {
			paper, border, ink = founderFocus, founderGold, founderGold
		}
		p.panel(box, paper, border)
		icon := image.Rect(box.Min.X+p.u(3), box.Min.Y+p.u(2), box.Min.X+p.u(3)+box.Dy()-p.u(4), box.Max.Y-p.u(2))
		if art := b.artFor(e); art.Standing != nil {
			p.illustration(icon, art.Standing, imagescale.ApproxBiLinear)
		}
		text := image.Rect(icon.Max.X+p.u(6), box.Min.Y, box.Max.X-p.u(6), box.Max.Y)
		mid := text.Min.Y + text.Dy()/2
		p.write(image.Rect(text.Min.X, text.Min.Y+p.u(2), text.Max.X, mid+p.u(1)), e.Name, 14, true, ink, false)
		p.write(image.Rect(text.Min.X, mid, text.Max.X, text.Max.Y-p.u(2)), e.SiteName, 11, false, founderMuted, false)
		key := bestiaryKey(i)
		frame.controls = append(frame.controls, founderControl{box: box, focus: key, action: key})
	}
	for i := range b.entries {
		frame.order = append(frame.order, bestiaryKey(i))
	}
	if len(b.entries) > capacity {
		p.write(image.Rect(left, bottom-p.u(2), split, bottom+p.u(14)),
			fmt.Sprintf("%d–%d of %d", first+1, min(len(b.entries), first+capacity), len(b.entries)), 11, false, founderDim, false)
	}

	if len(b.entries) > 0 {
		e := b.entries[selected]
		b.paintEntry(p, image.Rect(split+p.u(16), top, right, bottom), e, b.artFor(e))
		frame.text = bestiaryLines(e, b.artFor(e))
	}
	p.write(image.Rect(left, bottom+p.u(14), right, size.Y-p.u(9)),
		"Arrows to browse  ·  Click an entry to show it  ·  Esc to go back", 13, false, founderMuted, false)
	return frame
}

func (b *bestiaryBook) paintEntry(p *founderPainter, box image.Rectangle, e expedition.BestiaryEntry, art westgateui.BestiaryArt) {
	paintFounderPanel(p, box)
	in := box.Inset(p.u(14))
	// The portrait takes the left, at a portrait's 2:3.
	portraitW := min(in.Dx()*36/100, in.Dy()*2/3)
	portrait := image.Rect(in.Min.X, in.Min.Y, in.Min.X+portraitW, in.Min.Y+portraitW*3/2)
	p.fill(portrait, founderWell)
	paintFounderEdge(p, portrait, founderBronze)
	if art.Portrait != nil {
		p.illustration(portrait.Inset(p.u(6)), art.Portrait, imagescale.CatmullRom)
	} else {
		p.paragraph(portrait.Inset(p.u(14)), "No portrait yet. The bestiary art brief asks for one.", 13, founderDim)
	}
	p.write(image.Rect(portrait.Min.X, portrait.Max.Y+p.u(4), portrait.Max.X, portrait.Max.Y+p.u(22)),
		art.PortraitSource, 11, false, founderMuted, true)

	x := portrait.Max.X + p.u(18)
	y := in.Min.Y
	line := func(h int) image.Rectangle {
		r := image.Rect(x, y, in.Max.X, y+h)
		y += h
		return r
	}
	p.write(line(p.u(34)), e.Name, 24, true, founderPaper, false)
	team := map[expedition.Team]string{expedition.Foes: "Foe", expedition.Crew: "Crew to rescue"}[e.Team]
	if team == "" {
		team = string(e.Team)
	}
	p.write(line(p.u(22)), team+" · "+e.SiteName, 14, false, founderGold, false)
	if len(e.Names) > 0 {
		p.write(line(p.u(20)), strings.Join(e.Names, ", "), 13, false, founderMuted, false)
	}
	y += p.u(8)
	stats := []struct {
		label string
		value int
	}{{"HP", e.HP}, {"Defense", e.Defense}, {"AP", e.AP}, {"XP", e.XP}}
	chip := image.Rect(x, y, x+p.u(78), y+p.u(46))
	for _, s := range stats {
		if s.value == 0 {
			continue
		}
		p.panel(chip, founderWell, founderLine)
		p.write(image.Rect(chip.Min.X, chip.Min.Y+p.u(3), chip.Max.X, chip.Min.Y+p.u(19)), s.label, 11, false, founderMuted, true)
		p.write(image.Rect(chip.Min.X, chip.Min.Y+p.u(18), chip.Max.X, chip.Max.Y-p.u(2)), fmt.Sprint(s.value), 18, true, founderPaper, true)
		chip = chip.Add(image.Pt(p.u(86), 0))
	}
	y = chip.Max.Y + p.u(16)

	// The battle icons: standing and fallen as the board draws them now, then
	// the painted sheet's poses when there is one.
	iconSize := p.u(72)
	p.write(line(p.u(20)), "Battle icons", 12, true, founderGold, false)
	p.write(line(p.u(20)), art.IconSource, 12, false, founderMuted, false)
	cell := image.Rect(x, y, x+iconSize, y+iconSize)
	show := func(img image.Image, label string) {
		if img == nil || cell.Max.X > in.Max.X {
			return
		}
		p.fill(cell, color.NRGBA{20, 32, 43, 255})
		paintFounderEdge(p, cell, founderLine)
		p.illustration(cell.Inset(p.u(4)), img, imagescale.NearestNeighbor)
		p.write(image.Rect(cell.Min.X, cell.Max.Y+p.u(2), cell.Max.X, cell.Max.Y+p.u(18)), label, 11, false, founderMuted, true)
		cell = cell.Add(image.Pt(iconSize+p.u(8), 0))
	}
	show(art.Standing, "Standing")
	show(art.Fallen, "Fallen")
	if sheet, ok := art.Sheet.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		poses := []string{"Idle", "Breath", "Stride", "Tell", "Strike", "Hurt", "Fallen", "Special"}
		b := art.Sheet.Bounds()
		w := b.Dx() / len(poses)
		for i, pose := range poses {
			show(sheet.SubImage(image.Rect(b.Min.X+i*w, b.Min.Y, b.Min.X+(i+1)*w, b.Min.Y+w)), pose)
		}
	}
	y += iconSize + p.u(30)

	if len(e.Traits) > 0 {
		p.write(line(p.u(20)), "Traits · "+strings.Join(e.Traits, ", "), 13, false, founderPaper, false)
	}
	for _, text := range []struct{ label, body string }{
		{"Habitat", e.Habitat}, {"Motive", e.Motive}, {"On meeting", e.Introduction},
	} {
		if text.body == "" || y >= in.Max.Y {
			continue
		}
		p.write(line(p.u(18)), text.label, 12, true, founderGold, false)
		height := p.paragraphHeight(in.Max.X-x, text.body, 13)
		p.paragraph(image.Rect(x, y, in.Max.X, min(in.Max.Y, y+height)), text.body, 13, founderPaper)
		y += height + p.u(6)
	}
}

// paragraphHeight is how tall paragraph sets text at width.
func (p *founderPainter) paragraphHeight(width int, text string, size int) int {
	face := p.face(size, false)
	lines, line := 0, ""
	for _, word := range strings.Fields(text) {
		candidate := strings.TrimSpace(line + " " + word)
		if line != "" && font.MeasureString(face, candidate).Ceil() > width {
			lines, line = lines+1, word
		} else {
			line = candidate
		}
	}
	if line != "" {
		lines++
	}
	return lines * p.u(size+5)
}

func bestiaryLines(e expedition.BestiaryEntry, art westgateui.BestiaryArt) []string {
	lines := []string{"Bestiary", e.Name, e.SiteName,
		fmt.Sprintf("HP %d  Defense %d  AP %d  XP %d", e.HP, e.Defense, e.AP, e.XP),
		"Portrait: " + art.PortraitSource, "Battle icon: " + art.IconSource}
	for _, s := range []string{e.Habitat, e.Motive, e.Introduction} {
		if s != "" {
			lines = append(lines, s)
		}
	}
	return lines
}

// showBestiaryText lists the bestiary where graphics are unavailable.
func showBestiaryText(session *door.Session, entries []expedition.BestiaryEntry) error {
	menu := screen.Menu{Title: "Bestiary", Subtitle: "Creatures and people", Theme: screen.Amber}
	for _, e := range entries {
		menu.Info = append(menu.Info, fmt.Sprintf("%s · %s · HP %d Def %d", e.Name, e.SiteName, e.HP, e.Defense))
	}
	menu.Items = []screen.Item{{Key: 'B', Label: "Back to Administration"}}
	_, err := chooseAdventure(session, session.GetKey, menu)
	return err
}
