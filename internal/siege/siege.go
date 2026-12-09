// Package siege keeps elapsed supplied time separate from calendar time.
package siege

import (
	"errors"
	"time"

	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

const DefaultDays = 7

var (
	ErrSite     = errors.New("move your army outside a discovered settlement before declaring a siege")
	ErrClock    = errors.New("the siege has not earned its required supplied days")
	ErrEnded    = errors.New("that siege has ended or entered a decisive engagement")
	ErrWagon    = errors.New("dispatch siege supplies in an empty wagon at your home town")
	ErrDuration = errors.New("choose a siege duration between 1 and 30 campaign days")
)

type Phase string

const (
	Maintaining Phase = "maintaining"
	Dry         Phase = "supply_interrupted"
	Ready       Phase = "can_storm"
	Storming    Phase = "storming"
	Relief      Phase = "relief_battle"
	Lifted      Phase = "lifted"
	Conquered   Phase = "conquered"
	Held        Phase = "defender_held"
)

type State struct {
	PausedFunding time.Duration `json:"carried_supply_time,omitempty"`
	TownOrigin    string        `json:"settlement_origin_id"`
	ID            string        `json:"id"`
	Attacker      string        `json:"attacker_id"`
	Defender      string        `json:"defender_id"`
	Town          string        `json:"settlement"`
	TownAt        travel.Hex    `json:"town_hex"`
	Camp          travel.Hex    `json:"siege_hex"`
	Army          string        `json:"army_id"`
	Begun         time.Time     `json:"declared_at"`
	Phase         Phase         `json:"phase"`
	Required      time.Duration `json:"required_supplied_time"`
	Supported     time.Duration `json:"confirmed_supplied_time"`
	FundedUntil   time.Time     `json:"paid_through,omitempty"`
	Checkpoint    time.Time     `json:"elapsed_checkpoint"`
	Battle        string        `json:"battle_id,omitempty"`
}

func (s State) Active() bool {
	return s.Phase != Lifted && s.Phase != Conquered && s.Phase != Held
}

func (s State) Due() time.Time {
	if s.Phase == Maintaining {
		return s.FundedUntil
	}
	return time.Time{}
}

func (s State) Progress(now time.Time) time.Duration {
	if s.Phase != Maintaining {
		return s.Supported
	}
	return min(s.Required, s.Supported+max(0, minTime(now, s.FundedUntil).Sub(s.Checkpoint)))
}

func (s State) Earliest(now time.Time) time.Time {
	return now.Add(max(0, s.Required-s.Progress(now)))
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// FundDay reserves one interval up front, under the army's current headcount.
func (s *State) FundDay(at time.Time, formations int, grain *int) {
	if !s.FundedUntil.IsZero() || s.Supported >= s.Required || (s.Phase != Maintaining && s.Phase != Dry) {
		return
	}
	s.Checkpoint = at
	if formations < 1 || *grain < formations {
		s.Phase = Dry
		return
	}
	*grain -= formations
	s.Phase = Maintaining
	s.FundedUntil = at.Add(min(town.Day, s.Required-s.Supported))
}

// Advance commits the funded part of the elapsed interval once.
func (s *State) Advance(at time.Time) {
	if s.Phase != Maintaining || s.FundedUntil.IsZero() || at.Before(s.FundedUntil) {
		return
	}
	s.Supported = s.Progress(at)
	s.Checkpoint = s.FundedUntil
	s.FundedUntil = time.Time{}
	if s.Supported >= s.Required {
		s.Phase = Ready
	}
}

// Pause preserves progress at an actual interruption or battle.
func (s *State) Pause(at time.Time, phase Phase) {
	if phase == Relief {
		s.PausedFunding = max(0, s.FundedUntil.Sub(at))
	}
	s.Supported = s.Progress(at)
	s.Checkpoint = at
	s.FundedUntil = time.Time{}
	s.Phase = phase
}

// Resume uses any grain already committed before a relief battle.
func (s *State) Resume(at time.Time, formations int, grain *int) {
	s.Checkpoint = at
	if s.Supported >= s.Required {
		s.Phase = Ready
	} else if s.PausedFunding > 0 {
		s.Phase = Maintaining
		s.FundedUntil = at.Add(s.PausedFunding)
	} else {
		s.Phase = Dry
		s.FundDay(at, formations, grain)
	}
	s.PausedFunding = 0
}
