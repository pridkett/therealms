package worker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

const recruitmentMigration = `
	CREATE TABLE recruitment_offers (
		world_id TEXT NOT NULL, ruler_id TEXT NOT NULL, venue TEXT NOT NULL,
		offer BLOB NOT NULL, resolved INTEGER NOT NULL DEFAULT 0 CHECK (resolved IN (0,1)),
		PRIMARY KEY (world_id,ruler_id,venue),
		FOREIGN KEY (world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
	CREATE TABLE recruitment_rerolls (
		world_id TEXT NOT NULL, ruler_id TEXT NOT NULL, board_day TEXT NOT NULL,
		spent INTEGER NOT NULL CHECK (spent BETWEEN 1 AND 10),
		PRIMARY KEY (world_id,ruler_id,board_day),
		FOREIGN KEY (world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;
`

const dailyRecruitRerolls = 10

var (
	errRecruitVenue = errors.New("meet a recruit outside or visit a guild you can enter")
	errRecruitLimit = errors.New("field a conscious adventurer and leave a place in the company before recruiting")
	errRecruitOffer = errors.New("that recruit offer has changed")
	errRecruitRolls = errors.New("no guild rerolls remain for this board day")
)

type guildVenue struct {
	host   world.PublicRuler
	town   string
	origin string
}

func guildHere(ctx context.Context, tx *sql.Tx, scope world.Scope, location world.Location) (guildVenue, error) {
	host, err := localTownOrigin(ctx, tx, scope, location)
	if err != nil || host == "" {
		return guildVenue{}, err
	}
	access, err := townAccess(ctx, tx, scope, host)
	if err != nil || !access.Guild {
		return guildVenue{}, err
	}
	settlement, err := founder.Load(ctx, tx, founder.Key{WorldID: scope.WorldID, RulerID: host})
	if err != nil {
		return guildVenue{}, err
	}
	return guildVenue{host: access.Host, town: settlement.Town.Name, origin: host}, nil
}

type recruitmentState struct {
	view    world.RecruitmentView
	company founder.State
	venue   string
}

func (s *store) loadRecruitment(ctx context.Context, tx *sql.Tx, scope world.Scope) (recruitmentState, error) {
	company, err := founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return recruitmentState{}, err
	}
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return recruitmentState{}, err
	}
	hall, err := guildHere(ctx, tx, scope, location)
	if err != nil {
		return recruitmentState{}, err
	}
	view := world.RecruitmentView{
		Location: location.Hex.Name, Company: company.Heroes, Revision: company.Revision,
		Vacancies: max(0, founder.MaxHeroes-len(company.Heroes)), RerollDay: scope.BoardDay,
	}
	var spent int
	err = tx.QueryRowContext(ctx, `SELECT spent FROM recruitment_rerolls WHERE world_id=? AND ruler_id=? AND board_day=?`,
		scope.WorldID, scope.RulerID, scope.BoardDay).Scan(&spent)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return recruitmentState{}, err
	}
	view.Rerolls = dailyRecruitRerolls - spent
	calendar, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return recruitmentState{}, err
	}
	view.NextRollover = calendar.NextWallRollover
	median, ceiling, conscious := founder.RecruitLevels(company.Heroes)
	if len(company.Heroes) == 0 && hall.host.ID == scope.RulerID {
		median, ceiling, conscious = 1, 1, true
	}
	view.Ceiling = ceiling
	view.CanRecruit = company.Confirmed && company.Town != nil && conscious && view.Vacancies > 0 && location.Interior == ""
	var venue string
	var wanderSeed uint64
	if hall.host.ID != "" {
		venue, view.Hall, view.Location = "guild:"+hall.host.ID, &hall.host, hall.town
	} else if view.CanRecruit {
		venue, wanderSeed, err = wanderingVenue(ctx, tx, scope, location.Hex.At)
		if err != nil {
			return recruitmentState{}, err
		}
	}
	out := recruitmentState{view: view, company: company, venue: venue}
	if venue == "" || !view.CanRecruit {
		return out, nil
	}
	var data []byte
	var resolved bool
	err = tx.QueryRowContext(ctx, `SELECT offer,resolved FROM recruitment_offers WHERE world_id=? AND ruler_id=? AND venue=?`,
		scope.WorldID, scope.RulerID, venue).Scan(&data, &resolved)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if hall.host.ID == "" {
			offer, err := s.makeWanderingRecruit(company, median, ceiling, wanderSeed)
			if err != nil {
				return recruitmentState{}, err
			}
			if err := saveRecruitOffer(ctx, tx, scope, venue, offer, false); err != nil {
				return recruitmentState{}, err
			}
			out.view.Offer = &offer
		}
	case err != nil:
		return recruitmentState{}, err
	case !resolved:
		if err := json.Unmarshal(data, &out.view.Offer); err != nil {
			return recruitmentState{}, err
		}
		// A company can hire a namesake elsewhere while this offer waits.
		offer := out.view.Offer
		if name := recruitName(offer.Hero.Name, company.Heroes); name != offer.Hero.Name {
			offer.Hero.Name = name
			offer.Revision++
			if err := saveRecruitOffer(ctx, tx, scope, venue, *offer, false); err != nil {
				return recruitmentState{}, err
			}
		}
	}
	return out, nil
}

func wanderingVenue(ctx context.Context, tx *sql.Tx, scope world.Scope, at travel.Hex) (string, uint64, error) {
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return "", 0, err
	}
	loc := region.At(at)
	if !loc.Road || !loc.Passable || loc.Service != "" || at == travel.Home || at == travel.PumpHouse {
		return "", 0, nil
	}
	venue := fmt.Sprintf("road:%d,%d", at.Q, at.R)
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d/%s/%s", region.Seed, scope.RulerID, venue)))
	seed := binary.BigEndian.Uint64(hash[:8])
	if at != (travel.Hex{Q: 1}) && seed%7 != 0 {
		return "", 0, nil
	}
	return venue, seed, nil
}

func recruitName(preferred string, heroes []founder.Hero) string {
	for _, name := range []string{preferred, "Brin", "Nessa", "Hale", "Aisla", "Tern", "Rowan"} {
		if !slices.ContainsFunc(heroes, func(h founder.Hero) bool { return strings.EqualFold(h.Name, name) }) {
			return name
		}
	}
	// Only companies with fewer than six heroes can recruit.
	return preferred
}

func (s *store) makeWanderingRecruit(company founder.State, median, ceiling int, seed uint64) (world.RecruitOffer, error) {
	options := founder.Classes()
	class := options[int(seed%uint64(len(options)))].ID
	level := min(ceiling, max(1, median+int((seed>>32)%3)-1))
	names := []string{"Brin", "Nessa", "Hale", "Aisla", "Tern"}
	hero, err := founder.NewRecruit(class, rand.Text(), recruitName(names[(seed>>8)%uint64(len(names))], company.Heroes), company.Town.ID, level)
	if err != nil {
		return world.RecruitOffer{}, err
	}
	hero.Ancestry = s.newHeroAncestry()
	hero, err = founder.RerollRecruit(hero, seed)
	return world.RecruitOffer{Source: "wilderness", Revision: 1, Hero: hero}, err
}

func saveRecruitOffer(ctx context.Context, tx *sql.Tx, scope world.Scope, venue string, offer world.RecruitOffer, resolved bool) error {
	data, err := json.Marshal(offer)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO recruitment_offers(world_id,ruler_id,venue,offer,resolved) VALUES(?,?,?,?,?)
		ON CONFLICT(world_id,ruler_id,venue) DO UPDATE SET offer=excluded.offer,resolved=excluded.resolved`,
		scope.WorldID, scope.RulerID, venue, data, resolved)
	return err
}

func (s *store) recruitmentView(ctx context.Context, scope world.Scope) (world.RecruitmentView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.RecruitmentView{}, err
	}
	defer tx.Rollback()
	if _, err := s.catchUp(ctx, tx); err != nil {
		return world.RecruitmentView{}, err
	}
	if err := s.resolveSession(ctx, tx, &scope, true); err != nil {
		return world.RecruitmentView{}, err
	}
	guild, err := s.loadRecruitment(ctx, tx, scope)
	if err != nil {
		return world.RecruitmentView{}, err
	}
	return guild.view, tx.Commit()
}

func (s *store) orderRecruit(ctx context.Context, req world.RecruitOrder) (world.RecruitReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req,
		func(tx *sql.Tx, scope world.Scope) (world.RecruitReceipt, error) {
			switch req.Action {
			case "hire", "reroll", "pass", "dismiss":
				if strings.TrimSpace(req.HeroID) == "" {
					return world.RecruitReceipt{}, fmt.Errorf("%w: hero_id is required for %s", errInput, req.Action)
				}
				if req.Action != "dismiss" && req.OfferRevision == 0 {
					return world.RecruitReceipt{}, fmt.Errorf("%w: expected_offer_revision is required for %s", errInput, req.Action)
				}
			case "request":
				if req.Class == "" {
					return world.RecruitReceipt{}, fmt.Errorf("%w: class is required for request", errInput)
				}
			}
			if err := ensureCourtRosterFree(ctx, tx, scope); err != nil {
				return world.RecruitReceipt{}, err
			}
			current, err := s.loadRecruitment(ctx, tx, scope)
			if err != nil {
				return world.RecruitReceipt{}, err
			}
			if current.company.Revision != req.Revision {
				return world.RecruitReceipt{}, founder.ErrRevision
			}
			if current.venue == "" {
				return world.RecruitReceipt{}, errRecruitVenue
			}
			if !current.view.CanRecruit && req.Action != "dismiss" {
				return world.RecruitReceipt{}, errRecruitLimit
			}
			if err := s.applyRecruitOrder(ctx, tx, scope, current, req); err != nil {
				return world.RecruitReceipt{}, err
			}
			next, err := s.loadRecruitment(ctx, tx, scope)
			return world.RecruitReceipt{CommandID: req.CommandID, View: next.view}, err
		})
}

func (s *store) applyRecruitOrder(ctx context.Context, tx *sql.Tx, scope world.Scope, current recruitmentState, req world.RecruitOrder) error {
	hall := current.view.Hall != nil
	company, offer := current.company, current.view.Offer
	switch req.Action {
	case "request":
		if !hall {
			return errRecruitVenue
		}
		if offer != nil && offer.Hero.Class == req.Class {
			return nil
		}
		draft, err := founder.DefaultDraft(req.Class)
		if err != nil {
			return err
		}
		median, _, _ := founder.RecruitLevels(company.Heroes)
		hero, err := founder.NewRecruit(req.Class, rand.Text(), recruitName(draft.Name, company.Heroes), company.Town.ID, max(1, min(median, current.view.Ceiling)))
		if err != nil {
			return err
		}
		hero.Ancestry = s.newHeroAncestry()
		return saveRecruitOffer(ctx, tx, scope, current.venue, world.RecruitOffer{Source: "guild", Revision: 1, Hero: hero}, false)
	case "dismiss":
		if !hall || current.view.Hall.ID != scope.RulerID {
			return errRecruitVenue
		}
		index := slices.IndexFunc(company.Heroes, func(h founder.Hero) bool { return h.ID == req.HeroID })
		if index < 0 {
			return errRecruitOffer
		}
		// The ruler keeps recovered equipment. Issued gear remains with the recruit.
		if _, err := tx.ExecContext(ctx, `UPDATE recovered_equipment SET holder_hero='',revision=revision+1
			WHERE world_id=? AND holder_ruler=? AND holder_hero=? AND status='carried'`,
			scope.WorldID, scope.RulerID, req.HeroID); err != nil {
			return err
		}
		company.Heroes = slices.Delete(company.Heroes, index, index+1)
		_, err := founder.Save(ctx, tx, founderRuler(scope), company)
		return err
	case "reroll", "hire", "pass":
		if offer == nil || offer.Hero.ID != req.HeroID || offer.Revision != req.OfferRevision {
			return errRecruitOffer
		}
	default:
		return errInput
	}

	switch req.Action {
	case "reroll":
		if !hall || offer.Source != "guild" {
			return errRecruitVenue
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO recruitment_rerolls(world_id,ruler_id,board_day,spent) VALUES(?,?,?,1)
			ON CONFLICT(world_id,ruler_id,board_day) DO UPDATE SET spent=spent+1 WHERE spent < ?`,
			scope.WorldID, scope.RulerID, scope.BoardDay, dailyRecruitRerolls)
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil || count == 0 {
			if err != nil {
				return err
			}
			return errRecruitRolls
		}
		var seed [8]byte
		rand.Read(seed[:])
		offer.Hero, err = founder.RerollRecruit(offer.Hero, binary.BigEndian.Uint64(seed[:]))
		if err != nil {
			return err
		}
		offer.Revision++
		return saveRecruitOffer(ctx, tx, scope, current.venue, *offer, false)
	case "hire":
		if offer.Hero.Level > current.view.Ceiling {
			return errRecruitLimit
		}
		company.Heroes = append(company.Heroes, offer.Hero)
		if _, err := founder.Save(ctx, tx, founderRuler(scope), company); err != nil {
			return err
		}
	}
	if hall {
		_, err := tx.ExecContext(ctx, `DELETE FROM recruitment_offers WHERE world_id=? AND ruler_id=? AND venue=?`,
			scope.WorldID, scope.RulerID, current.venue)
		return err
	}
	return saveRecruitOffer(ctx, tx, scope, current.venue, *offer, true)
}
