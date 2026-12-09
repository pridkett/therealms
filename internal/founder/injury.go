package founder

type Condition string

const (
	Conscious   Condition = "conscious"
	Unconscious Condition = "unconscious"
	Dying       Condition = "dying"
	Dead        Condition = "dead"
	Gone        Condition = "gone"
)

func Injury(hp int, stabilized, destroyed bool) Condition {
	switch {
	case destroyed:
		return Gone
	case hp > 0:
		return Conscious
	case hp <= -10:
		return Dead
	case hp == 0 || stabilized:
		return Unconscious
	default:
		return Dying
	}
}

func (h Hero) Condition() Condition {
	return Injury(h.HP, h.Stabilized, h.Destroyed)
}
