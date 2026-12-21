package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/travel"
)

type TradeContact struct {
	Ruler PublicRuler `json:"ruler"`
	Town  string      `json:"town"`
	At    travel.Hex  `json:"at"`
	By    string      `json:"discovered_by"`
	Seen  time.Time   `json:"observed_at"`
}

type TradeWagon struct {
	caravan.Wagon
	Crossing *CrossingProgress `json:"crossing,omitempty"`
	Reserved *caravan.Cargo    `json:"reserved_at_market,omitempty"`
	ETA      time.Time         `json:"estimated_arrival,omitzero"`
	// Name, Place and Destination say where the wagon is in words: its
	// name from the market pack, the place it stands and where it is bound.
	Name        string `json:"name,omitempty"`
	Place       string `json:"place,omitempty"`
	Destination string `json:"destination,omitempty"`
}

// Label is the wagon's name, or its ID for a wagon with none.
func (w TradeWagon) Label() string {
	if w.Name != "" {
		return w.Name
	}
	return w.ID
}

type CrossingProgress struct {
	Elapsed int64 `json:"elapsed_seconds"`
	Total   int64 `json:"total_seconds"`
}

type TradeOffer struct {
	caravan.Sale
	Needs []string `json:"needs,omitempty"`
}

type ConvoyWatch struct {
	Wagon     string     `json:"wagon_id"`
	At        travel.Hex `json:"guard_hex"`
	RetreatAt int        `json:"withdraw_at_percent"`
}

type TradeView struct {
	Markets    []NeutralMarket  `json:"neutral_markets,omitempty"`
	RoadCrisis *RoadCrisis      `json:"grain_road,omitempty"`
	Home       travel.Hex       `json:"home"`
	Watches    []ConvoyWatch    `json:"company_defense_orders"`
	Contacts   []TradeContact   `json:"contacts"`
	Wagons     []TradeWagon     `json:"wagons"`
	Offers     []TradeOffer     `json:"offers"`
	Outposts   []outpost.State  `json:"outposts"`
	Sites      []frontier.Offer `json:"eligible_frontier"`
	Sightings  []TradeWagon     `json:"wagons_on_your_hex"`
	Town       *TradeTown       `json:"town,omitempty"`
	// Text is the active market pack: every word the Routes screens say.
	Text *marketpack.Pack `json:"text,omitempty"`
}

type TradeCommand struct {
	Grain      int           `json:"grain,omitempty"`
	Directive  string        `json:"directive"`
	Target     string        `json:"target_ruler_id,omitempty"`
	Wagon      string        `json:"wagon_id,omitempty"`
	Sale       string        `json:"sale_id,omitempty"`
	Cargo      caravan.Cargo `json:"cargo,omitempty"`
	Price      int           `json:"gold_per_unit,omitempty"`
	Path       []travel.Hex  `json:"route,omitempty" jsonschema:"2 to 129 adjacent passable hexes including both endpoints. For market_buy omit to use known roads and terrain, or supply the known route from home to market for a round trip or market to home for delivery. Scout and wander require a path starting at the wagon."`
	Site       string        `json:"site_id,omitempty"`
	Primary    *travel.Hex   `json:"primary,omitempty" jsonschema:"Destination hex from eligible_frontier for settle only. Use site_id for markets."`
	Alternate  *travel.Hex   `json:"alternate,omitempty"`
	Bundles    int           `json:"bundles,omitempty"`
	RetreatAt  int           `json:"withdraw_at_percent,omitempty"`
	AutoReturn bool          `json:"return_after_delivery,omitempty"`
}

type TradeOrder struct {
	Scope
	CommandID string       `json:"command_id"`
	Order     TradeCommand `json:"order"`
}

type TradeReceipt struct {
	Engagement string    `json:"battle_id,omitempty"`
	CommandID  string    `json:"command_id"`
	View       TradeView `json:"view"`
}

func (c *Client) Trade(ctx context.Context, scope Scope) (TradeView, error) {
	var view TradeView
	err := c.call(ctx, http.MethodPost, "/v1/trade", scope, &view)
	return view, err
}

func (c *Client) OrderTrade(ctx context.Context, order TradeOrder) (TradeReceipt, error) {
	var out TradeReceipt
	err := c.call(ctx, http.MethodPost, "/v1/trade/order", order, &out)
	return out, err
}
