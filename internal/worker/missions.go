package worker

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/missions"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const missionBoardMigration = `
	ALTER TABLE westgate_mission_claims ADD COLUMN claimed_ns INTEGER NOT NULL DEFAULT 0;
	CREATE TABLE mission_survey_visits (
		world_id TEXT NOT NULL, ruler_id TEXT NOT NULL, q INTEGER NOT NULL, r INTEGER NOT NULL,
		visited_ns INTEGER NOT NULL,
		PRIMARY KEY (world_id,ruler_id,q,r),
		FOREIGN KEY (world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	INSERT INTO mission_survey_visits(world_id,ruler_id,q,r,visited_ns)
	SELECT t.world_id,t.ruler_id,t.q,t.r,b.campaign_time_ns FROM travel_locations t
	JOIN board_calendar b USING(world_id) WHERE t.interior = ''
	AND ((t.q=4 AND t.r=0) OR (t.q=0 AND t.r IN (2,4)) OR (t.q>=12 AND t.q%12=0 AND t.r IN (0,2)));`

// Replaying a site replaces its encounter. Keep the completed runs
// independently, in the same transaction as the command receipt.
const expeditionHistoryMigration = `
    CREATE TABLE mission_completions (
        world_id TEXT NOT NULL, ruler_id TEXT NOT NULL,
        title TEXT NOT NULL, q INTEGER NOT NULL, r INTEGER NOT NULL,
        completed_ns INTEGER NOT NULL,
        FOREIGN KEY (world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
    ) STRICT;
    CREATE INDEX recent_completions ON mission_completions(world_id,ruler_id,completed_ns);`

const recentMissionLimit = 5

func recordCompletion(ctx context.Context, tx *sql.Tx, scope world.Scope, title string, at travel.Hex) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO mission_completions(world_id,ruler_id,title,q,r,completed_ns)
        SELECT world_id,?,?,?,?,campaign_time_ns FROM board_calendar WHERE world_id=?`,
		scope.RulerID, title, at.Q, at.R, scope.WorldID)
	return err
}

func recentCompletions(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]missionMilestone, error) {
	rows, err := tx.QueryContext(ctx, `SELECT title,q,r,completed_ns FROM mission_completions
        WHERE world_id=? AND ruler_id=? ORDER BY completed_ns DESC, rowid DESC LIMIT ?`,
		scope.WorldID, scope.RulerID, recentMissionLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []missionMilestone
	for rows.Next() {
		var m missionMilestone
		m.record.Status = world.MissionCompleted
		if err := rows.Scan(&m.record.Title, &m.record.At.Q, &m.record.At.R, &m.atNS); err != nil {
			return nil, err
		}
		results = append(results, m)
	}
	return results, rows.Err()
}

var errMissionUnavailable = errors.New("that mission offer is no longer available to your company")

type missionMilestone struct {
	record  world.MissionRecord
	history missions.History
	atNS    int64
}

func westgateOffer(cycle int64, relief bool) missions.Offer {
	offer := missions.Offer{
		ID: fmt.Sprintf("westgate-rescue-v1-%d", cycle), Title: "Rescue the Westgate crew",
		Site: "Westgate Pump House", At: travel.PumpHouse, Verb: "escort", Opposition: "river",
		Patron: "Westgate Dispatch", Rumor: "The stopped winch has stranded two engineers at the crossing.",
		Objective:    "Open the crossing, escort Rilla and Bram to safety and get your company out.",
		Approaches:   []string{"Take the gallery stairs to reach the winch.", "Use the loading doors to secure the crew’s way out."},
		Reward:       fmt.Sprintf("%d mission XP shared within an eligible company.", expedition.WestgateMissionXP),
		Availability: "Available during this site cycle. Acting or accepting records your board day.",
	}
	if relief {
		offer.ID = fmt.Sprintf("westgate-relief-v1-%d", cycle)
		offer.Title = "Inspect the Westgate crossing"
		offer.Rumor = "The original engineers are safe. The relief crew needs help at the winch."
		offer.Objective = "Test the open winch, escort Tess and Oren to safety and get your company out."
	}
	return offer
}

func westgateLockerOffer(cycle int64) missions.Offer {
	return missions.Offer{
		ID: fmt.Sprintf("westgate-locker-v1-%d", cycle), Title: "Recover the millwright’s hook",
		Site: "Westgate Pump House", At: travel.PumpHouse, Verb: "recover", Opposition: "river",
		Patron: "Westgate Dispatch", Rumor: "The millwright left a hook in the pump-house tool locker.",
		Objective:    "Reach the tool locker, claim the hook and carry it out of the pump house.",
		Approaches:   []string{"Open the crossing to reach the far bank from the loading doors.", "Take the gallery stairs and follow the far bank."},
		Reward:       "The millwright’s hook goes to the company that brings it out.",
		Availability: "Available until someone opens the locker. Claiming it requires a tactical action.",
	}
}

func surveyOffer(tile frontier.Tile) (missions.Offer, bool) {
	if tile.Service != "market" && tile.Service != "temple" && tile.At != frontier.Stoneford {
		return missions.Offer{}, false
	}
	rumor, reward := "Travelers mark this road as a trading route.", "A surveyed route to market services."
	switch {
	case tile.Service == "temple":
		rumor, reward = "Pilgrims follow this road to the local temple.", "A surveyed route to a temple."
	case tile.At == frontier.Stoneford:
		rumor, reward = "The river road passes a disused quarry near the rise.", "A surveyed landmark in your frontier atlas."
	}
	return missions.Offer{
		ID: fmt.Sprintf("survey-v1-%d-%d", tile.At.Q, tile.At.R), Title: "Survey " + tile.Landmark,
		Site: tile.Landmark, At: tile.At, Verb: "survey", Patron: "March road guides", Rumor: rumor,
		Objective: "Visit this landmark overland to record it in your company’s journey.",
		Reward:    reward, Availability: "A standing exploration lead. Visiting records it automatically.",
	}, true
}

func recordMissionVisit(ctx context.Context, tx *sql.Tx, scope world.Scope, tile frontier.Tile) error {
	if _, ok := surveyOffer(tile); !ok {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO mission_survey_visits(world_id,ruler_id,q,r,visited_ns)
		SELECT world_id,?,?,?,campaign_time_ns FROM board_calendar WHERE world_id=? ON CONFLICT DO NOTHING`,
		scope.RulerID, tile.At.Q, tile.At.R, scope.WorldID)
	return err
}

func recentSurveySites(ctx context.Context, tx *sql.Tx, scope world.Scope, region frontier.Region) (map[travel.Hex]bool, []missionMilestone, error) {
	rows, err := tx.QueryContext(ctx, `SELECT q,r,visited_ns FROM mission_survey_visits WHERE world_id=? AND ruler_id=?
		ORDER BY visited_ns DESC, rowid DESC`, scope.WorldID, scope.RulerID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	seen := make(map[travel.Hex]bool)
	recent := []missionMilestone{}
	for rows.Next() {
		var at travel.Hex
		var visited int64
		if err := rows.Scan(&at.Q, &at.R, &visited); err != nil {
			return nil, nil, err
		}
		seen[at] = true
		if offer, ok := surveyOffer(region.At(at)); ok && len(recent) < recentMissionLimit {
			recent = append(recent, missionMilestone{
				record:  world.MissionRecord{Title: offer.Site, At: at, Status: world.MissionDiscovered},
				history: missions.History{Verb: offer.Verb, Site: offer.Site, Opposition: offer.Opposition},
				atNS:    visited,
			})
		}
	}
	return seen, recent, rows.Err()
}

func recentWestgateResults(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]missionMilestone, error) {
	rows, err := tx.QueryContext(ctx, `SELECT site_cycle,COALESCE(NULLIF(claimed_ns,0),unixepoch(mission_day)*1000000000)
		FROM westgate_mission_claims WHERE world_id=? AND ruler_id=? ORDER BY site_cycle DESC LIMIT ?`, scope.WorldID, scope.RulerID, recentMissionLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var recent []missionMilestone
	for rows.Next() {
		var cycle, claimed int64
		if err := rows.Scan(&cycle, &claimed); err != nil {
			return nil, err
		}
		offer := westgateOffer(cycle, false)
		recent = append(recent, missionMilestone{
			record:  world.MissionRecord{Title: "Westgate mission", At: offer.At, Status: world.MissionCompleted, Cycle: cycle},
			history: missions.History{Verb: offer.Verb, Site: offer.Site, Opposition: offer.Opposition},
			atNS:    claimed,
		})
	}
	return recent, rows.Err()
}

func (s *store) missionBoard(ctx context.Context, scope world.Scope) (world.MissionBoard, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.MissionBoard{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.MissionBoard{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.MissionBoard{}, err
	}
	board, _, err := boardMissions(ctx, tx, scope)
	if err != nil {
		return world.MissionBoard{}, err
	}
	return board, tx.Commit()
}

func boardMissions(ctx context.Context, tx *sql.Tx, scope world.Scope) (world.MissionBoard, int64, error) {
	board := world.MissionBoard{Offers: []world.MissionEntry{}, Recent: []world.MissionRecord{}}
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return board, 0, err
	}
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return board, 0, err
	}
	rules, err := rulesOn(ctx, tx, scope.WorldID, scope.BoardDay)
	if err != nil {
		return board, 0, err
	}
	// Leads reach about three days out: the March towns are far apart.
	limit := min(3*rules.DailyHexes, 32)
	distances := region.Distances(location.Hex.At, limit)
	visited, recent, err := recentSurveySites(ctx, tx, scope, region)
	if err != nil {
		return board, 0, err
	}
	visitCandidates := []missions.Candidate{}
	for at, distance := range distances {
		if !visited[at] {
			if offer, ok := surveyOffer(region.At(at)); ok {
				visitCandidates = append(visitCandidates, missions.Candidate{Offer: offer, Distance: distance})
			}
		}
	}
	site, err := readSite(ctx, tx, scope.WorldID)
	if err != nil {
		return board, 0, err
	}
	distance, reachable := distances[travel.PumpHouse]
	westgate, err := currentWestgateOffer(ctx, tx, scope, site.cycle, distance, reachable && distance < rules.DailyHexes)
	if err != nil {
		return board, 0, err
	}
	results, err := recentWestgateResults(ctx, tx, scope)
	if err != nil {
		return board, 0, err
	}
	recent = append(recent, results...)
	newest := func(a, b missionMilestone) int { return cmp.Compare(b.atNS, a.atNS) }
	slices.SortStableFunc(recent, newest)
	// Only Westgate and surveys participate in offer ranking.
	var history []missions.History
	for _, result := range recent[:min(len(recent), 3)] {
		history = append(history, result.history)
	}
	runs, err := recentCompletions(ctx, tx, scope)
	if err != nil {
		return board, 0, err
	}
	recent = append(runs, recent...)
	slices.SortStableFunc(recent, newest)
	for _, result := range recent[:min(len(recent), recentMissionLimit)] {
		board.Recent = append(board.Recent, result.record)
	}
	var eligible []missions.Candidate
	local := make(map[string]world.MissionEntry)
	if westgate.Status != "" {
		eligible = append(eligible, missions.Candidate{Offer: westgate.Offer, Urgency: 1, Distance: westgate.Distance})
		local[westgate.ID] = westgate
		if !site.locker {
			locker := westgateLockerOffer(site.cycle)
			status := world.MissionTacticalLead
			if westgate.Status == world.MissionInProgress {
				status = world.MissionInProgress
			}
			eligible = append(eligible, missions.Candidate{Offer: locker, Distance: westgate.Distance})
			local[locker.ID] = world.MissionEntry{Offer: locker, Distance: westgate.Distance, Status: status}
		}
	}
	for _, offer := range missions.Highlight(eligible, visitCandidates, history) {
		if entry, ok := local[offer.ID]; ok {
			board.Offers = append(board.Offers, entry)
		} else {
			board.Offers = append(board.Offers, world.MissionEntry{Offer: offer, Status: world.MissionLead, Distance: distances[offer.At]})
		}
	}
	return board, site.cycle, nil
}

func currentWestgateOffer(ctx context.Context, tx *sql.Tx, scope world.Scope, cycle int64, distance int, reachable bool) (world.MissionEntry, error) {
	scene, err := loadWestgate(ctx, tx, scope)
	if err != nil {
		return world.MissionEntry{}, err
	}
	if scene.revision != 0 && scene.cycle == cycle {
		if scene.state.Result != nil {
			return world.MissionEntry{}, nil
		}
		return world.MissionEntry{Offer: westgateOffer(cycle, scene.state.ReliefCrew), Status: world.MissionInProgress}, nil
	}
	if !reachable {
		return world.MissionEntry{}, nil
	}
	relief, err := westgateHasRescue(ctx, tx, scope.WorldID, cycle)
	if err != nil {
		return world.MissionEntry{}, err
	}
	status := world.MissionAvailable
	var watching bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM westgate_pursuits
		WHERE world_id=? AND ruler_id=? AND site_cycle=? AND closed=0)`, scope.WorldID, scope.RulerID, cycle).Scan(&watching)
	if watching {
		status = world.MissionPursued
	}
	return world.MissionEntry{Offer: westgateOffer(cycle, relief), Distance: distance, Status: status}, err
}

func (s *store) pursueMission(ctx context.Context, req world.MissionPursuit) (world.MissionEntry, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req,
		func(tx *sql.Tx, scope world.Scope) (world.MissionEntry, error) {
			board, cycle, err := boardMissions(ctx, tx, scope)
			if err != nil {
				return world.MissionEntry{}, err
			}
			at := slices.IndexFunc(board.Offers, func(entry world.MissionEntry) bool {
				id := entry.ID
				if req.ControllerGrant != "" {
					// Resolve only among current offers, after the command replay lookup.
					id = selectionRef(req.SessionID, "mission", 0, id)
				}
				return id == req.OfferID && (entry.Status == world.MissionAvailable || entry.Status == world.MissionPursued)
			})
			if at == -1 {
				return world.MissionEntry{}, errMissionUnavailable
			}
			if err := beginWestgatePursuit(ctx, tx, scope, cycle); err != nil {
				return world.MissionEntry{}, err
			}
			entry := board.Offers[at]
			entry.Status = world.MissionPursued
			return entry, nil
		})
}
