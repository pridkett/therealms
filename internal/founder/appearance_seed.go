package founder

// WithSeed selects a reproducible face, hair color, and clothing palette from
// the shared artwork choices. The character's scar and facial hair stay put.
func (a Appearance) WithSeed(seed uint64) Appearance {
	a = a.Normalized()
	faces, hair, palettes := FaceShapes(), HairColors(), Palettes()
	a.Seed = seed
	a.Face = faces[seed%uint64(len(faces))]
	seed /= uint64(len(faces))
	a.HairColor = hair[seed%uint64(len(hair))]
	seed /= uint64(len(hair))
	a.Palette = palettes[seed%uint64(len(palettes))]
	return a
}
