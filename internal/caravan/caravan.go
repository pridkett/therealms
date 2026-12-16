// Package caravan tracks physical wagon trains and funded trade terms.
package caravan

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

const Capacity = 12

var (
	ErrRoute   = errors.New("the wagon needs a passable route from its current position")
	ErrTerms   = errors.New("choose funded trade terms from a discovered town")
	ErrVehicle = errors.New("no available empty wagon is at the shipping town")
	ErrCapture = errors.New("only a party on the same overland hex can intercept this moving caravan")
	ErrCargo   = errors.New("choose between one and twelve units of grain, timber or stone")
)

type Phase string

const (
	Available Phase = "available"
	Hauling   Phase = "carrying_trade"
	// Fetching wagons travel empty to a market to collect a paid order and
	// then haul it home.
	Fetching  Phase = "fetching_trade"
	Returning Phase = "returning"
	Surveying Phase = "surveying"
	Wandering Phase = "wandering"
	Captured  Phase = "captured"
	Stopped   Phase = "stopped"
	Settlers  Phase = "carrying_settlers"
	Supplies  Phase = "delivering_supplies"
)

type SaleStatus string

const (
	Funded      SaleStatus = "funded"
	InTransit   SaleStatus = "in_transit"
	Delivered   SaleStatus = "delivered"
	Refunded    SaleStatus = "refunded"
	Intercepted SaleStatus = "intercepted"
	Lost        SaleStatus = "lost"
)

type Cargo struct {
	Good  string `json:"good"`
	Units int    `json:"units"`
}

func (c Cargo) Valid() bool {
	return c.Units >= 1 && c.Units <= Capacity && (c.Good == "grain" || c.Good == "timber" || c.Good == "stone")
}

type Sale struct {
	ID      string       `json:"id"`
	Buyer   string       `json:"buyer_id"`
	Seller  string       `json:"seller_id"`
	Route   []travel.Hex `json:"delivery_route"`
	Town    travel.Hex   `json:"delivery_hex"`
	Cargo   Cargo        `json:"cargo"`
	Price   int          `json:"gold_per_unit"`
	Escrow  int          `json:"escrow"`
	State   SaleStatus   `json:"status"`
	Wagon   string       `json:"wagon_id,omitempty"`
	Changed time.Time    `json:"changed_at"`
}

type Wagon struct {
	Battle        string          `json:"battle_id,omitempty"`
	PausedLeg     time.Duration   `json:"remaining_crossing_time,omitempty"`
	ID            string          `json:"id"`
	Owner         string          `json:"owner_id"`
	Home          travel.Hex      `json:"home"`
	At            travel.Hex      `json:"at"`
	Phase         Phase           `json:"phase"`
	Path          []travel.Hex    `json:"route,omitempty"`
	Step          int             `json:"route_step,omitempty"`
	Next          time.Time       `json:"next_crossing,omitzero"`
	Cargo         Cargo           `json:"manifest"`
	Sale          string          `json:"sale_id,omitempty"`
	AutoReturn    bool            `json:"return_after_delivery,omitempty"`
	SeizedFreight town.Goods      `json:"seized_supplies,omitempty"`
	Voyage        *outpost.Voyage `json:"settlement_voyage,omitempty"`
}

// MaxPathHexes is the longest route a wagon takes in one order, counting the
// hex it leaves from. It reaches the second March hub with room to wind.
const MaxPathHexes = 129

func (w Wagon) Ready(at travel.Hex) bool {
	return w.Battle == "" && w.Next.IsZero() && w.Cargo.Units == 0 && w.Voyage == nil && w.SeizedFreight == (town.Goods{}) && w.At == at && w.Phase == Available
}

// ValidateRoute checks a path before dispatch or reservation. A nil known
// set permits scouting, where the destination may still be unexplored.
func ValidateRoute(region frontier.Region, from travel.Hex, path []travel.Hex, known map[travel.Hex]bool) error {
	if len(path) == 0 {
		return fmt.Errorf("%w: include the start (%d,%d) and at least one step", ErrRoute, from.Q, from.R)
	}
	if first := path[0]; first != from {
		return fmt.Errorf("%w: starts at (%d,%d), expected (%d,%d)", ErrRoute, first.Q, first.R, from.Q, from.R)
	}
	if len(path) == 1 {
		return fmt.Errorf("%w: missing a step after (%d,%d)", ErrRoute, from.Q, from.R)
	}
	if len(path) > MaxPathHexes {
		at := path[MaxPathHexes]
		return fmt.Errorf("%w: (%d,%d) exceeds the %d-hex limit", ErrRoute, at.Q, at.R, MaxPathHexes)
	}
	for _, at := range path[1:] {
		if !slices.Contains(frontier.Neighborhood(from), at) {
			return fmt.Errorf("%w: (%d,%d) is not adjacent to (%d,%d)", ErrRoute, at.Q, at.R, from.Q, from.R)
		}
		if known != nil && !known[at] {
			return fmt.Errorf("%w: scout unexplored hex (%d,%d) first", ErrRoute, at.Q, at.R)
		}
		if !region.At(at).Passable {
			return fmt.Errorf("%w: (%d,%d) is impassable", ErrRoute, at.Q, at.R)
		}
		from = at
	}
	return nil
}

func (w *Wagon) Dispatch(phase Phase, path []travel.Hex, now time.Time, region frontier.Region) error {
	if err := ValidateRoute(region, w.At, path, nil); err != nil {
		return err
	}
	w.Phase, w.Path, w.Step = phase, slices.Clone(path), 0
	w.Next = now.Add(duration(region, path[0], path[1]))
	return nil
}

func (w *Wagon) Cross(at time.Time, region frontier.Region) bool {
	w.Step++
	w.At = w.Path[w.Step]
	if w.Step == len(w.Path)-1 {
		w.Next = time.Time{}
		return true
	}
	w.Next = at.Add(duration(region, w.At, w.Path[w.Step+1]))
	return false
}

func (w *Wagon) Stop(phase Phase) {
	w.Phase, w.Path, w.Step, w.Next, w.AutoReturn = phase, nil, 0, time.Time{}, false
}

func ReturnRoute(path []travel.Hex, step int) []travel.Hex {
	reverse := slices.Clone(path[:step+1])
	slices.Reverse(reverse)
	return reverse
}

func (w Wagon) ETA(region frontier.Region) time.Time {
	if w.Next.IsZero() {
		return time.Time{}
	}
	eta := w.Next
	for i := w.Step + 2; i < len(w.Path); i++ {
		eta = eta.Add(duration(region, w.Path[i-1], w.Path[i]))
	}
	return eta
}

// Journey is how long a wagon takes to cross a whole route.
func Journey(region frontier.Region, path []travel.Hex) time.Duration {
	var total time.Duration
	for i := 1; i < len(path); i++ {
		total += duration(region, path[i-1], path[i])
	}
	return total
}

func duration(region frontier.Region, from, to travel.Hex) time.Duration {
	if region.At(from).Road && region.At(to).Road {
		return 12 * time.Hour
	}
	return 24 * time.Hour
}

func (c Cargo) Goods() (grain, timber, stone int) {
	switch c.Good {
	case "grain":
		grain = c.Units
	case "timber":
		timber = c.Units
	case "stone":
		stone = c.Units
	}
	return
}
