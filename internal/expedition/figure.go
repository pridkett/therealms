package expedition

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sync"

	"github.com/pridkett/therealms/art"
	"regexp"
	"slices"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/founder"
)

// figureWeapons are the things a figure's hands can hold: every weapon the
// founders' battle figure knows how to draw.
var figureWeapons = []string{"unarmed", "shortbow", founder.LamplightersBow, "sword", "rapier", "dagger",
	"axe", "mace", "spark", "thorn", "quarterstaff", founder.MillwrightHook, founder.ReedSling}

var cloakColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// FigureLook turns a pack's figure into the look the battle figure draws.
func FigureLook(f content.Figure) (founder.VisualIdentity, error) {
	class := founder.Class(f.Class)
	if !slices.ContainsFunc(founder.Classes(), func(c founder.ClassOption) bool { return c.ID == class }) {
		return founder.VisualIdentity{}, fmt.Errorf("figure class %q is not a founder class", f.Class)
	}
	ancestry := founder.Ancestry(f.Ancestry)
	if !slices.ContainsFunc(founder.Ancestries(), func(a founder.AncestryOption) bool { return a.ID == ancestry }) {
		return founder.VisualIdentity{}, fmt.Errorf("figure ancestry %q is not a founder ancestry", f.Ancestry)
	}
	gender := founder.Gender(f.Gender)
	if f.Gender != "" && !slices.Contains(founder.Genders(), gender) {
		return founder.VisualIdentity{}, fmt.Errorf("figure gender %q is unknown", f.Gender)
	}
	kits := founder.Kits(class)
	kit := kits[0]
	if f.Kit != "" {
		i := slices.IndexFunc(kits, func(k founder.Kit) bool { return k.ID == f.Kit })
		if i < 0 {
			return founder.VisualIdentity{}, fmt.Errorf("figure kit %q is not a %s kit", f.Kit, f.Class)
		}
		kit = kits[i]
	}
	weapon := kit.Weapon.ID
	if f.Weapon != "" {
		if !slices.Contains(figureWeapons, f.Weapon) {
			return founder.VisualIdentity{}, fmt.Errorf("figure weapon %q cannot be drawn", f.Weapon)
		}
		weapon = f.Weapon
	}
	if f.Armor != "" && !slices.Contains([]string{"chain-shirt", "leather", "robes"}, f.Armor) {
		return founder.VisualIdentity{}, fmt.Errorf("figure armor %q is unknown", f.Armor)
	}
	if f.Cloak != "" && !slices.Contains(founder.Palettes(), f.Cloak) && !cloakColour.MatchString(f.Cloak) {
		return founder.VisualIdentity{}, fmt.Errorf("figure cloak %q is neither a palette nor a #rrggbb colour", f.Cloak)
	}
	if f.Faces != "" && f.Faces != "east" && f.Faces != "west" {
		return founder.VisualIdentity{}, fmt.Errorf("figure faces %q; it may face east or west", f.Faces)
	}
	parts, err := PeopleKit()
	if err != nil {
		return founder.VisualIdentity{}, err
	}
	for _, part := range []struct {
		name  string
		names []string
	}{{f.Held, parts.Held}, {f.Head, parts.Head}} {
		if part.name != "" && !slices.Contains(part.names, part.name) {
			return founder.VisualIdentity{}, fmt.Errorf("figure part %q is not in the people kit", part.name)
		}
	}
	for _, piece := range f.Worn {
		if !slices.Contains(parts.Body, piece) {
			return founder.VisualIdentity{}, fmt.Errorf("figure piece %q is not in the people kit", piece)
		}
	}
	for _, choice := range []struct {
		value   string
		allowed []string
	}{{f.Hair, founder.HairColors()}, {f.Face, founder.FaceShapes()}, {f.FacialHair, founder.FacialHairStyles()}} {
		if choice.value != "" && !slices.Contains(choice.allowed, choice.value) {
			return founder.VisualIdentity{}, fmt.Errorf("figure choice %q is not one of %v", choice.value, choice.allowed)
		}
	}
	return founder.VisualIdentity{Class: class, Ancestry: ancestry, Gender: gender.Effective(),
		KitID: kit.ID, ArmorID: f.Armor, Shield: f.Shield, WeaponID: weapon,
		Appearance: founder.Appearance{Face: f.Face, Scar: f.Scar, FacialHair: f.FacialHair,
			HairColor: f.Hair, Palette: f.Cloak}}, nil
}

// PeopleParts names the painted people kit's parts, in the order of their cells.
type PeopleParts struct {
	Format string            `json:"format"`
	Held   []string          `json:"held"`
	Head   []string          `json:"head"`
	Body   []string          `json:"body"`
	Cloth  []string          `json:"cloth"`
	Fit    map[string]KitFit `json:"fit"`
}

// KitFit says where a worn piece sits on a 128-pixel hero: its painted
// outline scaled to Width, its top or bottom at that height, centred at
// 64 + DX. Open pieces show the face through their dark inside.
type KitFit struct {
	Width  float32 `json:"width"`
	Top    float32 `json:"top"`
	Bottom float32 `json:"bottom"`
	DX     float32 `json:"dx"`
	Open   bool    `json:"open"`
}

// PeopleKit reads the names of the painted people kit.
var PeopleKit = sync.OnceValues(func() (PeopleParts, error) {
	var kit PeopleParts
	raw, err := fs.ReadFile(art.BestiaryAssets, "bestiary/people/kit/kit.json")
	if err == nil {
		err = json.Unmarshal(raw, &kit)
	}
	if err == nil && kit.Format != "realms.people-kit.v1" {
		err = fmt.Errorf("people kit has format %q", kit.Format)
	}
	return kit, err
})

// CheckFigure reports whether a pack's figure can be drawn.
func CheckFigure(f content.Figure) error {
	_, err := FigureLook(f)
	return err
}
