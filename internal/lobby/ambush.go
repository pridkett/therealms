package lobby

import (
	"image"
	"image/png"
	"sync"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	imagescale "golang.org/x/image/draw"
)

var roadsideIllustration = sync.OnceValues(func() (image.Image, error) {
	plate, err := art.AmbushAssets.Open("tiles/roadside-ambush/arrival.png")
	if err != nil {
		return nil, err
	}
	defer plate.Close()
	return png.Decode(plate)
})

func showRoadsideAmbush(terminal *door.Session) error {
	picture, err := roadsideIllustration()
	if err != nil {
		return err
	}
	menu := screen.Menu{
		Title: "Roadside ambush",
		Info: []string{
			"A brush runner springs from the verge. A ridge runner blocks the trail.",
			"Fight off the pack or withdraw at the western edge.",
		},
		Items: []screen.Item{{Key: 'F', Label: "Enter battle"}},
		Theme: screen.Amber,
	}
	_, err = chooseAdventureWorkspace(terminal, terminal.GetKey, menu, func(screen.Item) image.Image { return picture }, paintAmbushBriefing)
	return err
}

func paintAmbushBriefing(menu *adventureMenu, size image.Point) adventureMenuFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	margin := p.u(23)
	content := image.Rect(margin, p.u(72), size.X-margin, size.Y-margin)
	title := image.Rect(content.Min.X, p.u(15), content.Max.X, p.u(54))
	p.write(title, menu.Title, 33, true, founderPaper, false)
	paintFounderRule(p, title.Min.X, title.Max.X, p.u(59))
	leftWidth := content.Dx() * 61 / 100
	plate := image.Rect(content.Min.X, content.Min.Y, content.Min.X+leftWidth, content.Max.Y)
	side := image.Rect(plate.Max.X+p.u(12), content.Min.Y, content.Max.X, content.Max.Y)
	paintFounderPanel(p, plate)
	paintFounderPanel(p, side)

	if picture := menu.art(menu.focusedItem()); picture != nil {
		room := plate.Inset(p.u(8))
		w := min(room.Dx(), room.Dy()*picture.Bounds().Dx()/picture.Bounds().Dy())
		h := w * picture.Bounds().Dy() / picture.Bounds().Dx()
		pos := room.Min.Add(room.Size().Sub(image.Pt(w, h)).Div(2))
		realm := image.Rectangle{Min: pos, Max: pos.Add(image.Pt(w, h))}
		p.illustration(realm, picture, imagescale.CatmullRom)
	}

	frame := adventureMenuFrame{founderFrame: founderFrame{Image: p.NRGBA, text: adventureMenuProjection(menu.Menu)}, details: side}
	inner := side.Inset(p.u(13))
	// One 44-unit row per choice, stacked at the foot of the panel.
	button := image.Rect(inner.Min.X, inner.Max.Y-p.u(44*max(1, len(menu.visible))), inner.Max.X, inner.Max.Y)
	y := inner.Min.Y + p.u(7)
	for _, paragraph := range menu.Info {
		for _, line := range wrapAdventureNotes(p, []string{paragraph}, inner.Dx()) {
			if y+p.u(20) > button.Min.Y {
				break
			}
			p.write(image.Rect(inner.Min.X, y, inner.Max.X, y+p.u(20)), line, 15, false, founderPaper, false)
			y += p.u(20)
		}
		y += p.u(10)
	}
	menu.paintRows(p, button, &frame, paintAdventureMenuRow)
	return frame
}
