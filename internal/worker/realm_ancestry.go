package worker

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/founder"
)

func realmAncestries(setting string) ([]founder.AncestryOption, error) {
	catalog := founder.Ancestries()
	if strings.TrimSpace(setting) == "" {
		return catalog, nil
	}
	wanted := make(map[founder.Ancestry]bool)
	for _, item := range strings.Split(setting, ",") {
		id := founder.Ancestry(strings.TrimSpace(item))
		if !includesAncestry(catalog, id) {
			return nil, fmt.Errorf("REALMS_ALLOWED_ANCESTRIES: unknown ancestry %q", id)
		}
		wanted[id] = true
	}
	return slices.DeleteFunc(catalog, func(option founder.AncestryOption) bool { return !wanted[option.ID] }), nil
}

func includesAncestry(catalog []founder.AncestryOption, id founder.Ancestry) bool {
	return slices.ContainsFunc(catalog, func(option founder.AncestryOption) bool { return option.ID == id })
}

func (s *store) playableAncestries() []founder.AncestryOption {
	if len(s.ancestries) == 0 {
		return founder.Ancestries()
	}
	return s.ancestries
}

func (s *store) newHeroAncestry() founder.Ancestry {
	// Catalog order keeps the standard human preset on realms that offer it.
	return s.playableAncestries()[0].ID
}
