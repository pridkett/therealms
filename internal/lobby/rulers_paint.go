package lobby

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/world"
	imagedraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	rulerInk        = color.NRGBA{R: 235, G: 221, B: 192, A: 255}
	rulerMuted      = color.NRGBA{R: 177, G: 170, B: 148, A: 255}
	rulerBrass      = color.NRGBA{R: 226, G: 173, B: 93, A: 255}
	rulerEdge       = color.NRGBA{R: 90, G: 76, B: 55, A: 255}
	rulerGround     = color.NRGBA{R: 21, G: 27, B: 27, A: 255}
	rulerPanel      = color.NRGBA{R: 29, G: 36, B: 35, A: 255}
	rulerPressed    = color.NRGBA{R: 65, G: 53, B: 37, A: 255}
	rulerRegular, _ = opentype.Parse(goregular.TTF)
	rulerStrong, _  = opentype.Parse(gobold.TTF)
)

type rulerPickerLayout struct {
	viewport            screen.CanvasViewport
	usable              bool
	canvas, title, page image.Rectangle
	message, help       image.Rectangle
	preview, painting   image.Rectangle
	card                image.Rectangle
	actions             []image.Rectangle
	gap, fontSize       int
}

func layoutRulerPicker(v screen.CanvasViewport, rulers, actions int) rulerPickerLayout {
	canvas := image.Rectangle{Max: v.Pixels}
	w, h := v.Pixels.X, v.Pixels.Y
	view := rulerPickerLayout{viewport: v, canvas: canvas,
		usable: v.Cells.X >= 42 && v.Cells.Y >= 15 && w >= 250 && h >= 165}
	view.gap = max(5, min(w/59, h/30))
	view.fontSize = max(10, min(w/38, h/26))
	g := view.gap
	view.title = image.Rect(g, g, w-g, g+max(view.fontSize*2, h/10))
	if !view.usable {
		return view
	}
	view.page = image.Rect(g, view.title.Max.Y, w-g, view.title.Max.Y+view.fontSize+g)
	view.help = image.Rect(g, h-g-view.fontSize, w-g, h-g)
	view.message = image.Rect(g, view.help.Min.Y-view.fontSize-g, w-g, view.help.Min.Y)
	controlsHeight := view.fontSize + 2*g
	controlsY := view.message.Min.Y - controlsHeight - g
	panesY := view.page.Max.Y + g
	panesEnd := controlsY - g
	xSplit := 44 * w / 100
	view.preview = image.Rect(xSplit+g, panesY, w-g, panesEnd)
	artBottom := max(panesY+g+1, panesEnd-view.fontSize*4-2*g)
	view.painting = image.Rect(view.preview.Min.X+g, panesY+g, view.preview.Max.X-g, artBottom)
	view.card = image.Rect(view.preview.Min.X+2*g, artBottom, view.preview.Max.X-2*g, panesEnd-g)
	view.actions = make([]image.Rectangle, actions)
	rowHeight := min((panesEnd-panesY)/max(1, rulers), view.fontSize*2+g)
	for i := 0; i < rulers; i++ {
		row := panesY + i*rowHeight
		view.actions[i] = image.Rect(g, row, xSplit, row+rowHeight-max(1, g/3))
	}
	buttons := actions - rulers
	width := w - (buttons+1)*g
	for i := range buttons {
		left, right := g+i*(g+width/buttons), g+i*g+(i+1)*width/buttons
		view.actions[rulers+i] = image.Rect(left, controlsY, right, controlsY+controlsHeight)
	}
	return view
}

func rulerPageLabel(page int, realmName string) string {
	label := fmt.Sprintf("Page %d", page)
	if realmName != "" {
		label += " · " + realmName
	}
	return label
}

func paintRulerBase(v rulerPickerLayout, items []screen.Item, page int, message, realmName string) image.Image {
	dst := image.NewNRGBA(v.canvas)
	rulerFill(dst, dst.Bounds(), rulerGround)
	rulerText(dst, v.title, "Your rulers", max(18, v.fontSize*2), true, rulerInk)
	if !v.usable {
		note := v.title.Add(image.Pt(0, v.title.Dy()+v.gap))
		rulerText(dst, note, "Resize to browse. Q returns to BBS.", v.fontSize, false, rulerMuted)
		return dst
	}
	rulerText(dst, v.page, rulerPageLabel(page, realmName), v.fontSize, false, rulerMuted)
	rulerFill(dst, image.Rect(v.page.Min.X, v.page.Max.Y, v.page.Max.X, v.page.Max.Y+1), rulerEdge)
	for i, item := range items {
		paintRulerAction(dst, v, i, item, false)
	}
	if message != "" {
		rulerText(dst, v.message, message, v.fontSize, false, rulerBrass)
	}
	rulerText(dst, v.help, "Q: Return to BBS    Arrows to browse    Enter or click to choose", v.fontSize, false, rulerMuted)
	return dst
}

func paintRulerAction(dst draw.Image, v rulerPickerLayout, i int, item screen.Item, focused bool) {
	box := v.actions[i]
	background, edge := rulerPanel, rulerEdge
	if focused {
		background, edge = rulerPressed, rulerBrass
	}
	rulerFill(dst, box, edge)
	rulerFill(dst, box.Inset(1), background)
	x := box.Min.X + v.gap
	keyWidth := max(v.gap+6, v.fontSize*2)
	rulerText(dst, image.Rect(x, box.Min.Y, x+keyWidth, box.Max.Y), string(item.Key), v.fontSize, true, rulerBrass)
	rulerText(dst, image.Rect(x+keyWidth, box.Min.Y, box.Max.X-v.gap, box.Max.Y), item.Label, v.fontSize, focused, rulerInk)
}

func rulerIllustration(ruler *world.Ruler) (image.Image, error) {
	if ruler != nil && ruler.Preview != nil && ruler.Preview.Settlement != nil {
		town := ruler.Preview.Settlement
		return art.SettlementReference(town.ID, town.Output)
	}
	return art.SettlementReference("", "")
}

func paintRulerPreview(dst draw.Image, v rulerPickerLayout, ruler *world.Ruler, picture image.Image) {
	rulerFill(dst, v.preview, rulerEdge)
	rulerFill(dst, v.preview.Inset(1), rulerPanel)
	rulerCrop(dst, v.painting, picture)
	card := summarizeRuler(ruler)
	first := v.card.Min.Y + max(1, v.gap/3)
	lineHeight := max(1, (v.card.Max.Y-first)/4)
	printLine := func(row int, label string, size int, strong bool, ink color.Color) {
		y := first + row*lineHeight
		rulerText(dst, image.Rect(v.card.Min.X, y, v.card.Max.X, y+lineHeight), label, size, strong, ink)
	}
	printLine(0, card.name, v.fontSize+2, true, rulerInk)
	printLine(1, card.settlement, v.fontSize, false, rulerBrass)
	printLine(2, card.count, v.fontSize, false, rulerInk)
	if card.levels != "" {
		printLine(3, "Lv "+card.levels, v.fontSize, false, rulerMuted)
	}
}

func rulerCrop(dst draw.Image, box image.Rectangle, picture image.Image) {
	if box.Empty() {
		return
	}
	source := picture.Bounds()
	w := min(source.Dx(), source.Dy()*box.Dx()/box.Dy())
	h := min(source.Dy(), source.Dx()*box.Dy()/box.Dx())
	center := source.Min.Add(source.Size().Div(2))
	top := center.Sub(image.Pt(w/2, h/2))
	imagedraw.ApproxBiLinear.Scale(dst, box, picture, image.Rectangle{Min: top, Max: top.Add(image.Pt(w, h))}, draw.Over, nil)
}

func rulerFill(dst draw.Image, box image.Rectangle, ink color.Color) {
	draw.Draw(dst, box, image.NewUniform(ink), image.Point{}, draw.Src)
}

func rulerText(dst draw.Image, box image.Rectangle, value string, size int, strong bool, ink color.Color) {
	if box.Empty() || value == "" {
		return
	}
	base := rulerRegular
	if strong {
		base = rulerStrong
	}
	face, err := opentype.NewFace(base, &opentype.FaceOptions{Size: float64(min(size, box.Dy())), DPI: 72})
	if err != nil {
		return
	}
	defer face.Close()
	drawer := font.Drawer{Dst: dst, Src: image.NewUniform(ink), Face: face}
	if drawer.MeasureString(value).Ceil() > box.Dx() {
		letters := []rune(value)
		for len(letters) > 0 && drawer.MeasureString(string(letters)+"…").Ceil() > box.Dx() {
			letters = letters[:len(letters)-1]
		}
		value = strings.TrimSpace(string(letters)) + "…"
	}
	metrics := face.Metrics()
	centered := (box.Dy()-metrics.Height.Ceil())/2 + metrics.Ascent.Ceil()
	drawer.Dot = fixed.P(box.Min.X, box.Min.Y+centered)
	drawer.DrawString(value)
}
