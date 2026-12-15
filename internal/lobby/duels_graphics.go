package lobby

import (
	"errors"
	"image"
	"image/color"
	"image/draw"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
)

const noDuelRivals = "No eligible rivals"

var duelMeetingNotes = []string{
	"Both companies must finish founding and meet on the same overland hex, outside an expedition.",
	"Use Contacts to find another ruler. Agree on a meeting place and travel there on the Overland map.",
}

func duelArtwork(screen.Item) image.Image {
	return duelIllustration()
}

func showNoDuelRivals(terminal *door.Session, menu screen.Menu) error {
	_, _, err := founderGraphicChoice(menuDisplay{Session: terminal}, 'B', func(size image.Point, _ door.Key) (founderFrame, error) {
		return paintNoDuelRivals(size, menu), nil
	}, nil, nil)
	if errors.Is(err, screen.ErrUnavailable) {
		_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: noDuelRivals, Info: duelMeetingNotes, Dialog: true,
			Items: []screen.Item{{Key: 'B', Label: "Return to Duels"}}, Theme: screen.Amber,
		})
	}
	return err
}

func paintNoDuelRivals(size image.Point, menu screen.Menu) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	visible := make([]int, len(menu.Items))
	for i := range visible {
		visible[i] = i
	}
	duels := adventureMenu{Menu: menu, art: duelArtwork, visible: visible, focused: 0}
	background := duels.paint(size)
	draw.Draw(p.NRGBA, p.Bounds(), background.Image, image.Point{}, draw.Src)
	p.fill(p.Bounds(), color.NRGBA{R: 11, G: 20, B: 29, A: 153})

	width := min(p.u(566), size.X-p.u(48))
	inset := p.u(22)
	titleHeight, gap, row, buttonHeight := p.u(36), p.u(11), p.u(22), p.u(35)
	lines := wrapAdventureNotes(p, duelMeetingNotes, width-2*inset)
	height := 2*inset + titleHeight + 2*gap + len(lines)*row + buttonHeight
	box := image.Rect(0, 0, width, height).Add(image.Pt((size.X-width)/2, (size.Y-height)/2))
	p.fill(box, founderWell)
	paintFounderPanel(p, box)
	content := box.Inset(inset)
	title := image.Rect(content.Min.X, content.Min.Y, content.Max.X, content.Min.Y+titleHeight)
	p.write(title, noDuelRivals, 27, true, founderPaper, false)
	paintFounderRule(p, content.Min.X, content.Max.X, title.Max.Y)
	for i, line := range lines {
		top := title.Max.Y + gap + i*row
		p.write(image.Rect(content.Min.X, top, content.Max.X, top+row), line, 15, false, founderPaper, false)
	}
	button := image.Rect(content.Max.X-p.u(170), content.Max.Y-buttonHeight, content.Max.X, content.Max.Y)
	frame := founderFrame{
		Image: p.NRGBA,
		text:  append([]string{noDuelRivals}, duelMeetingNotes...),
	}
	p.sheetButton(&frame, button, 'B', 'B', "Return to Duels")
	frame.text = append(frame.text, "[B] Return to Duels")
	return frame
}
