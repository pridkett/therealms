// Package outpost tracks settler voyages and supplied construction days.
package outpost

import (
	"errors"
	"time"

	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

const (
	RequiredDays = 7
	BundleGrain  = 4
	BundleTimber = 2
	Households   = 4
)

var (
	ErrSite       = errors.New("choose a known frontier hex with fresh water, productive land and space from existing towns")
	ErrHouseholds = errors.New("four resident households must be available before sending settlers")
	ErrStores     = errors.New("fit out settler stores in the town construction queue before sending settlers")
	ErrSupply     = errors.New("choose one or two development bundles for your own outpost")
	ErrStanding   = errors.New("the supply order requires a known route from your home town to your outpost")
)

type Purpose string

const (
	Found       Purpose = "settle"
	Wander      Purpose = "find_and_settle"
	Supply      Purpose = "supply"
	SiegeSupply Purpose = "siege_supply"
	Return      Purpose = "return_settlers"
)

type Voyage struct {
	Purpose    Purpose                   `json:"purpose"`
	Site       string                    `json:"site_id,omitempty"`
	Alternate  *travel.Hex               `json:"alternate,omitempty"`
	Started    time.Time                 `json:"dispatched_at"`
	RulerOrder int64                     `json:"ruler_order,omitempty"`
	Grain      int                       `json:"grain"`
	Timber     int                       `json:"timber"`
	Households int                       `json:"households,omitempty"`
	Residents  *town.TravelingHouseholds `json:"departing_residents,omitempty"`
}

func (v Voyage) Goods() town.Goods { return town.Goods{Grain: v.Grain, Timber: v.Timber} }

func (v Voyage) IsFounding() bool {
	return v.Purpose == Found || v.Purpose == Wander
}

type Standing struct {
	Route   []travel.Hex `json:"route"`
	Bundles int          `json:"bundles"`
}

type State struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Owner      string     `json:"ruler_id"`
	At         travel.Hex `json:"at"`
	Resource   string     `json:"resource"`
	FoundedAt  time.Time  `json:"founded_at"`
	MaturedAt  time.Time  `json:"matured_at,omitempty"`
	NextCheck  time.Time  `json:"next_supply_check,omitempty"`
	NextDay    time.Time  `json:"next_supported_day,omitempty"`
	Days       int        `json:"supported_days"`
	Households int        `json:"households"`
	Stores     town.Goods `json:"stores"`
	Standing   *Standing  `json:"standing_supply,omitempty"`
	Waiting    string     `json:"governor_status,omitempty"`
}

func (s State) Next() time.Time {
	if s.NextDay.IsZero() || (!s.NextCheck.IsZero() && s.NextCheck.Before(s.NextDay)) {
		return s.NextCheck
	}
	return s.NextDay
}

func Bundles(n int) town.Goods { return town.Goods{Grain: BundleGrain * n, Timber: BundleTimber * n} }

func (s *State) Deliver(goods town.Goods, at time.Time) {
	s.Stores.Grain += goods.Grain
	s.Stores.Timber += goods.Timber
	s.commitDay(at)
}

func (s *State) commitDay(at time.Time) {
	if !s.MaturedAt.IsZero() || !s.NextDay.IsZero() {
		return
	}
	if s.Stores.Grain < BundleGrain || s.Stores.Timber < BundleTimber {
		s.Waiting = "Development is waiting for one bundle of 4 grain and 2 timber."
		return
	}
	s.Stores.Grain -= BundleGrain
	s.Stores.Timber -= BundleTimber
	s.Waiting = ""
	s.NextDay = at.Add(town.Day)
}

// CompleteDay finishes the already funded day once, then reserves the next one.
func (s *State) CompleteDay(at time.Time) bool {
	if s.NextDay.IsZero() || !s.NextDay.Equal(at) || !s.MaturedAt.IsZero() {
		return false
	}
	s.Days++
	s.NextDay = time.Time{}
	if s.Days >= RequiredDays {
		s.MaturedAt = at
		s.Waiting = ""
		return true
	}
	s.commitDay(at)
	return false
}
