package worker

import (
	"time"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

type applicant struct {
	rosterName
	Class      founder.Class      `json:"class"`
	Level      int                `json:"level"`
	Background founder.Background `json:"background"`
	Experience founder.Experience `json:"experience"`
	Scores     founder.Scores     `json:"scores"`
	Gear       struct {
		Name string `json:"name"`
	} `json:"gear"`
}

type visibleOffer struct {
	Revision int64     `json:"revision"`
	Hero     applicant `json:"hero"`
}

type recruitMCPView struct {
	Location     string        `json:"location"`
	Revision     int64         `json:"company_revision"`
	Vacancies    int           `json:"vacancies"`
	Offer        *visibleOffer `json:"offer,omitempty"`
	AtGuild      bool          `json:"at_guild"`
	CanRecruit   bool          `json:"can_recruit"`
	Company      []rosterName  `json:"company,omitempty"`
	Rerolls      *int          `json:"rerolls_remaining,omitempty"`
	NextRollover *time.Time    `json:"next_rollover,omitempty"`
}

type recruitMCPReceipt struct {
	CommandID string         `json:"command_id"`
	View      recruitMCPView `json:"view"`
}

func visibleRecruitment(v world.RecruitmentView) recruitMCPView {
	out := recruitMCPView{Location: v.Location, Revision: v.Revision, Vacancies: v.Vacancies}
	if v.Hall != nil {
		out.AtGuild, out.CanRecruit = true, v.CanRecruit
		out.Rerolls = &v.Rerolls
		reset := v.NextRollover.UTC().Truncate(time.Minute)
		out.NextRollover = &reset
		names := founder.DisplayNames{}
		for _, h := range v.Company {
			out.Company = append(out.Company, rosterName{h.ID, names.Next(h.Name)})
		}
	}
	if offer := v.Offer; offer != nil {
		h := offer.Hero
		hero := applicant{rosterName: rosterName{h.ID, h.Name}, Class: h.Class, Level: h.Level, Background: h.Background, Experience: h.Experience, Scores: h.Scores}
		hero.Gear.Name = h.Gear.Name
		out.Offer = &visibleOffer{offer.Revision, hero}
	}
	return out
}

type lessonHero struct {
	rosterName
	Class      founder.Class      `json:"class"`
	Level      int                `json:"level"`
	Experience float64            `json:"experience"`
	Specialty  *founder.Specialty `json:"specialty,omitempty"`
}

type lessonMCPView struct {
	Hero            lessonHero       `json:"hero"`
	NextLevel       int              `json:"next_level,omitempty"`
	Tuition         int              `json:"tuition,omitempty"`
	HPGain          int              `json:"hit_points_gained,omitempty"`
	ProficiencyGain int              `json:"proficiency_gained,omitempty"`
	NextRank        int              `json:"next_school_rank,omitempty"`
	Unavailable     string           `json:"unavailable,omitempty"`
	Inductions      []founder.School `json:"available_inductions,omitempty"`
}

type guildMCPView struct {
	Guidance string          `json:"guidance"`
	Town     string          `json:"town,omitempty"`
	Sponsor  string          `json:"sponsor_town,omitempty"`
	Gold     int             `json:"available_town_gold"`
	Ceiling  int             `json:"generalist_ceiling"`
	Slots    *int            `json:"master_school_slots,omitempty"`
	Schools  []string        `json:"schools"`
	Lessons  []lessonMCPView `json:"lessons"`
	Revision int64           `json:"company_revision"`
}

type guildMCPReceipt struct {
	CommandID string       `json:"command_id"`
	Paid      int          `json:"gold_paid"`
	Guild     guildMCPView `json:"guild"`
}

func visibleGuild(v world.GuildInstruction) guildMCPView {
	if v.Hall == nil {
		return guildMCPView{Guidance: "Confirm the company and visit a town with an owned or allied guildhall for instruction."}
	}
	out := guildMCPView{Town: v.Town, Sponsor: v.Sponsor, Gold: v.Gold, Ceiling: v.Ceiling, Revision: v.Revision}
	if v.Ceiling >= 12 {
		out.Slots = &v.Slots
	}
	for _, school := range v.Schools {
		out.Schools = append(out.Schools, school.Name)
	}
	out.Guidance = "Conscious adventurers who escape split expedition XP equally. Tuition comes from sponsoring town stores above the gold reserve. Party purse gold is separate and pays for temple services and duel wagers."
	names := founder.DisplayNames{}
	for _, l := range v.Lessons {
		h := l.Hero
		lesson := lessonMCPView{Hero: lessonHero{rosterName{h.ID, names.Next(h.Name)}, h.Class, h.Level, xpNumber(h.Experience), h.Specialty}, Unavailable: l.Unavailable, Inductions: l.Inductions}
		if l.NextLevel > 0 {
			lesson.NextLevel, lesson.Tuition, lesson.HPGain, lesson.ProficiencyGain = l.NextLevel, l.Tuition, l.HPGain, l.ProficiencyGain
		}
		if h.Specialty != nil && l.NextRank > h.Specialty.Rank {
			lesson.NextRank = l.NextRank
		}
		out.Lessons = append(out.Lessons, lesson)
	}
	return out
}
