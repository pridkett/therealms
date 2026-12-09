package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

var (
	errInstructionGuild    = errors.New("visit an owned or allied guildhall before training")
	errInstructionTuition  = errors.New("the sponsoring town cannot pay the tuition from gold above its reserve")
	errInstructionTeaching = errors.New("training is unavailable at this guild")
)

type instructionState struct {
	company  founder.State
	hall     town.State
	payer    town.State
	hallKey  founder.Key
	payerKey founder.Key
	hasPayer bool
	view     world.GuildInstruction
}

func loadInstruction(ctx context.Context, tx *sql.Tx, scope world.Scope) (instructionState, error) {
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return instructionState{}, err
	}
	venue, err := guildHere(ctx, tx, scope, location)
	if err != nil {
		return instructionState{}, err
	}
	view := world.GuildInstruction{Schools: []founder.School{}, Lessons: []world.GuildLesson{}}
	if venue.host.ID == "" {
		return instructionState{view: view}, nil
	}
	company, err := founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return instructionState{}, err
	}
	if !company.Confirmed || company.Town == nil {
		return instructionState{view: view}, nil
	}
	payerKey, controls, err := tradeTown(ctx, tx, scope)
	if err != nil {
		return instructionState{}, err
	}
	var payer town.State
	if controls {
		payer, err = loadTown(ctx, tx, payerKey)
		if err != nil {
			return instructionState{}, err
		}
	}
	hallKey := founder.Key{WorldID: scope.WorldID, RulerID: venue.origin}
	hall, err := loadTown(ctx, tx, hallKey)
	if err != nil {
		return instructionState{}, err
	}
	view.Town, view.Hall, view.Sponsor = venue.town, &venue.host, payer.Name
	view.Gold, view.Ceiling, view.Slots = max(0, payer.Stores.Gold-payer.Reserves.Gold), hall.GuildCeiling(), hall.SchoolSlots()
	view.Revision = company.Revision
	for _, school := range founder.Schools() {
		if hall.HasSchool(school.Discipline) {
			view.Schools = append(view.Schools, school)
		}
	}
	for _, hero := range company.Heroes {
		view.Lessons = append(view.Lessons, lessonAt(hero, hall, view.Gold, view.Schools))
	}
	return instructionState{company: company, hall: hall, payer: payer, hallKey: hallKey, payerKey: payerKey, hasPayer: controls, view: view}, nil
}

func lessonAt(hero founder.Hero, hall town.State, gold int, schools []founder.School) world.GuildLesson {
	lesson := world.GuildLesson{Hero: hero, Ready: hero.ReadyToTrain()}
	for _, school := range schools {
		if hero.CanInduct(school.Discipline) {
			lesson.Inductions = append(lesson.Inductions, school)
		}
	}
	if hero.Level >= founder.MaximumLevel {
		lesson.Unavailable = "This adventurer has reached maximum base level."
		return lesson
	}
	lesson.NextLevel = hero.Level + 1
	lesson.MinimumXP, lesson.Tuition, lesson.HPGain = founder.MinimumExperience(lesson.NextLevel), hero.Tuition(), hero.TrainingGain()
	lesson.ProficiencyGain = founder.ProficiencyAtLevel(lesson.NextLevel) - founder.ProficiencyAtLevel(hero.Level)
	if hero.Specialty != nil {
		lesson.NextRank = min(founder.MaxSchoolRank, hero.Specialty.Rank+1)
	}
	switch {
	case hero.Condition() != founder.Conscious:
		lesson.Unavailable = "The adventurer must be conscious to train."
	case hero.Specialty != nil && !hall.HasSchool(hero.Specialty.Discipline):
		lesson.Unavailable = "This adventurer must visit a guild teaching their permanent specialty."
	case lesson.NextLevel > hall.GuildCeiling():
		lesson.Unavailable = fmt.Sprintf("The instructors here teach through level %d.", hall.GuildCeiling())
	case !lesson.Ready:
		lesson.Unavailable = fmt.Sprintf("Training requires %d total XP.", lesson.MinimumXP)
	case lesson.Tuition > gold:
		lesson.Unavailable = errInstructionTuition.Error()
	}
	return lesson
}

func (s *store) guildInstruction(ctx context.Context, scope world.Scope) (world.GuildInstruction, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.GuildInstruction{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.GuildInstruction{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.GuildInstruction{}, err
	}
	guild, err := loadInstruction(ctx, tx, scope)
	if err != nil {
		return world.GuildInstruction{}, err
	}
	return guild.view, tx.Commit()
}

func (s *store) orderInstruction(ctx context.Context, req world.InstructionOrder) (world.InstructionReceipt, error) {
	payload := struct {
		world.InstructionOrder
		Family string `json:"family"`
	}{req, "guild_instruction"}
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.InstructionReceipt, error) {
			if err := ensureDuelRosterFree(ctx, tx, scope); err != nil {
				return world.InstructionReceipt{}, err
			}
			guild, err := loadInstruction(ctx, tx, scope)
			if err != nil {
				return world.InstructionReceipt{}, err
			}
			if guild.view.Hall == nil {
				return world.InstructionReceipt{}, errInstructionGuild
			}
			if guild.company.Revision != req.Revision {
				return world.InstructionReceipt{}, founder.ErrRevision
			}
			index := slices.IndexFunc(guild.company.Heroes, func(h founder.Hero) bool { return h.ID == req.HeroID })
			if index < 0 {
				return world.InstructionReceipt{}, founder.ErrTraining
			}
			hero := guild.company.Heroes[index]
			quote := guild.view.Lessons[index]
			paid := 0
			var updated founder.Hero
			switch req.Action {
			case "train":
				if quote.Unavailable != "" {
					return world.InstructionReceipt{}, fmt.Errorf("%w: %s", errInstructionTeaching, quote.Unavailable)
				}
				updated, err = hero.Train()
				if err == nil {
					err = payTuition(ctx, tx, guild, quote.Tuition)
				}
				paid = quote.Tuition
			case "induct":
				if !guild.hall.HasSchool(req.Discipline) {
					return world.InstructionReceipt{}, fmt.Errorf("%w: the guild does not teach that discipline", errInstructionTeaching)
				}
				updated, err = hero.Induct(req.Discipline)
			default:
				return world.InstructionReceipt{}, errInput
			}
			if err != nil {
				return world.InstructionReceipt{}, err
			}
			guild.company.Heroes[index] = updated
			if _, err := founder.Save(ctx, tx, founderRuler(scope), guild.company); err != nil {
				return world.InstructionReceipt{}, err
			}
			next, err := loadInstruction(ctx, tx, scope)
			return world.InstructionReceipt{CommandID: req.CommandID, Paid: paid, Guild: next.view}, err
		})
}

func payTuition(ctx context.Context, tx *sql.Tx, guild instructionState, amount int) error {
	if !guild.hasPayer {
		return errInstructionTuition
	}
	cost := town.Goods{Gold: amount}
	if err := guild.payer.Debit(cost); err != nil {
		return errInstructionTuition
	}
	if err := saveTown(ctx, tx, guild.payerKey, guild.payer); err != nil {
		return err
	}
	if guild.hallKey != guild.payerKey {
		guild.hall.Credit(cost)
		return saveTown(ctx, tx, guild.hallKey, guild.hall)
	}
	return nil
}
