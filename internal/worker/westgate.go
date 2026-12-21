package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const westgateMigration = `
	CREATE TABLE westgate_encounters (
		world_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		revision INTEGER NOT NULL CHECK (revision > 0),
		state BLOB NOT NULL,
		recent_events BLOB NOT NULL,
		PRIMARY KEY (world_id, ruler_id),
		FOREIGN KEY (world_id, ruler_id) REFERENCES rulers(world_id, ruler_id)
	) STRICT;
`

var (
	errWestgateNoMovement = errors.New("the party has insufficient movement for the remaining road and entrance")
	errWestgateRevision   = errors.New("the encounter changed; refresh before giving another order")
	errWestgateMissing    = errors.New("enter the pump house before giving an order")
)

type savedWestgate struct {
	revision int64
	cycle    int64
	leader   string
	viewer   string
	site     siteState
	state    expedition.State
	recent   []expedition.Event
}

func loadWestgate(ctx context.Context, tx *sql.Tx, scope world.Scope) (savedWestgate, error) {
	leader, err := sharedWestgateLeader(ctx, tx, scope)
	if err != nil {
		return savedWestgate{}, err
	}
	current := savedWestgate{leader: leader, viewer: scope.RulerID}
	var state, recent []byte
	err = tx.QueryRowContext(ctx, `SELECT revision, cycle, state, recent_events FROM westgate_encounters
		WHERE world_id = ? AND ruler_id = ?`, scope.WorldID, leader).Scan(&current.revision, &current.cycle, &state, &recent)
	if errors.Is(err, sql.ErrNoRows) {
		return current, nil
	}
	if err != nil {
		return savedWestgate{}, err
	}
	if err := json.Unmarshal(state, &current.state); err != nil {
		return savedWestgate{}, err
	}
	current.state, err = bindWestgateContent(ctx, tx, scope.WorldID, current.state)
	if err != nil {
		return savedWestgate{}, err
	}
	current.site, err = readSite(ctx, tx, scope.WorldID)
	if err != nil {
		return savedWestgate{}, err
	}
	if current.state.Result == nil {
		current.state = current.site.withFixtures(current.state)
	}
	if len(current.state.Participants) > 0 {
		current.recent, err = sharedWestgateRecent(ctx, tx, scope.WorldID, current)
		return current, err
	}
	err = json.Unmarshal(recent, &current.recent)
	return current, err
}

func (from savedWestgate) projection(remaining int) world.WestgateScene {
	if from.revision == 0 || from.cycle != from.site.cycle {
		return world.WestgateScene{Remaining: remaining}
	}
	scene := projectEncounterFor(from.state, from.viewer, from.revision, remaining, from.recent)
	scene.SiteRevision = from.site.revision
	return scene
}

func projectEncounterFor(s expedition.State, viewer string, revision int64, remaining int, recent []expedition.Event) world.WestgateScene {
	scene := projectEncounter(s, revision, remaining, recent)
	if len(s.Participants) > 0 {
		scene.Participants = s.Participants
		scene.ActiveController, _ = s.ActiveController()
		scene.Actors = s.VisibleActorsFor(viewer)
		scene.Initiative = s.VisibleInitiativeFor(viewer)
		scene.Actions = expedition.ActionsFor(s, viewer)
		scene.Threat = s.VisibleThreatFor(viewer)
		scene.Areas = s.VisibleAreasFor(viewer)
		scene.Result = westgateResultFor(s, viewer)
		if !slices.ContainsFunc(scene.Actors, func(actor expedition.Actor) bool { return actor.ID == scene.Active }) {
			scene.Active = ""
		}
	}
	return scene
}

func projectEncounter(s expedition.State, revision int64, remaining int, recent []expedition.Event) world.WestgateScene {
	artRevision := s.ArtRevision
	if artRevision == "" {
		artRevision = world.BuiltinArtRevision
	}
	tiles := make([][]expedition.Tile, expedition.Height)
	for y := range tiles {
		tiles[y] = make([]expedition.Tile, expedition.Width)
		for x := range tiles[y] {
			tiles[y][x] = s.ObservedTile(expedition.Point{X: x + 1, Y: y + 1})
		}
	}
	actions := expedition.Actions(s)
	if s.Exploration != nil {
		actions = slices.DeleteFunc(actions, func(a expedition.Command) bool {
			cost, err := explorationMovement(s, a)
			return err != nil || cost > remaining
		})
	}
	scene := world.WestgateScene{
		Site: s.SiteID(), Initiative: s.VisibleInitiative(), PortcullisHint: s.PortcullisHint(),
		ReliefCrew: s.ReliefCrew, LeverTested: s.LeverTested,
		ArtRevision:   artRevision,
		PackNamespace: s.PackNamespace, PackVersion: s.PackVersion,
		Revision: revision, Remaining: remaining, Active: s.Active, Round: s.Round,
		Approach: s.Approach, Exploring: s.Exploration != nil && s.Result == nil, Actors: s.VisibleActors(), Tiles: tiles, Actions: actions,
		BlockedShots: s.BlockedShots(),
		Threat:       s.EncounterThreat(), PinFreed: s.PinFreed, CrossingOpen: s.CrossingOpen, LockerOpened: s.LockerOpened,
		Areas:  s.VisibleAreas(),
		Recent: recent, Result: s.Result, Goals: s.Goals(),
	}
	if s.Exploration != nil {
		scene.Searching, scene.ExplorationTime = s.Exploration.Searching, s.Exploration.Elapsed
	}
	return scene
}

func (from savedWestgate) save(ctx context.Context, tx *sql.Tx, scope world.Scope) error {
	state, err := json.Marshal(from.state)
	if err != nil {
		return err
	}
	recent, err := json.Marshal(from.recent)
	if err != nil {
		return err
	}
	holder := from.leader
	if holder == "" {
		holder = scope.RulerID
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO westgate_encounters(world_id, ruler_id, revision, state, recent_events, cycle) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(world_id, ruler_id) DO UPDATE SET
		revision = excluded.revision, state = excluded.state, recent_events = excluded.recent_events, cycle = excluded.cycle`,
		scope.WorldID, holder, from.revision, state, recent, from.cycle)
	return err
}

func (s *store) westgate(ctx context.Context, scope world.Scope) (world.WestgateScene, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.WestgateScene{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.WestgateScene{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.WestgateScene{}, err
	}
	saved, err := loadWestgate(ctx, tx, scope)
	if err != nil {
		return world.WestgateScene{}, err
	}
	player, err := readSnapshot(ctx, tx, scope)
	if err != nil {
		return world.WestgateScene{}, err
	}
	view := saved.projection(player.RemainingMovement)
	if err := decorateBattleDeadlines(ctx, tx, scope, saved, calendar.CampaignTime, &view); err != nil {
		return world.WestgateScene{}, err
	}
	return view, tx.Commit()
}

func (s *store) startWestgate(ctx context.Context, req world.WestgateStart) (world.WestgateReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req,
		func(tx *sql.Tx, scope world.Scope) (world.WestgateReceipt, error) {
			current, err := loadWestgate(ctx, tx, scope)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			player, err := readSnapshot(ctx, tx, scope)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			site, err := readSite(ctx, tx, scope.WorldID)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			if current.revision != 0 && current.cycle == site.cycle {
				return world.WestgateReceipt{CommandID: req.CommandID, Scene: current.projection(player.RemainingMovement)}, nil
			}
			from, err := loadLocation(ctx, tx, scope)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			if req.TravelRevision != nil && *req.TravelRevision != from.Revision {
				return world.WestgateReceipt{}, errTravelRevision
			}
			leader, err := travelLeader(ctx, tx, scope.WorldID, scope.RulerID)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			if leader != "" {
				return world.WestgateReceipt{}, errFollowing
			}
			if from.Interior != "" {
				return world.WestgateReceipt{}, errTravelInterior
			}
			rules, err := rulesOn(ctx, tx, scope.WorldID, scope.BoardDay)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			region, err := loadRegion(ctx, tx, scope.WorldID)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			travelView := travelProjection(region, from, player.RemainingMovement, rules)
			if err := confirmEntry(req, travelView.ThresholdCost); err != nil {
				return world.WestgateReceipt{}, err
			}
			if travelView.ThresholdCost == 0 || player.RemainingMovement < travelView.ThresholdCost {
				return world.WestgateReceipt{}, errWestgateNoMovement
			}
			if err := freezeExpeditionRoster(ctx, tx, scope, site.cycle, from); err != nil {
				return world.WestgateReceipt{}, err
			}
			var seed [8]byte
			rand.Read(seed[:])
			state, members, err := s.openFrozenWestgate(ctx, tx, scope, req, site.cycle, binary.LittleEndian.Uint64(seed[:]))
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			state.ArtRevision, err = activeArtRevision(ctx, tx, scope.WorldID)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			if err := spendTravel(ctx, tx, &player, travelView.ThresholdCost); err != nil {
				return world.WestgateReceipt{}, err
			}
			if err := saveSharedWestgateLocations(ctx, tx, members, state, true); err != nil {
				return world.WestgateReceipt{}, err
			}
			state = site.withFixtures(state)
			if site.freight && state.Result == nil {
				followUp, err := westgateHasRescue(ctx, tx, scope.WorldID, site.cycle)
				if err != nil {
					return world.WestgateReceipt{}, err
				}
				if followUp {
					state.AssignWestgateRelief()
				}
			}
			site, err = writeSiteAction(ctx, tx, scope, site, state)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			pinWestgateEquipment(&state, site.cycle)
			current = savedWestgate{revision: current.revision + 1, cycle: site.cycle, site: site, state: state,
				leader: scope.RulerID, viewer: scope.RulerID}
			if err := current.save(ctx, tx, scope); err != nil {
				return world.WestgateReceipt{}, err
			}
			for _, member := range members {
				if err := saveCompanyConsequences(ctx, tx, member, expedition.State{}, state); err != nil {
					return world.WestgateReceipt{}, err
				}
				if state.Result == nil {
					if err := beginWestgatePursuit(ctx, tx, member, current.cycle); err != nil {
						return world.WestgateReceipt{}, err
					}
				}
			}
			if state.Result == nil {
				cal, err := s.loadCalendar(ctx, tx)
				if err != nil {
					return world.WestgateReceipt{}, err
				}
				if err := s.advanceBattle(ctx, tx, current, cal); err != nil {
					return world.WestgateReceipt{}, err
				}
			}
			return expeditionEntryReceipt(ctx, tx, scope, req.CommandID, travelView.ThresholdCost, current.projection(player.RemainingMovement))
		})
}

// Check the site inside the command transaction, after receipt replay and
// before comparing revisions that belong to different encounters.
func encounterLocation(ctx context.Context, tx *sql.Tx, scope world.Scope, site string) (world.Location, error) {
	from, err := loadLocation(ctx, tx, scope)
	if err == nil && from.Interior != "" && from.Interior != site {
		return world.Location{}, fmt.Errorf("%w: missing or wrong site. Use site %q for the active encounter", errInput, from.Interior)
	}
	return from, err
}

func (s *store) orderWestgate(ctx context.Context, req world.WestgateOrder) (world.WestgateReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req,
		func(tx *sql.Tx, scope world.Scope) (world.WestgateReceipt, error) {
			from, err := encounterLocation(ctx, tx, scope, world.WestgateSite)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			current, err := loadWestgate(ctx, tx, scope)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			if current.revision == 0 || current.cycle != current.site.cycle {
				return world.WestgateReceipt{}, errWestgateMissing
			}
			if req.SiteRevision != nil && *req.SiteRevision != current.site.revision {
				return world.WestgateReceipt{}, errSiteRevision
			}
			if current.revision != req.Revision {
				return world.WestgateReceipt{}, errWestgateRevision
			}
			if len(current.state.Participants) > 0 {
				return s.orderSharedWestgate(ctx, tx, scope, current, req)
			}
			before := current.state
			next, events, err := applyWestgateOrder(ctx, tx, scope, current.state, req.Order)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			if err := claimSiteProperty(ctx, tx, scope, current.site, current.state, &next); err != nil {
				return world.WestgateReceipt{}, err
			}
			firstFreight := !current.site.freight && next.Result != nil && next.Result.FreightReady
			current.site, err = writeSiteAction(ctx, tx, scope, current.site, next)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			// Expeditions already underway at upgrade can register on their next committed action.
			if err := beginWestgatePursuit(ctx, tx, scope, current.cycle); err != nil {
				return world.WestgateReceipt{}, err
			}
			if next.Result != nil {
				party := westgateContribution{scope: scope, awards: next.Result.Awards}
				if err := s.settleWestgateMission(ctx, tx, current.cycle, *next.Result, firstFreight, party); err != nil {
					return world.WestgateReceipt{}, err
				}
				dest := travel.PumpHouse
				if next.Result.Reprieved != "" {
					dest, err = settledAt(ctx, tx, scope)
					if err != nil {
						return world.WestgateReceipt{}, err
					}
				}
				if _, err := saveLocation(ctx, tx, scope, from, dest, ""); err != nil {
					return world.WestgateReceipt{}, err
				}
			}
			if err := saveCompanyConsequences(ctx, tx, scope, current.state, next); err != nil {
				return world.WestgateReceipt{}, err
			}
			player, err := readSnapshot(ctx, tx, scope)
			if err != nil {
				return world.WestgateReceipt{}, err
			}
			current.state = next
			current.revision++
			current.recent = append(current.recent, events...)
			current.recent = slices.Clone(current.recent[max(0, len(current.recent)-24):])
			if err := current.save(ctx, tx, scope); err != nil {
				return world.WestgateReceipt{}, err
			}
			if err := recordObservation(ctx, tx, scope, current.revision, events); err != nil {
				return world.WestgateReceipt{}, err
			}
			return encounterReceipt(req.CommandID, before, "", current.projection(player.RemainingMovement), events), nil
		})
}

func (s *store) previewWestgate(ctx context.Context, req world.WestgatePreview) (expedition.MovePreview, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return expedition.MovePreview{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return expedition.MovePreview{}, err
	}
	if err := s.resolveSession(ctx, tx, &req.Scope, true); err != nil {
		return expedition.MovePreview{}, err
	}
	current, err := loadWestgate(ctx, tx, req.Scope)
	if err != nil {
		return expedition.MovePreview{}, err
	}
	if current.revision == 0 || current.cycle != current.site.cycle {
		return expedition.MovePreview{}, errWestgateMissing
	}
	if current.revision != req.Revision {
		return expedition.MovePreview{}, errWestgateRevision
	}
	viewer := ""
	if len(current.state.Participants) > 0 {
		viewer, err = authorizeSharedBattle(ctx, tx, req.Scope, current)
		if err != nil {
			return expedition.MovePreview{}, err
		}
	}
	path, err := expedition.PreviewMoveFor(current.state, viewer, req.At)
	if err != nil {
		return expedition.MovePreview{}, err
	}
	if current.state.Exploration != nil {
		if _, err := dungeonMovement(ctx, tx, req.Scope, path.Cost); err != nil {
			return expedition.MovePreview{}, err
		}
	}
	return path, tx.Commit()
}
