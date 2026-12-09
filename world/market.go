package world

import (
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
)

const (
	OldMarchMarket = "old-march-market"
	LanternAbbey   = "lantern-abbey"
)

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
