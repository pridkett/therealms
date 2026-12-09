// Package civic records changes to settlements and cohorts displaced by war.
package civic

import (
	"errors"
	"time"

	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

var (
	ErrControl    = errors.New("the current town controller must give this civic order")
	ErrDemolition = errors.New("the town has no demolition work available for that order")
	ErrRefugees   = errors.New("there are no arriving households available for this decision")
)

type Phase string

const (
	Occupied Phase = "occupied"
	Burning  Phase = "burning"
	Paused   Phase = "paused"
	Retained Phase = "retained"
	Ruins    Phase = "ruins"
)

type Occupation struct {
	Origin     string        `json:"settlement_origin_id"`
	Controller string        `json:"controller_id"`
	Previous   string        `json:"prior_controller_id"`
	Name       string        `json:"name"`
	At         travel.Hex    `json:"at"`
	Phase      Phase         `json:"phase"`
	Stage      int           `json:"demolition_stage"`
	Damage     []string      `json:"damaged_buildings"`
	NextLoss   time.Time     `json:"next_loss,omitempty"`
	Remaining  time.Duration `json:"time_remaining_when_paused,omitempty"`
	Rebels     int           `json:"rebel_households,omitempty"`
	Battle     string        `json:"intervening_battle_id,omitempty"`
	History    []Loss        `json:"losses"`
}

type Loss struct {
	At         time.Time `json:"at"`
	Households int       `json:"displaced_households"`
	Buildings  []string  `json:"buildings"`
}

func (st *Occupation) Continue(at time.Time) error {
	if st.Phase == Ruins || st.Phase == Burning || st.Battle != "" {
		return ErrDemolition
	}
	if st.Remaining <= 0 {
		st.Remaining = town.Day
	}
	st.Phase, st.NextLoss = Burning, at.Add(st.Remaining)
	st.Remaining = 0
	return nil
}
func (st *Occupation) Pause(at time.Time, battle string) {
	if st.Phase == Burning {
		st.Remaining = max(0, st.NextLoss.Sub(at))
		st.NextLoss = time.Time{}
		st.Phase = Paused
	}
	st.Battle = battle
}
func (st *Occupation) Keep(at time.Time) error {
	if st.Phase == Ruins || st.Battle != "" {
		return ErrDemolition
	}
	st.Pause(at, "")
	st.Phase = Retained
	return nil
}

type RefugeeStatus string

const (
	Travelling  RefugeeStatus = "traveling"
	Waiting     RefugeeStatus = "awaiting_admission"
	Sheltered   RefugeeStatus = "settled"
	Stranded    RefugeeStatus = "stranded"
	LocalRebels RefugeeStatus = "local_rebels"
)

type Refugees struct {
	ID         string        `json:"id"`
	Origin     string        `json:"origin_settlement"`
	Source     string        `json:"origin_name"`
	Former     string        `json:"former_controller_id"`
	At         travel.Hex    `json:"departure_hex"`
	Households int           `json:"households"`
	Status     RefugeeStatus `json:"status"`
	Host       string        `json:"destination_town_origin,omitempty"`
	Rejected   []string      `json:"previous_destinations,omitempty"`
	Arrive     time.Time     `json:"arrival,omitempty"`
	Friendly   bool          `json:"friendly_terms"`
}

func (r Refugees) Cost() town.Goods {
	grain := r.Households * 2
	if r.Friendly {
		grain = r.Households
	}
	return town.Goods{Grain: grain, Timber: (r.Households + 2) / 3}
}
