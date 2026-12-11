package westgateui

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"sync"

	imagescale "golang.org/x/image/draw"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
)

// The painted people kit: held things, headgear and body pieces, each
// painted alone at Ida's scale and laid onto a composed figure.
var peopleKitSheets = sync.OnceValue(func() map[string]image.Image {
	sheets := map[string]image.Image{}
	for _, name := range []string{"held", "worn"} {
		if img, ok := bestiaryImage("bestiary/people/kit/" + name + ".png"); ok {
			sheets[name] = img
		}
	}
	return sheets
})

// kitCell is one part's 128-pixel cell, or nil.
func kitCell(sheet string, row, col int) *image.RGBA {
	img := peopleKitSheets()[sheet]
	if img == nil || col < 0 {
		return nil
	}
	at := img.Bounds().Min.Add(image.Pt(col, row).Mul(sheetCell))
	cell := image.NewRGBA(image.Rect(0, 0, sheetCell, sheetCell))
	draw.Draw(cell, cell.Bounds(), img, at, draw.Src)
	return cell
}

// dress lays a figure's kit parts onto its icon: body pieces, then
// headgear, then what it holds, in the figure's proportions.
func dress(icon *image.RGBA, figure *content.Figure, look founder.VisualIdentity) {
	if figure == nil || figure.Held == "" && figure.Head == "" && len(figure.Worn) == 0 {
		return
	}
	parts, err := expedition.PeopleKit()
	if err != nil {
		return
	}
	f := newBattleFigure(look)
	sx, sy := f.sx, f.sy
	// place scales a cell about the figure's sole line and sets it down so
	// that its anchor lands at the given point.
	place := func(cell *image.RGBA, anchor image.Point, x, y float32) {
		if cell == nil {
			return
		}
		w, h := float32(sheetCell)*sx, float32(sheetCell)*sy
		minX := x - float32(anchor.X)*sx
		minY := y - float32(anchor.Y)*sy
		rect := image.Rect(int(minX+.5), int(minY+.5), int(minX+w+.5), int(minY+h+.5))
		imagescale.CatmullRom.Scale(icon, rect, cell, cell.Bounds(), draw.Over, nil)
	}
	// Registered pieces keep their own place on the figure.
	at := func(x, y float32) (float32, float32) { return 64 + (x-64)*sx, 119 + (y-119)*sy }
	cloak := founderAccent(look.Appearance.Palette)
	for _, piece := range figure.Worn {
		cell := kitCell("worn", 1, slices.Index(parts.Body, piece))
		if slices.Contains(parts.Cloth, piece) {
			dye(cell, cloak)
		}
		x, y := at(64, 64)
		place(cell, image.Pt(64, 64), x, y)
	}
	if figure.Head != "" {
		cell := kitCell("worn", 0, slices.Index(parts.Head, figure.Head))
		if slices.Contains(parts.Cloth, figure.Head) {
			dye(cell, cloak)
		}
		x, y := at(64, 52)
		place(cell, image.Pt(64, 52), x, y)
	}
	if figure.Held != "" {
		_, _, hx, hy := f.hands()
		x, y := at(hx, hy)
		place(kitCell("held", 0, slices.Index(parts.Held, figure.Held)), image.Pt(64, 72), x, y)
	}
}

// dye colours a piece painted in neutral grey, keeping its shading.
func dye(cell *image.RGBA, ink color.RGBA) {
	if cell == nil {
		return
	}
	for i := 0; i < len(cell.Pix); i += 4 {
		a := cell.Pix[i+3]
		if a == 0 {
			continue
		}
		light := (int(cell.Pix[i]) + int(cell.Pix[i+1]) + int(cell.Pix[i+2])) / 3 * 255 / int(a)
		// Premultiplied: shade the cloak colour by the grey's light, then by alpha.
		for c, v := range []uint8{ink.R, ink.G, ink.B} {
			cell.Pix[i+c] = uint8(min(255, int(v)*light/150) * int(a) / 255)
		}
	}
}
