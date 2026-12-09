package founder

type Gender string

const (
	Female Gender = "female"
	Male   Gender = "male"

	// DefaultGender supplies the presentation for characters saved before the
	// game stored this choice.
	DefaultGender = Female
)

func Genders() []Gender { return []Gender{Female, Male} }

func (g Gender) Effective() Gender {
	if g == "" {
		return DefaultGender
	}
	return g
}

func (g Gender) Label() string {
	switch g.Effective() {
	case Female:
		return "Female"
	case Male:
		return "Male"
	default:
		return ""
	}
}

// VisualIdentity describes the same adventurer in either portrait or map art.
type VisualIdentity struct {
	Class      Class
	Ancestry   Ancestry
	Gender     Gender
	KitID      string
	ArmorID    string
	Shield     *bool
	WeaponID   string
	WeaponSeed int64
	Appearance Appearance
}

func (d Draft) VisualIdentity() VisualIdentity {
	look := VisualIdentity{Class: d.Class, Ancestry: d.Ancestry, Gender: d.Gender.Effective(),
		KitID: d.KitID, Appearance: d.Appearance}
	for _, kit := range Kits(d.Class) {
		if kit.ID == d.KitID {
			look.WeaponID = kit.Weapon.ID
			break
		}
	}
	return look
}

func (h Hero) VisualIdentity() VisualIdentity {
	shield := h.Gear.Shield
	look := VisualIdentity{Class: h.Class, Ancestry: h.Ancestry, Gender: h.Gender.Effective(),
		KitID: h.Gear.ID, ArmorID: h.Gear.Armor.ID, Shield: &shield,
		WeaponID: h.EquippedWeapon().ID, Appearance: h.Appearance}
	if h.Readied != nil {
		look.WeaponSeed = h.Readied.Seed
	}
	return look
}
