package expedition

import "slices"

// Westgate is a novice site with a fixed signature drake. Field strength can
// add authored guards for novice companies. A mixed company has a veteran
// among its conscious members even when its median level is still novice.
func westgateOpposition(party []Actor) (conscious int, support int) {
	levels := make([]int, 0, len(party))
	for _, actor := range party {
		if actor.Condition() != Conscious {
			continue
		}
		level := 1
		if actor.Founder != nil {
			level = max(1, actor.Founder.Level)
		}
		levels = append(levels, level)
	}
	conscious = len(levels)
	if conscious < 5 {
		return conscious, 0
	}
	slices.Sort(levels)
	// Compare the sum of the middle levels to twice the novice ceiling so
	// even-sized rosters keep half-level medians without rounding them down.
	if levels[(conscious-1)/2]+levels[conscious/2] > 8 || levels[conscious-1] >= 11 {
		return conscious, 0
	}
	if conscious >= 9 {
		return conscious, 3
	}
	return conscious, 1
}
