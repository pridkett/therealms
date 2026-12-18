package world

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

const (
	OldMarchMarket = "old-march-market"
	LanternAbbey   = "lantern-abbey"
	marchMarket    = "march-market-"
)

// MarchMarketID names the generated market hub with this number. The March
// road grows one every frontier.HubSpacing hexes east: March Market 2 stands
// at 24,0.
func MarchMarketID(number int) string { return fmt.Sprintf("%s%d", marchMarket, number) }

// MarchMarketNumber reads a generated market hub's number from its ID.
func MarchMarketNumber(id string) (int, bool) {
	digits, found := strings.CutPrefix(id, marchMarket)
	number, err := strconv.Atoi(digits)
	return number, found && err == nil && number >= 2 && number <= 1000
}

// MarchMarketAt is where a generated market hub stands.
func MarchMarketAt(number int) travel.Hex { return travel.Hex{Q: frontier.HubSpacing * (number - 1)} }

// IsNeutralMarket reports whether an ID is a market no ruler owns.
func IsNeutralMarket(id string) bool {
	_, hub := MarchMarketNumber(id)
	return id == OldMarchMarket || id == LanternAbbey || hub
}

type MarketPrice struct {
	Good string `json:"good"`
	Ask  int    `json:"ask_gold,omitempty"`
	Bid  int    `json:"bid_gold,omitempty"`
}

type NeutralMarket struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	At     travel.Hex    `json:"at"`
	Stock  town.Goods    `json:"stock"`
	Prices []MarketPrice `json:"prices"`
	// JourneyHours is the one-way wagon time from the ruler's town over roads
	// the ruler knows; zero when no known road reaches the market.
	JourneyHours float64 `json:"journey_from_home_hours,omitempty"`
}

func (m NeutralMarket) Journey() time.Duration {
	return time.Duration(m.JourneyHours * float64(time.Hour))
}

// UnmarshalJSON accepts both previous nanosecond fields on saved receipts.
func (m *NeutralMarket) UnmarshalJSON(raw []byte) error {
	type market NeutralMarket
	data := struct {
		*market
		Nanoseconds   time.Duration `json:"journey_from_home_nanoseconds"`
		LegacyJourney time.Duration `json:"journey_from_home"`
	}{market: (*market)(m)}
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	if m.JourneyHours == 0 {
		m.JourneyHours = max(data.Nanoseconds, data.LegacyJourney).Hours()
	}
	return nil
}

// TradeTown is what the Routes screen needs to know about the ruler's
// town: its stores and building plans, so a market can say what helps.
type TradeTown struct {
	Name     string     `json:"name"`
	Stores   town.Goods `json:"stores"`
	Reserves town.Goods `json:"reserves"`
	Shortage bool       `json:"grain_shortage,omitempty"`
	// Plans are the buildings the town could fund next, in catalog order:
	// not built, not already paid for, and with any prerequisite met.
	Plans []string `json:"planned_projects,omitempty"`
}

type RoadCrisis struct {
	At         travel.Hex `json:"at"`
	Losses     int        `json:"shipments_lost"`
	Resolved   bool       `json:"resolved"`
	RepairedBy string     `json:"repaired_by,omitempty"`
	Escorts    []string   `json:"escorts,omitempty"`
	RepairCost town.Goods `json:"repair_cost"`
	AtCrossing bool       `json:"at_crossing,omitempty"`
}

type MarketPackInstall struct {
	WorldID string `json:"world_id"`
	Source  []byte `json:"source"`
}

type MarketPackVersion struct {
	Version string `json:"version"`
}

// InstallMarketPack makes a pack the one the Routes screens and trade
// letters speak from.
func (c *Client) InstallMarketPack(ctx context.Context, req MarketPackInstall) (MarketPackVersion, error) {
	var version MarketPackVersion
	err := c.call(ctx, http.MethodPost, "/v1/admin/market-pack", req, &version)
	return version, err
}

// NeutralMarketAt names the neutral market standing on a hex, if any:
// Old March Market, or a generated March Market further east.
func NeutralMarketAt(at travel.Hex) (string, bool) {
	switch {
	case at == frontier.Market:
		return OldMarchMarket, true
	case at.R == 0 && frontier.IsHub(at.Q):
		return MarchMarketID(at.Q/frontier.HubSpacing + 1), true
	}
	return "", false
}
