package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

var (
	errOperatorPlayerMissing = errors.New("that ruler is unavailable in this realm")
	errOperatorPlayerChanged = errors.New("player records changed since you opened the editor. Reload the player and try again")
	errOperatorPlayerInput   = errors.New("invalid player edit")
	errOperatorHeroMissing   = errors.New("that hero is unavailable for renaming. Reload the player and choose a current hero")
)

func (s *store) operatorPlayerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/admin/players", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		var limit int
		if raw := query.Get("limit"); raw != "" {
			var err error
			if limit, err = strconv.Atoi(raw); err != nil {
				writeResponse(w, nil, errInput)
				return
			}
		}
		page, err := s.listOperatorPlayers(r.Context(), world.OperatorPlayerQuery{
			WorldID: query.Get("world_id"), After: query.Get("after"), Search: query.Get("search"), Limit: limit,
		})
		writeResponse(w, page, err)
	})
	mux.HandleFunc("GET /v1/admin/player", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		player, err := s.operatorPlayer(r.Context(), query.Get("world_id"), query.Get("ruler_id"))
		writeOperatorPlayerResponse(w, player, err)
	})
	mux.HandleFunc("POST /v1/admin/player", func(w http.ResponseWriter, r *http.Request) {
		var edit world.OperatorPlayerEdit
		if err := decode(w, r, &edit); err != nil {
			writeResponse(w, nil, err)
			return
		}
		player, err := s.editOperatorPlayer(r.Context(), edit)
		writeOperatorPlayerResponse(w, player, err)
	})
}

func writeOperatorPlayerResponse(w http.ResponseWriter, player world.OperatorPlayer, err error) {
	var status int
	var code string
	switch {
	case errors.Is(err, errOperatorPlayerMissing):
		status, code = http.StatusNotFound, "player_unavailable"
	case errors.Is(err, errOperatorPlayerChanged), errors.Is(err, founder.ErrRevision):
		status, code, err = http.StatusConflict, "player_changed", errOperatorPlayerChanged
	case errors.Is(err, errOperatorHeroMissing):
		status, code = http.StatusConflict, "player_hero_unavailable"
	case errors.Is(err, errOperatorPlayerInput):
		status, code = http.StatusBadRequest, "invalid_player_edit"
	default:
		writeResponse(w, player, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(world.RemoteError{Code: code, Message: err.Error()})
}

func (s *store) listOperatorPlayers(ctx context.Context, query world.OperatorPlayerQuery) (world.OperatorPlayerPage, error) {
	if query.WorldID != s.worldID {
		return world.OperatorPlayerPage{}, errWorld
	}
	search := strings.TrimSpace(query.Search)
	if query.Limit < 0 || query.Limit > 100 || (query.After != "" && !validID.MatchString(query.After)) ||
		!utf8.ValidString(search) || utf8.RuneCountInString(search) > 128 {
		return world.OperatorPlayerPage{}, errInput
	}
	limit := query.Limit
	if limit == 0 {
		limit = 24
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.ruler_id, COALESCE(NULLIF(r.display_name, ''), 'Founding ruler'),
		EXISTS(SELECT 1 FROM sessions s WHERE s.world_id=r.world_id AND s.ruler_id=r.ruler_id AND s.ended_ns IS NULL)
		FROM rulers r WHERE r.world_id=? AND r.ruler_id>? AND r.ruler_id NOT GLOB 'seat:*'
		AND (instr(lower(r.ruler_id),lower(?))>0 OR instr(lower(COALESCE(NULLIF(r.display_name, ''), 'Founding ruler')),lower(?))>0)
		ORDER BY r.ruler_id LIMIT ?`, query.WorldID, query.After, search, search, limit+1)
	if err != nil {
		return world.OperatorPlayerPage{}, err
	}
	defer rows.Close()
	page := world.OperatorPlayerPage{Players: make([]world.OperatorPlayerSummary, 0, limit)}
	for rows.Next() {
		if len(page.Players) == limit {
			page.Next = page.Players[len(page.Players)-1].ID
			break
		}
		var player world.OperatorPlayerSummary
		if err := rows.Scan(&player.ID, &player.Name, &player.Occupied); err != nil {
			return world.OperatorPlayerPage{}, err
		}
		page.Players = append(page.Players, player)
	}
	return page, rows.Err()
}

type operatorPlayerState struct {
	view     world.OperatorPlayer
	snapshot world.Snapshot
	company  founder.State
	reserves []court.Reserve
	seat     founder.Key
	town     town.State
}

func loadOperatorPlayer(ctx context.Context, tx *sql.Tx, worldID, rulerID, day string) (operatorPlayerState, error) {
	row := operatorPlayerState{view: world.OperatorPlayer{WorldID: worldID, BoardDay: day}}
	if isCourtSeat(rulerID) {
		return row, errOperatorPlayerMissing
	}
	row.view.ID = rulerID
	scope := world.Scope{WorldID: worldID, RulerID: rulerID, BoardDay: day}
	err := tx.QueryRowContext(ctx, `SELECT r.owner_id, COALESCE(NULLIF(r.display_name, ''), 'Founding ruler'),
		EXISTS(SELECT 1 FROM sessions s WHERE s.world_id=r.world_id AND s.ruler_id=r.ruler_id AND s.ended_ns IS NULL)
		FROM rulers r WHERE r.world_id=? AND r.ruler_id=?`, worldID, rulerID).
		Scan(&scope.OwnerID, &row.view.Name, &row.view.Occupied)
	if errors.Is(err, sql.ErrNoRows) {
		return row, errOperatorPlayerMissing
	}
	if err != nil {
		return row, err
	}
	row.snapshot, err = readSnapshot(ctx, tx, scope)
	if err != nil {
		return row, err
	}
	row.company, err = founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return row, err
	}
	courtState, err := loadCourt(ctx, tx, founderRuler(scope))
	if err != nil {
		return row, err
	}
	row.reserves = courtState.Reserve
	row.seat, err = courtTownKey(ctx, tx, scope)
	if err != nil {
		return row, err
	}
	controller, err := settlementController(ctx, tx, worldID, row.seat.RulerID)
	if err != nil || controller != rulerID {
		return row, err
	}
	row.town, err = loadTown(ctx, tx, row.seat)
	if errors.Is(err, town.ErrUnfounded) {
		err = nil
	}
	return row, err
}

func (row operatorPlayerState) details() world.OperatorPlayer {
	view := row.view
	view.MovementRevision, view.RemainingMovement = row.snapshot.Revision, row.snapshot.RemainingMovement
	view.CompanyRevision, view.CompanyGold = row.company.Revision, row.company.Purse
	view.Heroes = make([]world.OperatorPlayerHero, 0, len(row.company.Heroes)+len(row.reserves))
	for _, hero := range row.company.Heroes {
		view.Heroes = append(view.Heroes, operatorPlayerHeroSummary(hero, false))
	}
	for _, reserve := range row.reserves {
		view.Heroes = append(view.Heroes, operatorPlayerHeroSummary(reserve.Hero, true))
	}
	if row.town.Revision > 0 && !row.town.Ruins {
		view.Town = &world.OperatorPlayerTown{ID: row.seat.RulerID, Name: row.town.Name, Gold: row.town.Stores.Gold, Revision: row.town.Revision}
	}
	return view
}

func operatorPlayerHeroSummary(hero founder.Hero, reserve bool) world.OperatorPlayerHero {
	visual := hero.VisualIdentity()
	return world.OperatorPlayerHero{
		ID: hero.ID, Name: hero.Name, Class: string(hero.Class), Level: max(1, hero.Level),
		HP: hero.HP, MaxHP: hero.MaxHP, Destroyed: hero.Destroyed, Condition: hero.Condition(), Reserve: reserve,
		Visual: &visual,
	}
}

func (s *store) operatorPlayer(ctx context.Context, worldID, rulerID string) (world.OperatorPlayer, error) {
	if worldID != s.worldID {
		return world.OperatorPlayer{}, errWorld
	}
	if !validID.MatchString(rulerID) {
		return world.OperatorPlayer{}, errInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.OperatorPlayer{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.OperatorPlayer{}, err
	}
	row, err := loadOperatorPlayer(ctx, tx, worldID, rulerID, calendar.BoardDay)
	if err != nil {
		return world.OperatorPlayer{}, err
	}
	return row.details(), tx.Commit()
}

func validateOperatorPlayerEdit(edit world.OperatorPlayerEdit) error {
	if !validID.MatchString(edit.RulerID) || edit.MovementRevision < 0 || edit.CompanyRevision < 0 || edit.TownRevision < 0 {
		return errInput
	}
	if edit.RemainingMovement == nil && edit.CompanyGold == nil && edit.TownGold == nil && edit.Hero == nil {
		return fmt.Errorf("%w: choose one or more fields to save", errOperatorPlayerInput)
	}
	for _, value := range []*int{edit.RemainingMovement, edit.CompanyGold, edit.TownGold} {
		if value != nil && (*value < 0 || *value > world.MaxOperatorPlayerAmount) {
			return fmt.Errorf("%w: enter a whole number from 0 to %d", errOperatorPlayerInput, world.MaxOperatorPlayerAmount)
		}
	}
	if edit.RemainingMovement != nil {
		if _, err := time.Parse(time.DateOnly, edit.BoardDay); err != nil {
			return fmt.Errorf("%w: select the board day from the player record", errOperatorPlayerInput)
		}
	}
	if edit.TownGold != nil && (!validID.MatchString(edit.TownID) || edit.TownRevision == 0) {
		return fmt.Errorf("%w: select the treasury from the player record", errOperatorPlayerInput)
	}
	if edit.Hero != nil {
		name := strings.TrimSpace(edit.Hero.Name)
		if !validID.MatchString(edit.Hero.ID) || name == "" || !utf8.ValidString(edit.Hero.Name) || utf8.RuneCountInString(name) > world.MaxOperatorHeroName ||
			strings.IndexFunc(edit.Hero.Name, func(r rune) bool { return !unicode.IsGraphic(r) }) >= 0 {
			return fmt.Errorf("%w: enter a printable hero name of 1 to %d characters", errOperatorPlayerInput, world.MaxOperatorHeroName)
		}
	}
	return nil
}

func (s *store) editOperatorPlayer(ctx context.Context, edit world.OperatorPlayerEdit) (world.OperatorPlayer, error) {
	if edit.WorldID != s.worldID {
		return world.OperatorPlayer{}, errWorld
	}
	if err := validateOperatorPlayerEdit(edit); err != nil {
		return world.OperatorPlayer{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.OperatorPlayer{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.OperatorPlayer{}, err
	}
	row, err := loadOperatorPlayer(ctx, tx, edit.WorldID, edit.RulerID, calendar.BoardDay)
	if err != nil {
		return world.OperatorPlayer{}, err
	}
	if err := row.apply(ctx, tx, edit); err != nil {
		return world.OperatorPlayer{}, err
	}
	return row.details(), tx.Commit()
}

func (row *operatorPlayerState) apply(ctx context.Context, tx *sql.Tx, edit world.OperatorPlayerEdit) error {
	if edit.RemainingMovement != nil && (edit.BoardDay != row.view.BoardDay || edit.MovementRevision != row.snapshot.Revision) ||
		(edit.CompanyGold != nil || edit.Hero != nil) && edit.CompanyRevision != row.company.Revision ||
		edit.TownGold != nil && (edit.TownID != row.seat.RulerID || edit.TownRevision != row.town.Revision || row.town.Ruins) {
		return errOperatorPlayerChanged
	}
	companyChanged := false
	if edit.Hero != nil {
		index := slices.IndexFunc(row.company.Heroes, func(hero founder.Hero) bool { return hero.ID == edit.Hero.ID })
		if index < 0 || row.company.Heroes[index].Destroyed || (row.company.Pending != nil && row.company.Pending.HeroID == edit.Hero.ID) {
			return errOperatorHeroMissing
		}
		hero := &row.company.Heroes[index]
		if name := strings.TrimSpace(edit.Hero.Name); name != hero.Name {
			hero.Name, companyChanged = name, true
		}
	}
	if edit.CompanyGold != nil && row.company.Purse != *edit.CompanyGold {
		row.company.Purse, companyChanged = *edit.CompanyGold, true
	}
	if companyChanged {
		company, err := founder.Save(ctx, tx, founderRuler(row.snapshot.Scope), row.company)
		if err != nil {
			return err
		}
		row.company = company
	}
	if edit.TownGold != nil && row.town.Stores.Gold != *edit.TownGold {
		if row.town.Revision == math.MaxInt64 {
			return errOperatorPlayerChanged
		}
		row.town.Stores.Gold = *edit.TownGold
		row.town.Revision++
		if err := saveTown(ctx, tx, row.seat, row.town); err != nil {
			return err
		}
	}
	if edit.RemainingMovement != nil && row.snapshot.RemainingMovement != *edit.RemainingMovement {
		if row.snapshot.Revision == math.MaxInt64 {
			return errOperatorPlayerChanged
		}
		next := row.snapshot.Revision + 1
		written, err := tx.ExecContext(ctx, `INSERT INTO movement(world_id,ruler_id,board_day,revision,remaining)
			VALUES (?,?,?,?,?) ON CONFLICT(world_id,ruler_id,board_day) DO UPDATE
			SET revision=excluded.revision, remaining=excluded.remaining WHERE movement.revision=?`,
			row.snapshot.WorldID, row.snapshot.RulerID, row.snapshot.BoardDay, next, *edit.RemainingMovement, row.snapshot.Revision)
		if err != nil {
			return err
		}
		if count, err := written.RowsAffected(); err != nil {
			return err
		} else if count != 1 {
			return errOperatorPlayerChanged
		}
		row.snapshot.Revision, row.snapshot.RemainingMovement = next, *edit.RemainingMovement
	}
	return nil
}
