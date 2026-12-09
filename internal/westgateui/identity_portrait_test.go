package westgateui

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/png"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestFounderPortraitsShareSavedIdentity(t *testing.T) {
	draft, err := founder.DefaultDraft(founder.Fighter)
	if err != nil {
		t.Fatal(err)
	}
	for _, render := range []struct {
		name string
		draw func(founder.VisualIdentity) ([]byte, error)
		size image.Point
	}{
		{"illustrated", DetailedFounderPortrait, image.Pt(390, 406)},
		{"tactical", FounderSpritePortrait, image.Pt(120, 120)},
	} {
		t.Run(render.name, func(t *testing.T) {
			seen := make(map[[32]byte]founder.VisualIdentity)
			for _, option := range founder.Ancestries() {
				for _, gender := range founder.Genders() {
					look := draft.VisualIdentity()
					look.Ancestry, look.Gender = option.ID, gender
					data, err := render.draw(look)
					if err != nil {
						t.Fatalf("%s %s: %v", gender, option.ID, err)
					}
					frame, err := png.Decode(bytes.NewReader(data))
					if err != nil || frame.Bounds().Size() != render.size {
						t.Fatalf("%s %s: expected image %v, %v", gender, option.ID, render.size, err)
					}
					id := sha256.Sum256(data)
					if prior, ok := seen[id]; ok {
						t.Fatalf("%s %s matched %s %s", gender, option.ID, prior.Gender, prior.Ancestry)
					}
					seen[id] = look
				}
			}
			current := draft.VisualIdentity()
			current.Gender = founder.DefaultGender
			want, err := render.draw(current)
			if err != nil {
				t.Fatal(err)
			}
			legacy := current
			legacy.Gender = ""
			got, err := render.draw(legacy)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("legacy gender changed the default look: %v", err)
			}
			changes := []string{"face", "palette"}
			if render.name == "tactical" {
				changes = append(changes, "weapon", "kit")
			}
			for _, changed := range changes {
				variant := current
				switch changed {
				case "face":
					variant.Appearance.Face = "scarred"
				case "palette":
					variant.Appearance.Palette = "forest"
				case "weapon":
					variant.WeaponID, variant.WeaponSeed = founder.LamplightersBow, 213
				case "kit":
					// The fighter's first default kit includes a shield.
					variant.KitID = ""
				}
				got, err := render.draw(variant)
				if err != nil || bytes.Equal(got, want) {
					t.Errorf("%s had no visible effect: %v", changed, err)
				}
			}
		})
	}
}
