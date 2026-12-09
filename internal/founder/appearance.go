package founder

import "slices"

type Appearance struct {
	Face       string `json:"face"`
	Scar       bool   `json:"scar,omitempty"`
	FacialHair string `json:"facial_hair,omitempty"`
	HairColor  string `json:"hair_color,omitempty"`
	Palette    string `json:"palette"`
	Seed       uint64 `json:"seed"`
}

const naturalAppearance = "natural"

func FaceShapes() []string { return []string{"broad", "narrow", "round"} }

// Faces includes the combined scarred face used by older saves and callers.
func Faces() []string { return append(FaceShapes(), "scarred") }

func FacialHairStyles() []string {
	return []string{naturalAppearance, "clean", "moustache", "beard"}
}

func HairColors() []string {
	return []string{naturalAppearance, "black", "brown", "blond", "red", "gray", "blue", "green", "violet"}
}

func Palettes() []string { return []string{"river", "ember", "forest", "slate"} }

func (a Appearance) FaceShape() string {
	if a.Face == "" || a.Face == "scarred" {
		return "broad"
	}
	return a.Face
}

func (a Appearance) HasScar() bool { return a.Scar || a.Face == "scarred" }

func (a Appearance) EffectiveFacialHair() string {
	if a.FacialHair == "" {
		return naturalAppearance
	}
	return a.FacialHair
}

func (a Appearance) EffectiveHairColor() string {
	if a.HairColor == "" {
		return naturalAppearance
	}
	return a.HairColor
}

// Normalized separates a legacy scar from face shape for a new appearance edit.
func (a Appearance) Normalized() Appearance {
	a.Face, a.Scar = a.FaceShape(), a.HasScar()
	return a
}

func validAppearance(a Appearance) bool {
	return slices.Contains(Faces(), a.Face) &&
		slices.Contains(FacialHairStyles(), a.EffectiveFacialHair()) &&
		slices.Contains(HairColors(), a.EffectiveHairColor()) &&
		slices.Contains(Palettes(), a.Palette)
}
