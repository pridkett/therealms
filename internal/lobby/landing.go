package lobby

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	imagescale "golang.org/x/image/draw"
)

const landingPause = 1500 * time.Millisecond

var landingWordmark = sync.OnceValues(func() (image.Image, error) {
	return png.Decode(art.LandingWordmark())
})

func show(ctx context.Context, terminal *screen.KittyScreen, session *door.Session, subtitle, cover string) (key door.Key, err error) {
	operator := operatorAllowed(session.Ctx)
	canvas := newFounderCanvas(terminal)
	defer func() { err = errors.Join(err, canvas.Close()) }()
	var advanceAt time.Time
	for ctx.Err() == nil {
		viewport := canvas.Viewport()
		frame, err := paintLanding(viewport.Pixels, subtitle, operator, cover)
		if err != nil {
			return 0, err
		}
		if err := paintFounderFrame(session, canvas, viewport, frame); errors.Is(err, screen.ErrRedraw) {
			continue
		} else if err != nil {
			return 0, err
		}
		if !operator && advanceAt.IsZero() {
			advanceAt = time.Now().Add(landingPause)
		}

		for ctx.Err() == nil {
			wait := 100 * time.Millisecond
			if !advanceAt.IsZero() {
				remaining := time.Until(advanceAt)
				if remaining <= 0 {
					return 'P', nil
				}
				wait = min(wait, remaining)
			}
			key, ok, err := session.KeyWithin(wait)
			if err != nil {
				return 0, err
			}
			if !ok {
				continue
			}
			if key == door.KeyResize || key == screen.Redraw || canvas.Viewport() != viewport {
				canvas.redraw()
				break
			}
			if action := landingAction(key, operator, viewport, frame); action != 0 {
				return action, nil
			}
		}
	}
	return 0, nil
}

func landingAction(key door.Key, operator bool, viewport screen.CanvasViewport, frame founderFrame) door.Key {
	if x, y, wheel, mouse := key.Mouse(); mouse {
		point, valid := viewport.Point(x, y)
		if !valid || wheel != 0 {
			return 0
		}
		if button, hit := frame.hit(point); hit && operator && button.action == 'A' {
			return 'A'
		}
		return 'P'
	}
	// Passive mouse reports are negative, and focus reports can arrive as
	// the named unknown key. Neither is a decision to continue.
	if key <= 0 || key == door.KeyUnknown {
		return 0
	}
	if key.Upper() == 'A' {
		if operator {
			return 'A'
		}
		return 0
	}
	return 'P'
}

func paintLanding(size image.Point, subtitle string, operator bool, cover string) (founderFrame, error) {
	landscape := worldCover(cover)
	if landscape == nil {
		return founderFrame{}, errors.New("cannot decode embedded title landscape")
	}
	mark, err := landingWordmark()
	if err != nil {
		return founderFrame{}, err
	}
	p := newFounderPainter(size)
	defer p.close()
	crop := landingCrop(size, landscape.Bounds())
	imagescale.ApproxBiLinear.Scale(p.NRGBA, p.Bounds(), landscape, crop, draw.Src, nil)
	paintLandingFade(p, size.Y/4, true)
	paintLandingFade(p, size.Y/5, false)

	markTop := max(p.u(11), size.Y/20)
	markWidth := min(size.X*83/100, p.u(610))
	markHeight := max(1, markWidth*mark.Bounds().Dy()/mark.Bounds().Dx())
	p.illustration(image.Rect((size.X-markWidth)/2, markTop, (size.X+markWidth)/2, markTop+markHeight), mark, imagescale.ApproxBiLinear)
	frame := founderFrame{Image: p.NRGBA, text: []string{"The Realms"}}
	if subtitle != "" {
		subtitleBox := image.Rect(p.u(12), markTop+markHeight-p.u(13), size.X-p.u(12), markTop+markHeight+p.u(14))
		p.write(subtitleBox.Add(image.Pt(0, p.u(1))), subtitle, 17, true, founderInk, true)
		p.write(subtitleBox, subtitle, 17, true, founderPaper, true)
		frame.text = append(frame.text, subtitle)
	}
	frame.text = append(frame.text, "Continue")
	bottom := size.Y - max(p.u(22), size.Y/20)
	height := p.u(46)
	mainWidth, adminWidth, gap := p.u(184), p.u(190), p.u(14)
	total := mainWidth
	if operator {
		total += gap + adminWidth
	}
	left := (size.X - total) / 2
	continueBox := image.Rect(left, bottom-height, left+mainWidth, bottom)
	paintLandingButton(p, continueBox, "Continue", 0, true)
	frame.controls = append(frame.controls, founderControl{continueBox, 'P', 'P'})
	if operator {
		left += mainWidth + gap
		adminBox := image.Rect(left, bottom-height, left+adminWidth, bottom)
		paintLandingButton(p, adminBox, "Administration", 'A', false)
		frame.controls = append(frame.controls, founderControl{adminBox, 'A', 'A'})
		frame.text = append(frame.text, "A  Administration")
	}
	return frame, nil
}

func landingCrop(size image.Point, source image.Rectangle) image.Rectangle {
	if size.X*source.Dy() < size.Y*source.Dx() {
		width := max(1, source.Dy()*size.X/size.Y)
		// Tall terminals favor the city and the aqueduct on the right.
		center := source.Min.X + source.Dx()*66/100
		left := max(source.Min.X, min(center-width/2, source.Max.X-width))
		return image.Rect(left, source.Min.Y, left+width, source.Max.Y)
	}
	height := max(1, source.Dx()*size.Y/size.X)
	// Wide terminals preserve the skyline and the lit half of the valley.
	center := source.Min.Y + source.Dy()*45/100
	top := max(source.Min.Y, min(center-height/2, source.Max.Y-height))
	return image.Rect(source.Min.X, top, source.Max.X, top+height)
}

func paintLandingFade(p *founderPainter, height int, top bool) {
	size := p.Bounds().Size()
	for step := range height {
		row, alpha := size.Y-1-step, uint8(134*(height-step)/height)
		if top {
			row, alpha = step, uint8(105*(height-step)/height)
		}
		p.fill(image.Rect(0, row, size.X, row+1), color.NRGBA{R: 13, G: 12, B: 23, A: alpha})
	}
}

func paintLandingButton(p *founderPainter, box image.Rectangle, label string, key door.Key, primary bool) {
	ink, edge := founderPaper, founderBrass
	button := color.NRGBA{R: 25, G: 24, B: 30, A: 225}
	if primary {
		ink, edge = color.NRGBA{R: 29, G: 25, B: 23, A: 255}, founderPaper
		button = color.NRGBA{R: 235, G: 186, B: 110, A: 251}
	}
	p.fill(box, button)
	paintFounderEdge(p, box, edge)
	inset := box.Inset(p.u(4))
	paintFounderEdge(p, inset, founderBronze)
	if key == 0 {
		p.write(inset, label+"  ›", 20, true, ink, true)
		return
	}
	badge := image.Rect(inset.Min.X+p.u(7), inset.Min.Y+p.u(5), inset.Min.X+p.u(28), inset.Max.Y-p.u(5))
	p.panel(badge, founderWell, edge)
	p.write(badge, string(rune(key)), 15, true, founderGold, true)
	p.write(image.Rect(badge.Max.X+p.u(9), inset.Min.Y, inset.Max.X-p.u(5), inset.Max.Y), label, 17, true, ink, false)
}
