package expedition

// The relief crew occupies the same squares and uses the same combat IDs
// as the original pruners. Never use a transient actor ID as a social ID.
func OrchardNPCID(actor string, relief bool) string {
	switch actor {
	case "orchard-keeper":
		return "keeper-halwen"
	case "pruner-1", "pruner-2":
		if relief {
			return "relief-" + actor
		}
		return "orchard-" + actor
	}
	return ""
}
