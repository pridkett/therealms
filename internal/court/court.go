// Package court keeps landed reserves and forced journeys separate from the field party.
package court

import (
	"errors"
	"time"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
)

const DefaultDays = 3

var (
	ErrExile   = errors.New("the ruler's field lineup is fixed until the court holds a town again")
	ErrReserve = errors.New("choose an eligible adventurer and reach the reserve's current town")
	ErrHolding = errors.New("the court must hold the settlement for this transfer")
	ErrGrant   = errors.New("the court has no available resettlement grant for that site")
	ErrDays    = errors.New("choose a court recovery delay between 1 and 30 board days")
)

type Site struct {
	ID       string     `json:"site_id"`
	Name     string     `json:"name"`
	At       travel.Hex `json:"at"`
	Kind     string     `json:"kind"`
	Resource string     `json:"resource,omitempty"`
}

type Status string

const (
	Stationed  Status = "stationed"
	Evacuating Status = "evacuating"
	Displaced  Status = "displaced"
	Returning  Status = "returning"
)

type Reserve struct {
	Hero     founder.Hero `json:"adventurer"`
	Status   Status       `json:"status"`
	At       travel.Hex   `json:"at"`
	Site     string       `json:"station,omitempty"`
	SiteName string       `json:"station_name,omitempty"`
	GoingTo  *Site        `json:"destination,omitempty"`
	Departed time.Time    `json:"departed_at,omitempty"`
	ETA      time.Time    `json:"arrival,omitempty"`
}

type Exile struct {
	Begun       time.Time `json:"begun_at"`
	ReadyAt     time.Time `json:"resettlement_available_at"`
	ClosedAt    time.Time `json:"closed_at,omitempty"`
	TownLost    Site      `json:"town_lost"`
	GrantedSite string    `json:"granted_site,omitempty"`
	Notified    bool      `json:"ready_notice_sent"`
}

func (e Exile) Active() bool {
	return !e.Begun.IsZero() && e.ClosedAt.IsZero()
}

type State struct {
	Primary string    `json:"current_seat,omitempty"`
	Reserve []Reserve `json:"reserves"`
	Exile   Exile     `json:"exile"`
}

func (s State) Next() time.Time {
	var earliest time.Time
	if s.Exile.Active() && !s.Exile.Notified {
		earliest = s.Exile.ReadyAt
	}
	for _, r := range s.Reserve {
		if !r.ETA.IsZero() && (earliest.IsZero() || r.ETA.Before(earliest)) {
			earliest = r.ETA
		}
	}
	return earliest
}
