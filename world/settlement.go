package world

import "github.com/pridkett/therealms/internal/travel"

const (
	SettlementTown     = "town"
	SettlementOutpost  = "outpost"
	SettlementFounding = "founding_site"
	SettlementRuins    = "ruins"

	SettlementControlled = "controlled"
	SettlementFriendly   = "friendly"
	SettlementNeutral    = "neutral"
	SettlementUnclaimed  = "unclaimed"
	SettlementReserved   = "reserved"
)

// LocalTemple addresses the town at the party's current hex. The worker still
// checks that the visitor can use the local temple when it handles each order.
const LocalTemple = "@local-town-temple"

// Settlement describes a visible site and the facilities this ruler can use
// when present. The primary seat can differ from the party's current site.
type Settlement struct {
	ID          string       `json:"id,omitempty"`
	At          travel.Hex   `json:"at"`
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`
	Relation    string       `json:"relation"`
	Resource    string       `json:"resource,omitempty"`
	Controller  *PublicRuler `json:"controller,omitempty"`
	PrimarySeat bool         `json:"primary_seat,omitempty"`
	Occupied    bool         `json:"occupied,omitempty"`
	Developing  bool         `json:"developing,omitempty"`
	Services    []string     `json:"services,omitempty"`
	Temple      bool         `json:"temple_access,omitempty"`
	Guild       bool         `json:"guild_access,omitempty"`
	Chest       bool         `json:"chest_access,omitempty"`
}
