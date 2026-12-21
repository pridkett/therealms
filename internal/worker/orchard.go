package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"net/http"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

// The Orchard path branches from the river bend. Entry pays the remaining
// road cost to that landmark and one dungeon square on the existing scale.

func (s *store) orchardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/orchard/scene", westgateHandler(s.orchard))
	mux.HandleFunc("POST /v1/orchard/events", westgateHandler(func(ctx context.Context, req world.WestgateEventRequest) (world.ObservedEvents, error) {
		return s.observations(ctx, req.Scope, world.OrchardSite, req.Cursor, req.Limit)
	}))
	mux.HandleFunc("POST /v1/orchard/start", westgateHandler(s.startOrchard))
	mux.HandleFunc("POST /v1/orchard/order", westgateHandler(s.orderOrchard))
	mux.HandleFunc("POST /v1/orchard/preview", westgateHandler(s.previewOrchard))
	mux.HandleFunc("POST /v1/orchard/preview-spell", westgateHandler(s.previewOrchardSpell))
	mux.HandleFunc("POST /v1/admin/orchard-pack", westgateHandler(s.installOrchardPack))
}

func (o savedOrchard) projection(remaining int) world.WestgateScene {
	if o.revision == 0 {
		return world.WestgateScene{Site: world.OrchardSite, Remaining: remaining}
	}
	scene := projectEncounter(o.state, o.revision, remaining, o.recent)
	scene.Title = o.state.Orchard.Pack.Manifest.Encounters[world.OrchardSite].Name
	scene.PackVersion = o.state.PackVersion
	return scene
}

func (s *store) orchard(ctx context.Context, scope world.Scope) (world.WestgateScene, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.WestgateScene{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.WestgateScene{}, err
	}
	current, err := loadOrchard(ctx, tx, scope)
	if err != nil {
		return world.WestgateScene{}, err
	}
	player, err := readSnapshot(ctx, tx, scope)
	if err != nil {
		return world.WestgateScene{}, err
	}
	return current.projection(player.RemainingMovement), tx.Commit()
}

func (s *store) startOrchard(ctx context.Context, req world.WestgateStart) (world.WestgateReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req, func(tx *sql.Tx, scope world.Scope) (world.WestgateReceipt, error) {
		current, err := loadOrchard(ctx, tx, scope)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		player, err := readSnapshot(ctx, tx, scope)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if current.revision != 0 && current.state.Result == nil {
			return world.WestgateReceipt{CommandID: req.CommandID, Scene: current.projection(player.RemainingMovement)}, nil
		}
		from, err := loadLocation(ctx, tx, scope)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if req.TravelRevision != nil && *req.TravelRevision != from.Revision {
			return world.WestgateReceipt{}, errTravelRevision
		}
		if from.Interior != "" {
			return world.WestgateReceipt{}, errTravelInterior
		}
		leader, err := travelLeader(ctx, tx, scope.WorldID, scope.RulerID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if leader != "" {
			return world.WestgateReceipt{}, errFollowing
		}
		rules, err := rulesOn(ctx, tx, scope.WorldID, scope.BoardDay)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		region, err := loadRegion(ctx, tx, scope.WorldID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		cost := expeditionEntryCost(region, from.Hex.At, expedition.OrchardGrounds, rules.UnitsPerHex)
		if err := confirmEntry(req, cost); err != nil {
			return world.WestgateReceipt{}, err
		}
		if cost == 0 || player.RemainingMovement < cost {
			return world.WestgateReceipt{}, errTravelBudget
		}
		var heroes []founder.Hero
		if req.UseCompany {
			company, err := founder.Load(ctx, tx, founderRuler(scope))
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			if !company.Confirmed || len(company.Heroes) == 0 {
				return world.WestgateReceipt{}, errUnfoundedCompany
			}
			heroes = company.Heroes
		}
		site, err := readOrchardSite(ctx, tx, scope.WorldID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		pack, err := readOrchardPack(ctx, tx, scope.WorldID, site.activeVersion)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		var roll [8]byte
		rand.Read(roll[:])
		next, err := expedition.NewOrchard(pack, req.Approach, heroes, binary.LittleEndian.Uint64(roll[:]), site.harvestRuler != "", site.salvageHolder != "")
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		// Pin social consequences to this visit just like the pack and names.
		standing, err := bond(ctx, tx, scope.WorldID, scope.RulerID, keeper)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		switch disposition(standing) {
		case "friendly":
			next.Orchard.KeeperInfluence = 3
		case "afraid", "wary":
			next.Orchard.KeeperInfluence = -3
		}
		if next.ReliefCrew {
			next.Orchard.RescueWitness, err = rescueWitness(ctx, tx, scope)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
		}
		cast, err := orchardCast(ctx, tx, scope.WorldID, pack)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		for i, a := range next.Actors {
			for _, npc := range cast {
				if expedition.OrchardNPCID(a.ID, next.ReliefCrew) == npc.ID {
					next.Actors[i].Name = npc.Name
				}
			}
		}
		next.DistinguishNames()
		next.ArtRevision, err = activeArtRevision(ctx, tx, scope.WorldID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := spendTravel(ctx, tx, &player, cost); err != nil {
			return world.WestgateReceipt{}, err
		}
		if _, err := saveLocation(ctx, tx, scope, from, expedition.OrchardGrounds, world.OrchardSite); err != nil {
			return world.WestgateReceipt{}, err
		}
		current = savedOrchard{revision: current.revision + 1, state: next, recent: []expedition.Event{orchardArrival(next)}}
		if err := current.save(ctx, tx, scope); err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := rememberOrchardCast(ctx, tx, scope, next); err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := recordOrchardObservation(ctx, tx, scope, current.revision, current.recent); err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := saveCompanyConsequences(ctx, tx, scope, expedition.State{}, next); err != nil {
			return world.WestgateReceipt{}, err
		}
		return expeditionEntryReceipt(ctx, tx, scope, req.CommandID, cost, current.projection(player.RemainingMovement))
	})
}

func orchardArrival(state expedition.State) expedition.Event {
	var text string
	switch state.Orchard.Complication {
	case "rain-marks":
		text = "The keeper has chalked the rising water on her door."
	case "toll-watch":
		text = "A rope bell rings at the upper crossing."
	case "boar-in-brush":
		text = "Rushes shake beside the maintenance stair."
	}
	return expedition.Event{Kind: "orchard_arrival", Text: text}
}

func (s *store) orderOrchard(ctx context.Context, req world.WestgateOrder) (world.WestgateReceipt, error) {
	line := s.orchardLine(ctx, req)
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req, func(tx *sql.Tx, scope world.Scope) (world.WestgateReceipt, error) {
		from, err := encounterLocation(ctx, tx, scope, world.OrchardSite)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		current, err := loadOrchard(ctx, tx, scope)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if current.revision == 0 {
			return world.WestgateReceipt{}, errOrchardMissing
		}
		if current.revision != req.Revision {
			return world.WestgateReceipt{}, errWestgateRevision
		}
		before := current.state
		next, events, err := expedition.Apply(current.state, req.Order)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		for i, event := range events {
			if event.Kind != string(expedition.AskCrew) && event.Kind != string(expedition.AskCrossing) {
				continue
			}
			v, err := bond(ctx, tx, scope.WorldID, scope.RulerID, keeper)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			all, err := profiles(ctx, tx, scope.WorldID)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			p, err := persona(all, keeper)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			events[i].Text = line.apply(ctx, tx, s, p, v, scope.BoardDay, event.Text)
			recall(&v, scope.BoardDay, "orchard", event.Kind, false)
			v.History = append(v.History, world.Decision{Day: scope.BoardDay, Action: event.Kind, Reason: "orchard", Text: events[i].Text})
			if err = saveBond(ctx, tx, scope.WorldID, v); err != nil {
				return world.WestgateReceipt{}, err
			}
		}
		if next.LockerHolder != "" && current.state.LockerHolder == "" {
			_, err := tx.ExecContext(ctx, `INSERT INTO orchard_site(world_id, salvage_holder) VALUES (?, ?)
				ON CONFLICT(world_id) DO UPDATE SET salvage_holder=excluded.salvage_holder WHERE salvage_holder=''`,
				scope.WorldID, scope.RulerID+":"+next.LockerHolder)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
		}
		if next.Result != nil {
			if next.Result.Outcome == expedition.Departed {
				title := next.Orchard.Pack.Manifest.Encounters[world.OrchardSite].Name
				if err := recordCompletion(ctx, tx, scope, title, from.Hex.At); err != nil {
					return world.WestgateReceipt{}, err
				}
			}
			if next.Result.HarvestReady {
				if err := reportRescue(ctx, tx, scope, next, current.revision+1); err != nil {
					return world.WestgateReceipt{}, err
				}
				_, err := tx.ExecContext(ctx, `INSERT INTO orchard_site(world_id, harvest_ruler) VALUES (?, ?)
					ON CONFLICT(world_id) DO UPDATE SET harvest_ruler=excluded.harvest_ruler WHERE harvest_ruler=''`, scope.WorldID, scope.RulerID)
				if err != nil {
					return world.WestgateReceipt{}, err
				}
			}
			to := expedition.OrchardGrounds
			if next.Result.Reprieved != "" {
				to, err = settledAt(ctx, tx, scope)
				if err != nil {
					return world.WestgateReceipt{}, err
				}
			}
			if _, err := saveLocation(ctx, tx, scope, from, to, ""); err != nil {
				return world.WestgateReceipt{}, err
			}
		}
		if err := saveCompanyConsequences(ctx, tx, scope, current.state, next); err != nil {
			return world.WestgateReceipt{}, err
		}
		current.revision++
		current.state = next
		current.recent = append(current.recent, events...)
		current.recent = slices.Clone(current.recent[max(0, len(current.recent)-24):])
		if err := current.save(ctx, tx, scope); err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := recordQuestions(ctx, tx, scope, current, events); err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := recordOrchardObservation(ctx, tx, scope, current.revision, events); err != nil {
			return world.WestgateReceipt{}, err
		}
		player, err := readSnapshot(ctx, tx, scope)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		return encounterReceipt(req.CommandID, before, "", current.projection(player.RemainingMovement), events), nil
	})
}

var errOrchardMissing = errors.New("enter the orchard before giving an order")

func (s *store) orchardForPreview(ctx context.Context, req world.WestgatePreview) (expedition.State, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return expedition.State{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &req.Scope, true); err != nil {
		return expedition.State{}, err
	}
	current, err := loadOrchard(ctx, tx, req.Scope)
	if err != nil {
		return expedition.State{}, err
	}
	if current.revision == 0 {
		return expedition.State{}, errOrchardMissing
	}
	if current.revision != req.Revision {
		return expedition.State{}, errWestgateRevision
	}
	return current.state, tx.Commit()
}

func (s *store) previewOrchard(ctx context.Context, req world.WestgatePreview) (expedition.MovePreview, error) {
	state, err := s.orchardForPreview(ctx, req)
	if err != nil {
		return expedition.MovePreview{}, err
	}
	return expedition.PreviewMove(state, req.At)
}

func (s *store) previewOrchardSpell(ctx context.Context, req world.WestgatePreview) (expedition.SpellPreview, error) {
	state, err := s.orchardForPreview(ctx, req)
	if err != nil {
		return expedition.SpellPreview{}, err
	}
	return expedition.PreviewSpell(state, req.At)
}
