package worker

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func (w *supplyWar) readCourt() world.CourtView {
	w.t.Helper()
	out, err := w.client.Court(w.ctx, w.defender)
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *supplyWar) stationReserves() {
	t := w.t
	first := w.readCourt()
	if len(first.Holdings) != 1 || first.Holdings[0].At != w.town {
		t.Fatalf("the original court cannot station its reserve: %+v", first)
	}
	company, err := w.client.Founder(w.ctx, w.defender)
	if err != nil || len(company.Heroes) != 3 {
		t.Fatalf("expected one field adventurer and two reserves: %+v, %v", company.Heroes, err)
	}
	for i, hero := range company.Heroes[1:] {
		ordered, err := w.client.OrderCourt(w.ctx, world.CourtOrder{Scope: w.defender, CommandID: fmt.Sprintf("reserve-before-the-war-%d", i),
			Order: world.CourtCommand{Action: "station", Site: first.Holdings[0].ID, Hero: hero.ID}})
		if err != nil || len(ordered.View.Reserve) != i+1 || ordered.View.Reserve[i].At != w.town {
			t.Fatalf("reserve did not belong to the original physical town: %+v, %v", ordered, err)
		}
		w.reserves = append(w.reserves, hero.ID)
	}
}

func (w *supplyWar) checkExile() {
	t := w.t
	view := w.readCourt()
	w.exile = view.Exile
	if !view.Exile.Active() || len(view.Offers) != 0 || len(view.Holdings) != 0 || len(view.Reserve) != len(w.reserves) ||
		view.Exile.TownLost.At != w.town || !view.Exile.Begun.Equal(w.conquest.ConqueredAt) {
		t.Fatalf("taking the final town did not set one timed exile: %+v", view)
	}
	for i, reserve := range view.Reserve {
		if reserve.Status != court.Evacuating || reserve.Hero.ID != w.reserves[i] || reserve.GoingTo == nil ||
			reserve.GoingTo.ID != w.shelter.RulerID || reserve.At != w.town || !reserve.ETA.After(view.AsOf) {
			t.Fatalf("the reserve did not retain its identity and forced journey to a known ally: %+v", reserve)
		}
	}
	_, err := w.client.OrderCourt(w.ctx, world.CourtOrder{Scope: w.defender, CommandID: "try-founding-before-recovery",
		Order: world.CourtCommand{Action: "found", Site: "westgate-ford"}})
	checkRemoteError(t, err, "court_order_unavailable")
	_, err = w.client.OrderCourt(w.ctx, world.CourtOrder{Scope: w.defender, CommandID: "field-while-landless",
		Order: world.CourtCommand{Action: "field", Site: w.shelter.RulerID, Hero: w.reserves[0]}})
	checkRemoteError(t, err, "court_order_unavailable")
}

func (w *supplyWar) resettleCourt() {
	t := w.t
	before := w.readCourt()
	if !before.Exile.Begun.Equal(w.exile.Begun) || !before.Exile.ReadyAt.Equal(w.exile.ReadyAt) ||
		!before.Exile.Active() || len(before.Holdings) != 0 {
		t.Fatalf("demolition or restart moved the recovery clock: %+v", before.Exile)
	}
	if before.AsOf.Before(w.exile.ReadyAt) {
		w.at(w.exile.ReadyAt)
	}
	available := w.readCourt()
	if len(available.Offers) == 0 || !available.Exile.Notified || len(available.Reserve) != len(w.reserves) {
		t.Fatalf("the returning ruler has no persistent recovery grant: %+v", available)
	}
	for _, reserve := range available.Reserve {
		if reserve.Status != court.Displaced || reserve.Site != w.shelter.RulerID {
			t.Fatalf("reserves did not finish evacuation at their shelter: %+v", reserve)
		}
	}

	type attempt struct {
		req     world.CourtOrder
		receipt world.CourtReceipt
		err     error
	}
	start := make(chan struct{})
	results := make(chan attempt, 2)
	for i := 0; i < 2; i++ {
		site := available.Offers[i%len(available.Offers)]
		req := world.CourtOrder{Scope: w.defender, CommandID: fmt.Sprintf("choose-recovery-seat-%d", i),
			Order: world.CourtCommand{Action: "found", Site: site.ID}}
		go func() {
			<-start
			receipt, err := w.client.OrderCourt(w.ctx, req)
			results <- attempt{req: req, receipt: receipt, err: err}
		}()
	}
	close(start)
	taken, denied := <-results, <-results
	if taken.err != nil {
		taken, denied = denied, taken
	}
	if taken.err != nil || denied.err == nil || len(taken.receipt.View.Holdings) != 1 || taken.receipt.View.Exile.Active() ||
		taken.receipt.View.Exile.GrantedSite == "" {
		t.Fatalf("competing choices did not grant one recovery seat: %+v, %+v", taken, denied)
	}
	checkRemoteError(t, denied.err, "court_order_unavailable")
	seat := taken.receipt.View.Holdings[0]
	stores := getTown(t, w.ctx, w.client, w.defender).State
	if stores.Households != 6 || stores.Stores != (town.Goods{Grain: 8, Timber: 4, Stone: 2, Gold: 30}) ||
		seat.ID != taken.receipt.View.Exile.GrantedSite || seat.At == w.town {
		t.Fatalf("the grant duplicated the old town or its provisions: %+v, %+v", seat, stores)
	}
	journeys := taken.receipt.View.Reserve
	if len(journeys) != 2 || journeys[0].Status != court.Returning || journeys[1].Status != court.Returning ||
		journeys[0].At != journeys[1].At || journeys[0].At == seat.At ||
		!journeys[0].ETA.After(taken.receipt.View.AsOf) || journeys[1].ETA.Sub(journeys[0].ETA) != 6*time.Hour {
		t.Fatalf("both reserves skipped travel or arrived on the same clock: %+v", journeys)
	}
	w.at(journeys[0].ETA)
	firstArrival := w.readCourt()
	if firstArrival.Reserve[0].Status != court.Stationed || firstArrival.Reserve[0].At != seat.At ||
		firstArrival.Reserve[1].Status != court.Returning {
		t.Fatalf("the first arrival incorrectly fielded both reserves: %+v", firstArrival.Reserve)
	}
	w.reopen()
	if restarted := w.readCourt(); !reflect.DeepEqual(restarted.Reserve, firstArrival.Reserve) {
		t.Fatalf("worker restart changed reserve stations and remaining travel: %+v", restarted.Reserve)
	}
	w.at(journeys[1].ETA)
	for _, reserve := range w.readCourt().Reserve {
		if reserve.Status != court.Stationed || reserve.At != seat.At || reserve.Site != seat.ID {
			t.Fatalf("the second arrival lost its new town key: %+v", reserve)
		}
	}
	w.walkToSeat(seat.At)
	for i, id := range w.reserves {
		order := world.CourtOrder{Scope: w.defender, CommandID: fmt.Sprintf("field-returned-reserve-%d", i),
			Order: world.CourtCommand{Action: "field", Site: seat.ID, Hero: id}}
		if _, err := w.client.OrderCourt(w.ctx, order); err != nil {
			t.Fatal(err)
		}
	}
	w.reopen()
	company, err := w.client.Founder(w.ctx, w.defender)
	if err != nil || len(company.Heroes) != 3 || company.Heroes[0].HP != w.guardHP ||
		company.Heroes[1].ID != w.reserves[0] || company.Heroes[2].ID != w.reserves[1] ||
		company.Heroes[1].HP != w.guardHP || company.Heroes[2].HP != w.guardHP || len(w.readCourt().Reserve) != 0 {
		t.Fatalf("recovery lost the surviving adventurers or duplicated a reserve: %+v, %v", company.Heroes, err)
	}
	taken.req.Scope = w.defender
	if replay, err := w.client.OrderCourt(w.ctx, taken.req); err != nil || !reflect.DeepEqual(replay, taken.receipt) {
		t.Fatalf("a resettlement replay changed the historical grant: %+v, %v", replay, err)
	}
	w.checkNotices(w.defender, map[string]int{"The court is in exile": 1, "Resettlement is available": 1, "The court has a new seat": 1})
	w.checkCargo()
	t.Logf("one resettlement grant restored both reserves at the new seat, on journeys six hours apart")
}

func (w *supplyWar) walkToSeat(goal travel.Hex) {
	t := w.t
	view, err := w.client.Travel(w.ctx, w.defender)
	if err != nil {
		t.Fatal(err)
	}
	start := view.Location.Hex.At
	if start == goal {
		return
	}
	route := caravanPath(defaultRegion(w.config.WorldID), start, goal)
	if len(route) < 2 {
		t.Fatalf("the recovery seat has no path from the field company: %+v to %+v", start, goal)
	}
	for i, at := range route[1:] {
		for attempt := 0; ; attempt++ {
			view, err = w.client.Travel(w.ctx, w.defender)
			if err != nil {
				t.Fatal(err)
			}
			_, err = w.client.MoveOverland(w.ctx, world.TravelMove{Scope: w.defender, CommandID: fmt.Sprintf("walk-to-new-court-%d", i),
				Revision: view.Location.Revision, To: at})
			if err == nil {
				break
			}
			var remote *world.RemoteError
			if attempt > 0 || !errors.As(err, &remote) || remote.Code != "travel_budget" {
				t.Fatalf("could not reach the new court on the known route: %v", err)
			}
			if err := w.client.EndSession(w.ctx, w.defender); err != nil {
				t.Fatal(err)
			}
			w.at(time.Unix(0, w.clock.Load()).Add(town.Day))
			w.defender = resumeTradeRuler(t, w.ctx, w.client, w.court)
		}
	}
}
