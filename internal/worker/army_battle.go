package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

var (
	errFieldSite        = errors.New("bring two eligible armies to the same hex before beginning a field battle")
	errFieldUnavailable = errors.New("the field battle is unavailable to this ruler")
	errFieldRevision    = errors.New("the battlefield has advanced; inspect its current revision")
)

const armyBattleMigration = `
	CREATE TABLE army_battles (
		world_id TEXT NOT NULL REFERENCES world(id),
		id TEXT NOT NULL,
		attacker TEXT NOT NULL,
		defender TEXT NOT NULL,
		revision INTEGER NOT NULL,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id, id)
	) STRICT;
	CREATE INDEX attacking_battles ON army_battles(world_id, attacker, revision);
	CREATE INDEX defending_battles ON army_battles(world_id, defender, revision);`

type savedFieldBattle struct {
	ConvoyEscort  bool `json:"convoy_escort,omitempty"`
	DefendRetreat int  `json:"defend_retreat,omitempty"`
	world.FieldBattle
	Seed uint64 `json:"seed"`
}

func (f savedFieldBattle) view(owner string) world.FieldBattle {
	view := f.FieldBattle
	view.Scene.Seed = 0
	view.Scene.Pieces = slices.Clone(view.Scene.Pieces)
	for i := range view.Scene.Pieces {
		if p := &view.Scene.Pieces[i]; p.Owner != owner && p.Hero != nil {
			p.Hero = &armybattle.Hero{Weapon: p.Hero.Weapon}
		}
	}
	return view
}

func saveFieldBattle(ctx context.Context, tx *sql.Tx, worldID string, field savedFieldBattle) error {
	data, err := json.Marshal(field)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO army_battles(world_id,id,attacker,defender,revision,document)
		VALUES (?,?,?,?,?,?) ON CONFLICT(world_id,id) DO UPDATE SET revision=excluded.revision, document=excluded.document`,
		worldID, field.ID, field.Scene.Attacker, field.Scene.Defender, field.Revision, data)
	if err != nil {
		return err
	}
	return convoyDeadline(ctx, tx, worldID, field)
}

func loadFieldBattle(ctx context.Context, tx *sql.Tx, scope world.Scope, id string) (savedFieldBattle, error) {
	var data []byte
	err := tx.QueryRowContext(ctx, `SELECT document FROM army_battles WHERE world_id=? AND id=? AND (attacker=? OR defender=?)`,
		scope.WorldID, id, scope.RulerID, scope.RulerID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return savedFieldBattle{}, errFieldUnavailable
	}
	if err != nil {
		return savedFieldBattle{}, err
	}
	var out savedFieldBattle
	err = json.Unmarshal(data, &out)
	out.Scene.Seed = out.Seed
	return out, err
}

func (s *store) fieldBattles(ctx context.Context, scope world.Scope) (world.FieldBattles, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.FieldBattles{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.FieldBattles{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.FieldBattles{}, err
	}
	view := world.FieldBattles{Battles: []world.FieldBattle{}, Targets: []world.FieldTarget{}}
	rows, err := tx.QueryContext(ctx, `SELECT document FROM army_battles WHERE world_id=? AND (attacker=? OR defender=?)
		ORDER BY CASE WHEN json_extract(CAST(document AS TEXT),'$.scene.winner') IS NULL THEN 0 ELSE 1 END,
		rowid DESC LIMIT 30`, scope.WorldID, scope.RulerID, scope.RulerID)
	if err != nil {
		return view, err
	}
	for rows.Next() {
		var data []byte
		var game savedFieldBattle
		if err := rows.Scan(&data); err != nil {
			rows.Close()
			return view, err
		}
		if err := json.Unmarshal(data, &game); err != nil {
			rows.Close()
			return view, err
		}
		view.Battles = append(view.Battles, game.view(scope.RulerID))
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return view, err
	}
	view.Targets, err = fieldTargets(ctx, tx, scope)
	if err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func fieldTargets(ctx context.Context, tx *sql.Tx, scope world.Scope) ([]world.FieldTarget, error) {
	state, err := loadArmy(ctx, tx, founderRuler(scope))
	if err != nil {
		return nil, err
	}
	stationed := make(map[travel.Hex][]string)
	for id, own := range state.Groups {
		if own.Engagement == "" {
			stationed[own.At] = append(stationed[own.At], id)
		}
	}
	targets := []world.FieldTarget{}
	if len(stationed) == 0 {
		return targets, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.ruler_id,r.display_name,a.document FROM ruler_armies a
		JOIN rulers r ON r.world_id=a.world_id AND r.ruler_id=a.ruler_id WHERE a.world_id=? AND a.ruler_id<>?`,
		scope.WorldID, scope.RulerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var other world.PublicRuler
		var data []byte
		if err := rows.Scan(&other.ID, &other.Name, &data); err != nil {
			return nil, err
		}
		army := formation.Empty()
		if err := json.Unmarshal(data, &army); err != nil {
			return nil, err
		}
		for id, group := range army.Groups {
			if group.Engagement != "" {
				continue
			}
			for _, own := range stationed[group.At] {
				targets = append(targets, world.FieldTarget{OwnArmy: own, Ruler: other, Army: id, At: group.At})
			}
		}
	}
	slices.SortFunc(targets, func(a, b world.FieldTarget) int {
		return strings.Compare(a.Ruler.ID+"/"+a.Army+"/"+a.OwnArmy, b.Ruler.ID+"/"+b.Army+"/"+b.OwnArmy)
	})
	return targets, rows.Err()
}

func (s *store) startFieldBattle(ctx context.Context, request world.FieldBattleStart) (world.FieldBattleReceipt, error) {
	payload := struct {
		world.FieldBattleStart
		Family string `json:"family"`
	}{request, "battle_start"}
	return commitGameCommand(ctx, s, request.Scope, request.CommandID, payload, func(tx *sql.Tx, lead world.Scope) (world.FieldBattleReceipt, error) {
		if request.Opponent == lead.RulerID || !validID.MatchString(request.Opponent) {
			return world.FieldBattleReceipt{}, errFieldSite
		}
		defender := world.Scope{WorldID: lead.WorldID, RulerID: request.Opponent}
		attackArmy, err := loadArmy(ctx, tx, founderRuler(lead))
		if err != nil {
			return world.FieldBattleReceipt{}, err
		}
		defendArmy, err := loadArmy(ctx, tx, founderRuler(defender))
		if err != nil {
			return world.FieldBattleReceipt{}, err
		}
		attackGroup, a := attackArmy.Groups[request.Army]
		defendGroup, d := defendArmy.Groups[request.Target]
		if !a || !d || !battleGroupAvailable(attackGroup) || !battleGroupAvailable(defendGroup) || attackGroup.At != defendGroup.At {
			return world.FieldBattleReceipt{}, errFieldSite
		}
		field, err := s.openFieldBattle(ctx, tx, lead, defender, &attackArmy, &defendArmy, attackGroup, defendGroup, request.Heroes, defendGroup.CompanyDefense)
		if err != nil {
			return world.FieldBattleReceipt{}, err
		}
		if err := s.attachSiegeRelief(ctx, tx, lead.WorldID, &field); err != nil {
			return world.FieldBattleReceipt{}, err
		}
		return world.FieldBattleReceipt{CommandID: request.CommandID, Battle: field.view(lead.RulerID)}, nil
	})
}

func battleGroupAvailable(g formation.Group) bool {
	return g.Engagement == "" && len(g.Units) > 0
}

func (s *store) openFieldBattle(ctx context.Context, tx *sql.Tx, lead, defender world.Scope, attackArmy, defendArmy *formation.State,
	attackGroup, defendGroup formation.Group, bringHeroes, defendHeroes bool) (savedFieldBattle, error) {
	cal, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return savedFieldBattle{}, err
	}
	id := "field:" + rand.Text()
	armyA, err := lockFieldSide(ctx, tx, id, lead, attackArmy, attackGroup, armybattle.Attacker, bringHeroes, cal.CampaignTime)
	if err != nil {
		return savedFieldBattle{}, err
	}
	armyD, err := lockFieldSide(ctx, tx, id, defender, defendArmy, defendGroup, armybattle.Defender, defendHeroes, cal.CampaignTime)
	if err != nil {
		return savedFieldBattle{}, err
	}
	region, err := loadRegion(ctx, tx, lead.WorldID)
	if err != nil {
		return savedFieldBattle{}, err
	}
	var seed [8]byte
	rand.Read(seed[:])
	game, err := armybattle.New(lead.RulerID, defender.RulerID, region.At(attackGroup.At).Terrain,
		armyA, armyD, binary.LittleEndian.Uint64(seed[:]))
	if err != nil {
		return savedFieldBattle{}, err
	}
	field := savedFieldBattle{FieldBattle: world.FieldBattle{ID: id, Revision: 1, At: attackGroup.At,
		Attacking: attackGroup.ID, Defending: defendGroup.ID, Scene: game}, Seed: game.Seed}
	if err := saveFieldBattle(ctx, tx, lead.WorldID, field); err != nil {
		return savedFieldBattle{}, err
	}
	if err := s.tradeNotice(ctx, tx, defender.RulerID, id+":mustered", "An army has taken the field",
		fmt.Sprintf("Formations have met at %d,%d. Open Retinue and formations to command your forces.", field.At.Q, field.At.R),
		cal.CampaignTime); err != nil {
		return savedFieldBattle{}, err
	}
	return field, nil
}

func lockFieldSide(ctx context.Context, tx *sql.Tx, id string, scope world.Scope, army *formation.State, group formation.Group,
	side armybattle.Side, bringHeroes bool, at time.Time) ([]armybattle.Piece, error) {
	pieces := make([]armybattle.Piece, 0, len(group.Units)+6)
	for _, ref := range group.Units {
		unit := army.Units[ref]
		if unit.Ready && !unit.Lost && unit.HP > 0 {
			pieces = append(pieces, armybattle.Formation(scope.RulerID, side, unit))
		}
	}
	key := founderRuler(scope)
	if bringHeroes {
		current, err := loadLocation(ctx, tx, scope)
		if err != nil {
			return nil, err
		}
		if current.Interior == "" && current.Hex.At == group.At {
			company, err := founder.Load(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			for _, hero := range company.Heroes {
				if hero.Condition() == founder.Conscious {
					pieces = append(pieces, armybattle.Adventurer(scope.RulerID, side, hero))
				}
			}
			if len(pieces) > len(group.Units) {
				if _, err := saveLocation(ctx, tx, scope, current, group.At, id); err != nil {
					return nil, err
				}
			}
		}
	}
	if group.ID == "" {
		return pieces, nil
	}
	group.Pause(at)
	group.Engagement = id
	if err := detachEscort(ctx, tx, scope, group.ID); err != nil {
		return nil, err
	}
	updateUnitRest(army, group, at)
	army.Groups[group.ID] = group
	army.Revision++
	return pieces, saveArmy(ctx, tx, key, *army)
}

func (s *store) orderFieldBattle(ctx context.Context, request world.FieldBattleOrder) (world.FieldBattleReceipt, error) {
	payload := struct {
		world.FieldBattleOrder
		Family string `json:"family"`
	}{request, "battle_order"}
	return commitGameCommand(ctx, s, request.Scope, request.CommandID, payload, func(tx *sql.Tx, scope world.Scope) (world.FieldBattleReceipt, error) {
		field, err := loadFieldBattle(ctx, tx, scope, request.Battle)
		if err != nil {
			return world.FieldBattleReceipt{}, err
		}
		if field.Revision != request.Revision {
			return world.FieldBattleReceipt{}, errFieldRevision
		}
		next, err := armybattle.Apply(field.Scene, scope.RulerID, request.Order)
		if err != nil {
			return world.FieldBattleReceipt{}, err
		}
		cal, err := s.loadCalendar(ctx, tx)
		if err != nil {
			return world.FieldBattleReceipt{}, err
		}
		if (field.Wagon != "" || field.Siege != "") && next.Active != field.Scene.Active {
			field.Decision = cal.CampaignTime.Add(convoyDecisionTime)
		}
		if field.Wagon != "" && next.Round > 12 && next.Winner == "" {
			next.Winner = armybattle.Defender
		}
		field.Scene, field.Revision = next, field.Revision+1
		if next.Winner != "" {
			if err := s.settleFieldBattleAt(ctx, tx, field, cal.CampaignTime); err != nil {
				return world.FieldBattleReceipt{}, err
			}
			if field.Wagon != "" {
				if err := s.settleConvoy(ctx, tx, field, cal.CampaignTime); err != nil {
					return world.FieldBattleReceipt{}, err
				}
			}
			if field.Siege != "" {
				if err := s.settleSiegeBattle(ctx, tx, field, cal.CampaignTime); err != nil {
					return world.FieldBattleReceipt{}, err
				}
			}
		}
		if err := saveFieldBattle(ctx, tx, scope.WorldID, field); err != nil {
			return world.FieldBattleReceipt{}, err
		}
		return world.FieldBattleReceipt{CommandID: request.CommandID, Battle: field.view(scope.RulerID)}, nil
	})
}

func (s *store) settleFieldBattleAt(ctx context.Context, tx *sql.Tx, battle savedFieldBattle, at time.Time) error {
	region, err := loadRegion(ctx, tx, s.worldID)
	if err != nil {
		return err
	}
	for _, side := range []struct {
		id    string
		group string
		kind  armybattle.Side
	}{{battle.Scene.Attacker, battle.Attacking, armybattle.Attacker}, {battle.Scene.Defender, battle.Defending, armybattle.Defender}} {
		scope := world.Scope{WorldID: s.worldID, RulerID: side.id}
		dest := battle.At
		if battle.Scene.Winner != side.kind {
			home, err := settledAt(ctx, tx, scope)
			if err != nil {
				return err
			}
			dest = fieldRetreat(region, dest, home)
		}
		if err := saveFieldArmy(ctx, tx, scope, battle, side.group, dest, at); err != nil {
			return err
		}
		if err := saveFieldCompany(ctx, tx, scope, battle, dest); err != nil {
			return err
		}
	}
	return nil
}

func fieldRetreat(region frontier.Region, battle, home travel.Hex) travel.Hex {
	if battle != home {
		route := caravanPath(region, battle, home)
		if len(route) > 1 {
			return route[1]
		}
	}
	for _, near := range frontier.Neighborhood(battle) {
		if region.At(near).Passable {
			return near
		}
	}
	return battle
}

func saveFieldArmy(ctx context.Context, tx *sql.Tx, scope world.Scope, battle savedFieldBattle, groupID string, dest travel.Hex, at time.Time) error {
	key := founderRuler(scope)
	state, err := loadArmy(ctx, tx, key)
	if err != nil {
		return err
	}
	var losses []formation.BattleLoss
	for _, p := range battle.Scene.Pieces {
		if p.Owner == scope.RulerID && p.Hero == nil {
			losses = append(losses, formation.BattleLoss{Unit: p.Record, HP: p.HP, Engaged: p.Engaged})
		}
	}
	state.SettleBattle(battle.ID, losses)
	if group, exists := state.Groups[groupID]; exists {
		state.ShiftGroup(&group, dest)
		group.Engagement = ""
		state.Groups[groupID] = group
		updateUnitRest(&state, group, at)
	}
	if err := recordExploration(ctx, tx, scope, dest); err != nil {
		return err
	}
	return saveArmy(ctx, tx, key, state)
}

func saveFieldCompany(ctx context.Context, tx *sql.Tx, scope world.Scope, battle savedFieldBattle, dest travel.Hex) error {
	var participants []armybattle.Piece
	for _, p := range battle.Scene.Pieces {
		if p.Owner == scope.RulerID && p.Hero != nil {
			participants = append(participants, p)
		}
	}
	if len(participants) == 0 {
		return nil
	}
	key := founderRuler(scope)
	company, err := founder.Load(ctx, tx, key)
	if err != nil {
		return err
	}
	for _, p := range participants {
		index := slices.IndexFunc(company.Heroes, func(h founder.Hero) bool { return h.ID == p.Record })
		if index < 0 {
			return errFieldUnavailable
		}
		hero := &company.Heroes[index]
		hero.HP, hero.Stabilized = p.HP, false
		for i := range hero.Prepared {
			switch hero.Prepared[i].Spell {
			case founder.Cure:
				hero.Prepared[i].Remaining = p.Hero.Cures
			case founder.Spell(armybattle.Fireball):
				hero.Prepared[i].Remaining = p.Hero.Fires
			}
		}
		if ammo := p.Hero.Weapon.Ammunition; ammo != "" {
			original := 0
			for _, item := range hero.Gear.Pack {
				if item.ID == ammo {
					original += item.Quantity
				}
			}
			if err := spendFounderAmmunition(hero, ammo, max(0, original-p.Hero.Arrows)); err != nil {
				return err
			}
		}
	}
	if _, err := founder.Save(ctx, tx, key, company); err != nil {
		return err
	}
	current, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return err
	}
	if current.Interior == battle.ID {
		_, err = saveLocation(ctx, tx, scope, current, dest, "")
	}
	return err
}

func (s *store) fieldBattleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/army/battles", westgateHandler(s.fieldBattles))
	mux.HandleFunc("POST /v1/army/battles/start", westgateHandler(s.startFieldBattle))
	mux.HandleFunc("POST /v1/army/battles/order", westgateHandler(s.orderFieldBattle))
}

func (s *store) registerFieldBattleTools(server *doormcp.Server) {
	doormcp.AddTool(server, "inspect_field_battles", "Read your field battles and armies visibly co-located with yours.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.FieldBattles, error) {
			view, err := s.fieldBattles(ctx, mcpScope(c, in.Session))
			return view, mcpGameError(err)
		})
	doormcp.AddTool(server, "start_field_battle", "Commit a field battle with a co-located army. Include conscious company members only if they are present.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string `json:"command_id"`
			Army      string `json:"your_army"`
			Opponent  string `json:"other_ruler_id"`
			Target    string `json:"other_army"`
			Heroes    bool   `json:"include_company,omitempty"`
		}) (world.FieldBattleReceipt, error) {
			out, err := s.startFieldBattle(ctx, world.FieldBattleStart{Scope: mcpScope(c, in.Session), CommandID: in.CommandID,
				Army: in.Army, Opponent: in.Opponent, Target: in.Target, Heroes: in.Heroes})
			return out, mcpGameError(err)
		})
	doormcp.AddTool(server, "field_battle_act", "Commit one tactical order under the current side's authority.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string           `json:"command_id"`
			Battle    string           `json:"battle_id"`
			Revision  int64            `json:"expected_revision"`
			Order     armybattle.Order `json:"order"`
		}) (world.FieldBattleReceipt, error) {
			out, err := s.orderFieldBattle(ctx, world.FieldBattleOrder{Scope: mcpScope(c, in.Session), CommandID: in.CommandID,
				Battle: in.Battle, Revision: in.Revision, Order: in.Order})
			return out, mcpGameError(err)
		})
}
