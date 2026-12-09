package founder

const (
	MillwrightHook  = "millwright-hook"
	LamplightersBow = "lamplighters-bow"
	ReedSling       = "reed-sling"
)

// ReadiedGear pins the recovered object's identity and rules in the roster.
type ReadiedGear struct {
	Instance string `json:"instance"`
	Seed     int64  `json:"seed"`
	Weapon   Weapon `json:"weapon"`
	Aim      int    `json:"aim,omitempty"`
	Damage   int    `json:"damage,omitempty"`
}

type Enchantment struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type EquipmentSpec struct {
	Weapon    Weapon        `json:"weapon"`
	Signature string        `json:"signature,omitempty"`
	Choices   []Enchantment `json:"choices"`
}

func RecoveredEquipment(id string) (EquipmentSpec, bool) {
	var weapon Weapon
	var signature string
	switch id {
	case MillwrightHook:
		weapon = Weapon{ID: id, Name: "Millwright's hook", Ability: Strength, DamageSides: 6, DamageAbility: true, AP: 3, Range: 2}
		signature = "Strike from two squares along a clear line."
	case LamplightersBow:
		weapon = Weapon{ID: id, Name: "Lamplighter's bow", Ability: Dexterity, DamageSides: 6, DamageAbility: true, AP: 4, Range: 6, Ammunition: "arrow"}
		signature = "Once per encounter, kindle an arrow for a fire shot. Occupies both hands."
	case ReedSling:
		weapon = Weapon{ID: id, Name: "Reed sling", Ability: Dexterity, DamageSides: 4, DamageAbility: true, AP: 3, Range: 4}
	default:
		return EquipmentSpec{}, false
	}
	return EquipmentSpec{Weapon: weapon, Signature: signature, Choices: []Enchantment{
		{ID: "true-line", Name: "True line", Description: "+1 aim per rank. Choose this for difficult targets."},
		{ID: "heavy-strike", Name: "Heavy strike", Description: "+1 damage per rank. Choose this for targets you already hit reliably."},
	}}, true
}

func (h Hero) EquippedWeapon() Weapon {
	if h.Readied != nil {
		return h.Readied.Weapon
	}
	return h.Gear.Weapon
}

func (h Hero) EquippedShield() bool {
	return h.Gear.Shield && h.EquippedWeapon().ID != LamplightersBow
}
