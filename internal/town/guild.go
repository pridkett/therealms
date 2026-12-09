package town

import (
	"errors"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/founder"
)

const MaxMasterSchools = 2

var (
	ErrGuildPrerequisite = errors.New("finish the preceding guild upgrade before funding this project")
	ErrSchoolSlots       = errors.New("all master-school slots are already in use or funded")
)

func (s State) GuildCeiling() int {
	switch {
	case slices.Contains(s.Completed, "guild-mastery"):
		return founder.MaximumLevel
	case slices.Contains(s.Completed, "guild-academy"):
		return 12
	case slices.Contains(s.Completed, "guild-extension"):
		return 8
	default:
		return 4
	}
}

func (s State) HasSchool(d founder.Discipline) bool {
	return slices.Contains(s.Completed, "school-"+string(d))
}

func (s State) SchoolSlots() int {
	used := 0
	for _, id := range s.Completed {
		if strings.HasPrefix(id, "school-") {
			used++
		}
	}
	for _, pending := range s.Queue {
		if strings.HasPrefix(pending.Project.ID, "school-") {
			used++
		}
	}
	return max(0, MaxMasterSchools-used)
}

func (s State) checkGuildProject(id string) error {
	switch id {
	case "guild-academy":
		if s.GuildCeiling() < 8 {
			return ErrGuildPrerequisite
		}
	case "guild-mastery":
		if s.GuildCeiling() < 12 {
			return ErrGuildPrerequisite
		}
	default:
		if strings.HasPrefix(id, "school-") {
			if s.GuildCeiling() < 12 {
				return ErrGuildPrerequisite
			}
			if s.SchoolSlots() == 0 {
				return ErrSchoolSlots
			}
		}
	}
	return nil
}
