package founder

import "fmt"

// Add keeps fractional encounter awards exact across party sizes.
func (x Experience) Add(y Experience) Experience {
	a, b := max(1, x.Denominator), max(1, y.Denominator)
	divisor := gcdExperience(a, b)
	numerator := x.Numerator*(b/divisor) + y.Numerator*(a/divisor)
	denominator := (a / divisor) * b
	divisor = gcdExperience(numerator, denominator)
	return Experience{Numerator: numerator / divisor, Denominator: denominator / divisor}
}

func gcdExperience(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return max(a, 1)
}

func (x Experience) String() string {
	if x.Denominator < 2 {
		return fmt.Sprint(x.Numerator)
	}
	return fmt.Sprintf("%d/%d", x.Numerator, x.Denominator)
}
