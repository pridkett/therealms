package westgateui

import (
	"bytes"
	"testing"

	"github.com/pridkett/therealms/internal/founder"
)

func TestFounderPortraitUsesTheSelectedAppearanceAndKit(t *testing.T) {
	base := founder.Appearance{Face: "broad", Palette: "river"}
	portrait, err := FounderPortrait(founder.Fighter, founder.Human, "sword-and-shield", base)
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct {
		name       string
		ancestry   founder.Ancestry
		kit        string
		appearance founder.Appearance
	}{
		{"face", founder.Human, "sword-and-shield", founder.Appearance{Face: "scarred", Palette: "river"}},
		{"palette", founder.Human, "sword-and-shield", founder.Appearance{Face: "broad", Palette: "ember"}},
		{"weapon", founder.Human, "axe-and-shield", base},
		{"ancestry", founder.Dwarf, "sword-and-shield", base},
		{"Tiefling", founder.Tiefling, "sword-and-shield", base},
		{"Gnome", founder.Gnome, "sword-and-shield", base},
		{"Half-Elf", founder.HalfElf, "sword-and-shield", base},
		{"Half-Orc", founder.HalfOrc, "sword-and-shield", base},
	} {
		t.Run(variant.name, func(t *testing.T) {
			changed, err := FounderPortrait(founder.Fighter, variant.ancestry, variant.kit, variant.appearance)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Equal(changed, portrait) {
				t.Fatalf("selecting a different %s did not change the preview", variant.name)
			}
		})
	}
}
