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
	// at maps a point on the 128-pixel hero into this figure's proportions.
	at := func(x, y float32) (float32, float32) { return 64 + (x-64)*sx, 119 + (y-119)*sy }
	// fit scales a worn piece's painted outline to its place on the figure.
	fit := func(cell *image.RGBA, spot expedition.KitFit) {
		if cell == nil || spot.Width <= 0 {
			return
		}
		if spot.Open {
			open(cell)
		}
		outline := opaqueBounds(cell)
		if outline.Empty() {
			return
		}
		k := spot.Width / float32(outline.Dx())
		height := float32(outline.Dy()) * k
		top := spot.Top
		if spot.Bottom != 0 {
			top = spot.Bottom - height
		}
		x0, y0 := at(64+spot.DX-spot.Width/2, top)
		x1, y1 := at(64+spot.DX+spot.Width/2, top+height)
		rect := image.Rect(int(x0+.5), int(y0+.5), int(x1+.5), int(y1+.5))
		imagescale.CatmullRom.Scale(icon, rect, cell, outline, draw.Over, nil)
	}
	cloak := founderAccent(look.Appearance.Palette)
	for _, piece := range figure.Worn {
		cell := kitCell("worn", 1, slices.Index(parts.Body, piece))
		if slices.Contains(parts.Cloth, piece) {
			dye(cell, cloak)
		}
		fit(cell, parts.Fit[piece])
	}
	if figure.Head != "" {
		cell := kitCell("worn", 0, slices.Index(parts.Head, figure.Head))
		if slices.Contains(parts.Cloth, figure.Head) {
			dye(cell, cloak)
		}
		fit(cell, parts.Fit[figure.Head])
	}
	if figure.Held != "" {
		cell := kitCell("held", 0, slices.Index(parts.Held, figure.Held))
		if cell == nil {
			return
		}
		// Held things were painted a little small too: grow them about the
		// grip by the same ratio as Ida's head to the brief's.
		const grow = 1.2
		_, _, hx, hy := f.hands()
		x, y := at(hx, hy)
		w, h := float32(sheetCell)*sx*grow, float32(sheetCell)*sy*grow
		minX, minY := x-64*sx*grow, y-72*sy*grow
		rect := image.Rect(int(minX+.5), int(minY+.5), int(minX+w+.5), int(minY+h+.5))
		imagescale.CatmullRom.Scale(icon, rect, cell, cell.Bounds(), draw.Over, nil)
	}
}

// opaqueBounds is the box around a cell's painted pixels.
func opaqueBounds(cell *image.RGBA) image.Rectangle {
	var box image.Rectangle
	b := cell.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if cell.RGBAAt(x, y).A > 24 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// open clears the dark inside of a hood or hair piece, so the face drawn
// beneath shows through: the dark pixels joined to the darkest one nearest
// the piece's middle. The outline stays, since it meets transparency.
func open(cell *image.RGBA) {
	box := opaqueBounds(cell)
	if box.Empty() {
		return
	}
	dark := func(p image.Point) bool {
		c := cell.RGBAAt(p.X, p.Y)
		return c.A > 200 && max(c.R, c.G, c.B) < 70
	}
	mid := image.Pt((box.Min.X+box.Max.X)/2, (box.Min.Y+box.Max.Y)/2)
	seed, found := mid, false
	for r := 0; r < box.Dy()/2 && !found; r++ {
		for _, p := range []image.Point{mid.Add(image.Pt(0, r)), mid.Add(image.Pt(0, -r))} {
			if dark(p) {
				seed, found = p, true
				break
			}
		}
	}
	if !found {
		return
	}
	// Judge the outline against the piece as painted, not as it is cleared.
	painted := image.NewRGBA(cell.Bounds())
	copy(painted.Pix, cell.Pix)
	stack := []image.Point{seed}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !p.In(box) || !dark(p) || cell.RGBAAt(p.X, p.Y).A == 0 {
			continue
		}
		// Keep the 2-pixel outline: a dark pixel beside transparency is ink.
		edge := false
		for _, d := range []image.Point{{-2, 0}, {2, 0}, {0, -2}, {0, 2}} {
			if q := p.Add(d); !q.In(cell.Bounds()) || painted.RGBAAt(q.X, q.Y).A < 24 {
				edge = true
			}
		}
		if edge {
			continue
		}
		cell.SetRGBA(p.X, p.Y, color.RGBA{})
		stack = append(stack, p.Add(image.Pt(1, 0)), p.Add(image.Pt(-1, 0)), p.Add(image.Pt(0, 1)), p.Add(image.Pt(0, -1)))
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
