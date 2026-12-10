package lobby

import (
	"errors"
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"golang.org/x/image/font"
)

func showAdventureLetter(terminal *door.Session, document screen.Document, onVisible func()) error {
	pager := screen.NewDocumentPager(document)
	return screen.WithKitty(menuPort{terminal}, func(ks *screen.KittyScreen) (err error) {
		canvas := newFounderCanvas(ks)
		defer func() { err = errors.Join(err, canvas.Close()) }()
		for {
			view := canvas.Viewport()
			if view.Cells.X < 44 || view.Cells.Y < 15 {
				return screen.ErrUnavailable
			}
			frame, closeBox := paintAdventureLetter(view.Pixels, pager)
			if err := paintFounderFrame(terminal, canvas, view, frame); errors.Is(err, screen.ErrRedraw) {
				continue
			} else if err != nil {
				return err
			}
			onVisible()
			for {
				key, err := terminal.GetKey()
				if err != nil {
					return err
				}
				if key == screen.Redraw || key == door.KeyResize || view != canvas.Viewport() {
					canvas.redraw()
					break
				}
				if _, _, hover := key.MouseHover(); hover {
					continue
				}
				if x, y, wheel, click := key.Mouse(); click && wheel == 0 {
					if point, ok := view.Point(x, y); ok && point.In(closeBox) {
						return nil
					}
					continue
				}
				if pager.Navigate(key) {
					return nil
				}
				break
			}
		}
	})
}

func paintAdventureLetter(size image.Point, pager *screen.DocumentPager) (founderFrame, image.Rectangle) {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	outer := p.Bounds().Inset(p.u(24))
	paintFounderPanel(p, outer)
	body := outer.Inset(p.u(20))
	lineHeight := p.u(23)
	top := body.Min.Y + p.u(52)
	bottom := body.Max.Y - p.u(39)
	// The common pager counts terminal cells. Measure the widest glyph in the
	// body face so a line remains intact when painted in the proportional face.
	cell := max(1, font.MeasureString(p.face(16, false), "W").Ceil())
	page := pager.Page(max(2, body.Dx()/cell), max(1, (bottom-top)/lineHeight))
	titleBox := image.Rect(body.Min.X, body.Min.Y, body.Max.X, body.Min.Y+p.u(42))
	p.write(titleBox, adventureLabel(page.Title), 27, true, founderGold, false)
	paintFounderRule(p, body.Min.X, body.Max.X, top-p.u(7))
	frame := founderFrame{Image: p.NRGBA, text: []string{adventureLabel(page.Title)}}
	for i, line := range page.Lines {
		y := top + i*lineHeight
		text := adventureLabel(line.String())
		p.write(image.Rect(body.Min.X, y, body.Max.X, y+lineHeight), text, 16, false, founderPaper, false)
		frame.text = append(frame.text, text)
	}
	closeBox := image.Rect(body.Max.X-p.u(116), bottom+p.u(6), body.Max.X, body.Max.Y)
	p.panel(closeBox, founderFocus, founderBrass)
	p.write(closeBox, "Close", 16, true, founderGold, true)
	p.write(image.Rect(body.Min.X, closeBox.Min.Y, closeBox.Min.X-p.u(8), closeBox.Max.Y), "Arrows or scroll to read  ·  Enter or Esc to close", 13, false, founderMuted, false)
	return frame, closeBox
}
