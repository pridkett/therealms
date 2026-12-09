package westgateui

import (
	"image"
	"image/color"

	"github.com/pridkett/therealms/internal/founder"
	"golang.org/x/image/draw"
)

func applyPortraitFeatures(dst *image.NRGBA, look founder.VisualIdentity) {
	features, ok := founderLandmarks[portraitKey{look.Ancestry, look.Gender.Effective()}]
	if !ok {
		features = founderLandmarks[portraitKey{founder.Human, founder.DefaultGender}]
	}
	appearance := look.Appearance
	dye, recolor := portraitHairDyes[appearance.EffectiveHairColor()]
	if recolor {
		dyePortraitHair(dst, features.hair, dye)
		dyePortraitHair(dst, features.braids, dye)
	}
	style := appearance.EffectiveFacialHair()
	if style == "natural" || style == features.style {
		if recolor {
			dyePortraitHair(dst, features.existing, dye)
		}
	} else {
		if len(features.existing) > 0 {
			clearPortraitFacialHair(dst, features)
		}
		if style == "moustache" || style == "beard" {
			paintPortraitFacialHair(dst, features, style, dye, recolor)
		}
	}
	if appearance.HasScar() {
		paintPortraitScar(dst, features)
	}
	shapePortraitJaw(dst, features, appearance.FaceShape())
}

func shapePortraitJaw(dst *image.NRGBA, features portraitLandmarks, shape string) {
	var direction int
	switch shape {
	case "narrow":
		direction = 1
	case "round":
		direction = -1
	default:
		return
	}
	rect := features.jaw.Intersect(dst.Bounds())
	// Reshape the cheek and chin below the nose. The eye, nose, and
	// neck retain their illustrated landmarks.
	rect.Min.Y = max(rect.Min.Y, features.mouth.Y-rect.Dy()/4)
	original := image.NewNRGBA(rect)
	draw.Draw(original, rect, dst, rect.Min, draw.Src)
	w, h := rect.Dx()-1, rect.Dy()-1
	for y := 1; y < h; y++ {
		for x := 1; x < w; x++ {
			// The displacement falls to zero on all four sides. The jaw can
			// change shape while hair, shoulders, and framing stay in place.
			u, v := 2*x*100/w-100, 2*y*100/h-100
			weight := (10000 - u*u) * (10000 - v*v) / 1000000
			sx := x + direction*weight*w/1500
			at := rect.Min.Add(image.Pt(x, y))
			from := rect.Min.Add(image.Pt(sx, y))
			if at == from || inScalp(at, features) || inScalp(from, features) {
				continue
			}
			dst.SetNRGBA(at.X, at.Y, original.NRGBAAt(from.X, from.Y))
		}
	}
}

func inScalp(at image.Point, features portraitLandmarks) bool {
	return insidePortraitContour(at, features.hair) || insidePortraitContour(at, features.braids)
}

func absPortrait(n int) int { return max(n, -n) }

type hairDye struct {
	shadow color.NRGBA
	light  color.NRGBA
}

func hairColors(shadow, light uint32) hairDye {
	unpack := func(rgb uint32) color.NRGBA {
		return color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
	}
	return hairDye{shadow: unpack(shadow), light: unpack(light)}
}

var portraitHairDyes = map[string]hairDye{
	"black":  hairColors(0x191521, 0x8e879a),
	"brown":  hairColors(0x251619, 0xc59265),
	"blond":  hairColors(0x3d241c, 0xf6d992),
	"red":    hairColors(0x3a1519, 0xf28e4b),
	"gray":   hairColors(0x282633, 0xe1e4ed),
	"blue":   hairColors(0x111a43, 0x84c7ff),
	"green":  hairColors(0x1e3024, 0xaadc81),
	"violet": hairColors(0x2c1640, 0xc995f4),
}

func blendPortraitColor(from, to color.NRGBA, weight int) color.NRGBA {
	mix := func(a, b uint8) uint8 { return uint8((int(a)*(100-weight) + int(b)*weight) / 100) }
	return color.NRGBA{R: mix(from.R, to.R), G: mix(from.G, to.G), B: mix(from.B, to.B), A: from.A}
}

func portraitLight(p color.NRGBA) int {
	return (3*int(p.R) + 6*int(p.G) + int(p.B)) / 10
}

func dyePortraitHair(dst *image.NRGBA, path []image.Point, dye hairDye) {
	paintPortraitContour(dst, path, func(_ image.Point, tone color.NRGBA) color.NRGBA {
		dyed := blendPortraitColor(dye.shadow, dye.light, min(100, 8+portraitLight(tone)*92/230))
		return blendPortraitColor(tone, dyed, 87)
	})
}

func paintPortraitScar(dst *image.NRGBA, features portraitLandmarks) {
	length := max(11, features.jaw.Dy()/3)
	for step := range length {
		x, y := features.cheek.X+step/3, features.cheek.Y+step-length/4
		for stroke := range 2 {
			tone := dst.NRGBAAt(x+stroke, y)
			if tone.A < 220 {
				continue
			}
			warm := color.NRGBA{R: 109, G: 45, B: 61}
			weight := min(45, 12+step*6, 13+(length-step)*6)
			if stroke == 1 {
				warm = color.NRGBA{R: 243, G: 185, B: 146}
				weight /= 2
			}
			dst.SetNRGBA(x+stroke, y, blendPortraitColor(tone, warm, weight))
		}
	}
}

func clearPortraitFacialHair(dst *image.NRGBA, features portraitLandmarks) {
	jaw, mouth := features.jaw, features.mouth
	cheek := dst.NRGBAAt(features.cheek.X, features.cheek.Y)
	shadow := blendPortraitColor(cheek, color.NRGBA{R: 56, G: 34, B: 40}, 32)
	light := blendPortraitColor(cheek, color.NRGBA{R: 241, G: 177, B: 115}, 26)
	paintPortraitContour(dst, features.existing, func(at image.Point, tone color.NRGBA) color.NRGBA {
		x, y := at.X, at.Y
		if features.style == "stubble" {
			// Keep the drawn skin texture beneath the stubble.
			return blendPortraitColor(tone, cheek, 22)
		}
		if len(features.chin) > 0 && !insidePortraitContour(at, features.chin) {
			if !insidePortraitContour(at, features.collar) {
				return color.NRGBA{}
			}
			// Continue the reference's shoulder fabric beneath the beard.
			// The coat opening retains the tapered neckline.
			shoulder := dst.NRGBAAt(156+(x-180)/4, y)
			if shoulder.A < 220 {
				shoulder = color.NRGBA{R: 80, G: 105, B: 121, A: 255}
			}
			if absPortrait(x-241) < (211-y)/2 {
				return blendPortraitColor(shoulder, color.NRGBA{R: 49, G: 43, B: 56}, 65)
			}
			return shoulder
		}
		distance := absPortrait(x-mouth.X) + y - mouth.Y
		skin := blendPortraitColor(light, shadow, min(88, max(6, 25+distance)))
		// Restore the lip where the original moustache or beard obscured it.
		if absPortrait(x-mouth.X) < jaw.Dx()/9 && absPortrait(y-mouth.Y+(x-mouth.X)/7) <= 1 {
			return blendPortraitColor(skin, color.NRGBA{R: 102, G: 46, B: 57}, 65)
		}
		if !insidePortraitContour(at.Add(image.Pt(1, 0)), features.existing) ||
			!insidePortraitContour(at.Add(image.Pt(0, -1)), features.existing) {
			return blendPortraitColor(skin, tone, 20)
		}
		return skin
	})
}

func paintPortraitFacialHair(dst *image.NRGBA, features portraitLandmarks, style string, dye hairDye, recolor bool) {
	jaw, mouth := features.jaw, features.mouth
	width, height := jaw.Dx(), jaw.Dy()
	// Use the scalp's own color for an undyed addition. Separate light and
	// shadow mixes match the existing light from the upper left.
	if !recolor {
		bounds := portraitContourBounds(features.hair)
		original := dst.NRGBAAt((bounds.Min.X+bounds.Max.X)/2, bounds.Min.Y+bounds.Dy()/4)
		if original.A < 220 {
			original = color.NRGBA{R: 102, G: 68, B: 53, A: 255}
		}
		dye = hairDye{
			shadow: blendPortraitColor(original, color.NRGBA{R: 25, G: 15, B: 24}, 59),
			light:  blendPortraitColor(original, color.NRGBA{R: 213, G: 146, B: 90}, 27),
		}
	}
	relative := func(coordinates ...int) []image.Point {
		path := contour(coordinates...)
		for i, at := range path {
			path[i] = mouth.Add(image.Pt(at.X*width/100, at.Y*height/100))
		}
		return path
	}
	paint := func(at image.Point, skin color.NRGBA) color.NRGBA {
		// Short staggered locks and a lighter left-facing plane retain
		// texture without drawing straight bands across the mouth.
		streak := ((at.X + (at.Y/3)*2) % 7) * 4
		shade := min(74, 30+streak+portraitLight(skin)/6)
		return blendPortraitColor(skin, blendPortraitColor(dye.shadow, dye.light, shade), 87)
	}
	if style == "beard" {
		paintPortraitContour(dst, relative(-56, -27, -43, -16, -32, -4, -27, 8, -16, 12, -7, 16,
			8, 11, 15, 4, 19, 10, 17, 22, 10, 33, -6, 38, -25, 33, -45, 21, -55, 5), paint)
	}
	paintPortraitContour(dst, relative(-26, -5, -18, -10, -8, -12, -1, -10, 6, -13, 15, -11,
		17, -6, 16, 1, 7, -3, -3, -3, -12, -1, -23, 1, -28, 5), paint)
}

func portraitContourBounds(path []image.Point) image.Rectangle {
	bounds := image.Rectangle{Min: path[0], Max: path[0].Add(image.Pt(1, 1))}
	for _, point := range path[1:] {
		bounds = bounds.Union(image.Rectangle{Min: point, Max: point.Add(image.Pt(1, 1))})
	}
	return bounds
}

func paintPortraitContour(dst *image.NRGBA, path []image.Point, paint func(image.Point, color.NRGBA) color.NRGBA) {
	if len(path) < 3 {
		return
	}
	bounds := portraitContourBounds(path).Intersect(dst.Bounds())
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			tone := dst.NRGBAAt(x, y)
			if tone.A > 0 && insidePortraitContour(image.Pt(x, y), path) {
				dst.SetNRGBA(x, y, paint(image.Pt(x, y), tone))
			}
		}
	}
}

func insidePortraitContour(at image.Point, path []image.Point) bool {
	if len(path) < 3 {
		return false
	}
	inside := false
	prior := path[len(path)-1]
	for _, next := range path {
		if (prior.Y > at.Y) != (next.Y > at.Y) &&
			at.X < prior.X+(next.X-prior.X)*(at.Y-prior.Y)/(next.Y-prior.Y) {
			inside = !inside
		}
		prior = next
	}
	return inside
}
