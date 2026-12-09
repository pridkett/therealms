package westgateui

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestIllustratedFounderFeaturesStayLocal(t *testing.T) {
	draft, err := founder.DefaultDraft(founder.Fighter)
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range founder.Ancestries() {
		for _, gender := range founder.Genders() {
			look := draft.VisualIdentity()
			look.Ancestry, look.Gender = option.ID, gender
			t.Run(string(option.ID)+"/"+string(gender), func(t *testing.T) {
				features := founderLandmarks[portraitKey{look.Ancestry, look.Gender}]
				baseline := decodeFounderIllustration(t, look)
				for _, shape := range []string{"narrow", "round"} {
					shaped := look
					shaped.Appearance.Face = shape
					checkPortraitEdits(t, shape, baseline, decodeFounderIllustration(t, shaped), func(at image.Point) bool {
						return at.In(features.jaw) && !inScalp(at, features)
					})
				}

				blue := look
				blue.Appearance.HairColor = "blue"
				checkPortraitEdits(t, "blue", baseline, decodeFounderIllustration(t, blue), func(at image.Point) bool {
					return inScalp(at, features) || insidePortraitContour(at, features.existing)
				})

				withoutScar := look
				withScar := withoutScar
				withScar.Appearance.Scar = true
				legacy := look
				legacy.Appearance.Face = "scarred"
				scarred := decodeFounderIllustration(t, withScar)
				checkPortraitEdits(t, "scar", baseline, scarred, func(at image.Point) bool {
					return at.In(image.Rectangle{Min: features.cheek.Sub(image.Pt(0, 12)), Max: features.cheek.Add(image.Pt(16, 28))})
				})
				legacyImage := decodeFounderIllustration(t, legacy)
				for y := range scarred.Bounds().Dy() {
					for x := range scarred.Bounds().Dx() {
						if legacyImage.At(x, y) != scarred.At(x, y) {
							t.Fatal("legacy scar differs from the independent scar setting")
						}
					}
				}
			})
		}
	}
}

func TestIllustratedFounderFacialHairStyle(t *testing.T) {
	draft, err := founder.DefaultDraft(founder.Fighter)
	if err != nil {
		t.Fatal(err)
	}
	look := draft.VisualIdentity()
	look.Gender = founder.Male
	baseline := decodeFounderIllustration(t, look)
	for _, style := range []string{"clean", "moustache"} {
		edited := look
		edited.Appearance.FacialHair = style
		features := founderLandmarks[portraitKey{look.Ancestry, look.Gender}]
		checkPortraitEdits(t, style, baseline, decodeFounderIllustration(t, edited), func(at image.Point) bool {
			return at.In(features.jaw) && !inScalp(at, features)
		})
	}
	look.Gender = founder.Female
	baseline = decodeFounderIllustration(t, look)
	features := founderLandmarks[portraitKey{look.Ancestry, look.Gender}]
	look.Appearance.FacialHair = "beard"
	checkPortraitEdits(t, "beard", baseline, decodeFounderIllustration(t, look), func(at image.Point) bool {
		return at.In(features.jaw) && !inScalp(at, features)
	})
}

func decodeFounderIllustration(t *testing.T, look founder.VisualIdentity) image.Image {
	t.Helper()
	data, err := DetailedFounderPortrait(look)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

func checkPortraitEdits(t *testing.T, edit string, baseline, edited image.Image, allowed func(image.Point) bool) {
	t.Helper()
	if edited.Bounds() != baseline.Bounds() {
		t.Fatalf("%s changed the canvas dimensions", edit)
	}
	changed := 0
	for y := range baseline.Bounds().Dy() {
		for x := range baseline.Bounds().Dx() {
			if edited.At(x, y) == baseline.At(x, y) {
				continue
			}
			if !allowed(image.Pt(x, y)) {
				t.Fatalf("%s changed pixels outside its mask at (%d,%d)", edit, x, y)
			}
			changed++
		}
	}
	if changed < 15 {
		t.Fatalf("%s changed only %d pixels", edit, changed)
	}
}
