package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// describeTrade puts the Routes view into words a player can follow: each
// wagon's name, where it stands and where it is going, what the town has
// in store, and the active market pack for the screens to speak from.
func describeTrade(ctx context.Context, tx *sql.Tx, state tradeCommandState, view *world.TradeView) error {
	pack, err := activeMarketPack(ctx, tx, state.scope.WorldID)
	if err != nil {
		return err
	}
	view.Text = &pack
	settlement := state.town
	summary := world.TradeTown{Name: settlement.Name, Stores: settlement.Stores, Reserves: settlement.Reserves,
		Shortage: settlement.Shortage}
	for _, project := range town.Catalog() {
		if err := settlement.FundAvailability(project.ID); err == nil || errors.Is(err, town.ErrStock) {
			summary.Plans = append(summary.Plans, project.ID)
		}
	}
	view.Town = &summary
	places := tradePlaces{pack: pack, region: state.region, home: state.home, homeName: settlement.Name, names: map[travel.Hex]string{}}
	for _, contact := range view.Contacts {
		places.names[contact.At] = contact.Town
	}
	for _, site := range view.Outposts {
		places.names[site.At] = site.Name
	}
	for _, market := range view.Markets {
		places.names[market.At] = market.Name
	}
	for i := range view.Wagons {
		w := &view.Wagons[i]
		places.describe(w)
		if !w.Next.IsZero() && w.Step >= 0 && w.Step+1 < len(w.Path) {
			total := caravan.Journey(state.region, w.Path[w.Step:w.Step+2])
			elapsed := max(0, min(total, total-w.Next.Sub(state.now)))
			w.Crossing = &world.CrossingProgress{Elapsed: int64(elapsed / time.Second), Total: int64(total / time.Second)}
		}
		if w.Phase == caravan.Fetching {
			if sale := state.ledger.Offers[w.Sale]; sale.State == caravan.InTransit && sale.Wagon == w.ID {
				w.Reserved = &sale.Cargo
			}
		}
	}
	for i := range view.Sightings {
		view.Sightings[i].Name = pack.WagonName(wagonSerial(view.Sightings[i].ID))
		view.Sightings[i].Place = places.name(view.Sightings[i].At)
	}
	return nil
}

type tradePlaces struct {
	pack     marketpack.Pack
	region   frontier.Region
	home     travel.Hex
	homeName string
	names    map[travel.Hex]string
}

func (p tradePlaces) describe(w *world.TradeWagon) {
	w.Name = p.pack.WagonName(wagonSerial(w.ID))
	w.Place = p.name(w.At)
	if len(w.Path) > 0 {
		w.Destination = p.name(w.Path[len(w.Path)-1])
	}
}

// name is a place as a player knows it: their town, a landmark, a trading
// partner or outpost, or open country measured from home.
func (p tradePlaces) name(at travel.Hex) string {
	if at == p.home && p.homeName != "" {
		return p.homeName
	}
	if name := p.names[at]; name != "" {
		return name
	}
	if landmark := p.region.At(at).Landmark; landmark != "" {
		return landmark
	}
	home := p.homeName
	if home == "" {
		home = "your town"
	}
	return marketpack.Fill(p.pack.Routes.Status["open_country"], "distance", strconv.Itoa(frontier.Distance(p.home, at)),
		"direction", frontier.Bearing(p.home, at), "home", home)
}

// wagonLabel names a wagon in a letter.
func wagonLabel(ctx context.Context, tx *sql.Tx, worldID, id string) string {
	pack, err := activeMarketPack(ctx, tx, worldID)
	if name := pack.WagonName(wagonSerial(id)); err == nil && name != "" {
		return name
	}
	return id
}

// placeLabel names a hex in a letter, from the region's landmarks.
func placeLabel(region frontier.Region, at travel.Hex) string {
	if landmark := region.At(at).Landmark; landmark != "" {
		return landmark
	}
	return fmt.Sprintf("the road at %d,%d", at.Q, at.R)
}
