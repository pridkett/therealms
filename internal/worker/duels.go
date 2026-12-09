package worker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const duelMigration = `
	CREATE TABLE party_duels (
		world_id TEXT NOT NULL,
		id TEXT NOT NULL,
		proposer TEXT NOT NULL,
		recipient TEXT NOT NULL,
		status TEXT NOT NULL CHECK(status IN ('offered','declined','lapsed','live','finished')),
		due_ns INTEGER NOT NULL DEFAULT 0,
		document BLOB NOT NULL,
		PRIMARY KEY(world_id,id),
		FOREIGN KEY(world_id,proposer) REFERENCES rulers(world_id,ruler_id),
		FOREIGN KEY(world_id,recipient) REFERENCES rulers(world_id,ruler_id),
		CHECK(proposer<>recipient)
	) STRICT;
	CREATE INDEX current_duels ON party_duels(world_id,status);
	CREATE INDEX proposer_duels ON party_duels(world_id,proposer);
	CREATE INDEX recipient_duels ON party_duels(world_id,recipient);
	CREATE TABLE duel_presence (
		world_id TEXT NOT NULL,
		duel_id TEXT NOT NULL,
		ruler_id TEXT NOT NULL,
		grace_ns INTEGER NOT NULL CHECK(grace_ns>=0),
		lost_ns INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(world_id,duel_id,ruler_id),
		FOREIGN KEY(world_id,duel_id) REFERENCES party_duels(world_id,id),
		FOREIGN KEY(world_id,ruler_id) REFERENCES rulers(world_id,ruler_id)
	) STRICT;

	CREATE TRIGGER lapse_duel_after_roster_update AFTER UPDATE OF state ON founder_rosters
	WHEN json_extract(CAST(old.state AS TEXT),'$.heroes') IS NOT json_extract(CAST(new.state AS TEXT),'$.heroes')
	BEGIN
		UPDATE party_duels SET status='lapsed',document=CAST(json_set(CAST(document AS TEXT),
			'$.Status','lapsed','$.Revision',json_extract(CAST(document AS TEXT),'$.Revision')+1) AS BLOB)
		WHERE world_id=new.world_id AND status='offered' AND (proposer=new.ruler_id OR recipient=new.ruler_id);
	END;
	CREATE TRIGGER lapse_duel_after_location_insert AFTER INSERT ON travel_locations
	BEGIN
		UPDATE party_duels SET status='lapsed',document=CAST(json_set(CAST(document AS TEXT),
			'$.Status','lapsed','$.Revision',json_extract(CAST(document AS TEXT),'$.Revision')+1) AS BLOB)
		WHERE world_id=new.world_id AND status='offered' AND (proposer=new.ruler_id OR recipient=new.ruler_id);
	END;
	CREATE TRIGGER lapse_duel_after_location_update AFTER UPDATE OF q,r,interior ON travel_locations
	WHEN old.q!=new.q OR old.r!=new.r OR old.interior!=new.interior
	BEGIN
		UPDATE party_duels SET status='lapsed',document=CAST(json_set(CAST(document AS TEXT),
			'$.Status','lapsed','$.Revision',json_extract(CAST(document AS TEXT),'$.Revision')+1) AS BLOB)
		WHERE world_id=new.world_id AND status='offered' AND (proposer=new.ruler_id OR recipient=new.ruler_id);
	END;
`

const maxDuelWager = 1000000

var (
	errDuelAvailable = errors.New("the duel or chosen company is unavailable")
	errDuelMeeting   = errors.New("both companies must meet outside a battle or expedition")
	errDuelTerms     = errors.New("choose practice or expressly accept the agreed wounds and wager")
	errDuelRevision  = errors.New("the duel changed; reopen it for current terms or legal orders")
	errDuelFunds     = errors.New("both company purses must cover the quoted wager")
	errDuelRoster    = errors.New("the company must finish its duel before changing its roster")
)

type duelCompany struct {
	Profile world.DuelProfile
	At      world.Location
	Roster  [32]byte
}

type savedDuel struct {
	ID       string
	Revision int64
	Status   world.DuelStatus
	Terms    world.DuelTerms
	Parties  [2]duelCompany
	Battle   expedition.State
	Opening  expedition.State
	Recent   []expedition.Event
	Due      time.Time `json:"-"`
}

func duelScope(worldID, ruler string) world.Scope {
	return world.Scope{WorldID: worldID, RulerID: ruler}
}

func loadDuel(ctx context.Context, tx *sql.Tx, scope world.Scope, id string) (savedDuel, error) {
	row := tx.QueryRowContext(ctx, `SELECT document,due_ns FROM party_duels
		WHERE world_id=? AND id=? AND (proposer=? OR recipient=?)`, scope.WorldID, id, scope.RulerID, scope.RulerID)
	return scanDuel(row.Scan)
}

func scanDuel(scan func(...any) error) (savedDuel, error) {
	var out savedDuel
	var data []byte
	var due int64
	if err := scan(&data, &due); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = errDuelAvailable
		}
		return out, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, err
	}
	if due != 0 {
		out.Due = time.Unix(0, due).UTC()
	}
	return out, nil
}

func (d savedDuel) save(ctx context.Context, tx *sql.Tx, worldID string) error {
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var due int64
	if !d.Due.IsZero() {
		due = d.Due.UnixNano()
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO party_duels(world_id,id,proposer,recipient,status,due_ns,document) VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(world_id,id) DO UPDATE SET status=excluded.status,due_ns=excluded.due_ns,document=excluded.document`,
		worldID, d.ID, d.Parties[0].Profile.Ruler.ID, d.Parties[1].Profile.Ruler.ID, d.Status, due, data)
	return err
}

func duelRows(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]savedDuel, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var duels []savedDuel
	for rows.Next() {
		duel, err := scanDuel(rows.Scan)
		if err != nil {
			return nil, err
		}
		duels = append(duels, duel)
	}
	return duels, rows.Err()
}

func companyDuelQuote(ctx context.Context, tx *sql.Tx, member world.Scope) (duelCompany, founder.State, error) {
	var quote duelCompany
	person, err := contact(ctx, tx, member.WorldID, member.RulerID)
	if err != nil {
		if errors.Is(err, errPactAccess) {
			err = errDuelAvailable
		}
		return quote, founder.State{}, err
	}
	company, err := founder.Load(ctx, tx, founderRuler(member))
	if err != nil {
		return quote, founder.State{}, err
	}
	if !company.Confirmed {
		return quote, company, errDuelAvailable
	}
	at, err := loadLocation(ctx, tx, member)
	if err != nil {
		return quote, company, err
	}
	var following bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM travel_followers WHERE world_id=? AND (leader=? OR guest=?))`,
		member.WorldID, member.RulerID, member.RulerID).Scan(&following)
	if err != nil {
		return quote, company, err
	}
	if at.Interior != "" || following {
		return quote, company, errDuelMeeting
	}
	heroes, err := json.Marshal(company.Heroes)
	if err != nil {
		return quote, company, err
	}
	quote = duelCompany{At: at, Roster: sha256.Sum256(heroes), Profile: world.DuelProfile{Ruler: person}}
	for _, hero := range company.Heroes {
		quote.Profile.Heroes = append(quote.Profile.Heroes, hero.Name)
	}
	return quote, company, nil
}

func (d savedDuel) validate(ctx context.Context, tx *sql.Tx, worldID string) ([2]founder.State, error) {
	var companies [2]founder.State
	for i, pinned := range d.Parties {
		member := duelScope(worldID, pinned.Profile.Ruler.ID)
		quote, company, err := companyDuelQuote(ctx, tx, member)
		if err != nil {
			return companies, err
		}
		if quote.At != pinned.At || quote.Roster != pinned.Roster {
			return companies, errDuelRevision
		}
		companies[i] = company
	}
	return companies, nil
}

func (s *store) offerDuel(ctx context.Context, tx *sql.Tx, scope world.Scope, order world.DuelCommand) (savedDuel, error) {
	if !validID.MatchString(order.Target) || scope.RulerID == order.Target {
		return savedDuel{}, errDuelAvailable
	}
	if order.Terms.Wager < 0 || order.Terms.Wager > maxDuelWager || !order.Terms.Consequential && order.Terms.Wager != 0 {
		return savedDuel{}, errDuelTerms
	}
	d := savedDuel{ID: rand.Text(), Revision: 1, Terms: order.Terms, Status: world.DuelOffered}
	for i, member := range [2]world.Scope{scope, duelScope(scope.WorldID, order.Target)} {
		quote, _, err := companyDuelQuote(ctx, tx, member)
		if err != nil {
			return savedDuel{}, err
		}
		d.Parties[i] = quote
	}
	if d.Parties[0].At.Hex.At != d.Parties[1].At.Hex.At {
		return savedDuel{}, errDuelMeeting
	}
	var open bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM party_duels WHERE world_id=? AND status='offered'
		AND ((proposer=? AND recipient=?) OR (proposer=? AND recipient=?)))`, scope.WorldID,
		scope.RulerID, order.Target, order.Target, scope.RulerID).Scan(&open)
	if err != nil {
		return savedDuel{}, err
	}
	if open {
		return savedDuel{}, errDuelAvailable
	}
	return d, d.save(ctx, tx, scope.WorldID)
}

func expireDuelOffer(err error) bool {
	return errors.Is(err, errDuelRevision) || errors.Is(err, errDuelAvailable) || errors.Is(err, errDuelMeeting)
}

func (s *store) acceptDuel(ctx context.Context, tx *sql.Tx, worldID string, d *savedDuel) error {
	companies, err := d.validate(ctx, tx, worldID)
	if expireDuelOffer(err) {
		d.Status = world.DuelLapsed
		return nil
	}
	if err != nil {
		return err
	}
	var parties [2]expedition.PartyInput
	for i, company := range companies {
		if company.Purse < d.Terms.Wager {
			return errDuelFunds
		}
		parties[i] = expedition.PartyInput{RulerID: d.Parties[i].Profile.Ruler.ID, Heroes: company.Heroes}
	}
	key := sha256.Sum256([]byte(worldID + "/duel/" + d.ID))
	d.Battle, err = expedition.NewDuel(parties, binary.LittleEndian.Uint64(key[:8]), !d.Terms.Consequential)
	if err != nil {
		return err
	}
	d.Opening = d.Battle
	d.Status = world.DuelLive
	cal, err := s.loadCalendar(ctx, tx)
	if err != nil {
		return err
	}
	d.Due = cal.CampaignTime.Add(s.decisionWindow())
	if err := d.save(ctx, tx, worldID); err != nil {
		return err
	}
	for i, party := range parties {
		scope := duelScope(worldID, party.RulerID)
		if d.Terms.Wager > 0 {
			companies[i].Purse -= d.Terms.Wager
			if _, err := founder.Save(ctx, tx, founderRuler(scope), companies[i]); err != nil {
				return err
			}
		}
		at := d.Parties[i].At
		if _, err := saveLocation(ctx, tx, scope, at, at.Hex.At, world.DuelSite); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO duel_presence(world_id,duel_id,ruler_id,grace_ns) VALUES (?,?,?,?)`,
			worldID, d.ID, party.RulerID, int64(battleReconnectGrace)); err != nil {
			return err
		}
	}
	return nil
}

func (s *store) orderDuel(ctx context.Context, in world.DuelCommand) (world.DuelReceipt, error) {
	payload := struct {
		world.DuelCommand
		Family string `json:"family"`
	}{in, "duel"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.DuelReceipt, error) {
			out := world.DuelReceipt{CommandID: in.CommandID}
			cal, err := s.loadCalendar(ctx, tx)
			if err != nil {
				return out, err
			}
			if in.Action == "offer" {
				d, err := s.offerDuel(ctx, tx, scope, in)
				out.Duel = d.view(scope.RulerID, cal.CampaignTime, nil)
				return out, err
			}
			d, err := loadDuel(ctx, tx, scope, in.ID)
			if err != nil {
				return out, err
			}
			if d.Revision != in.Revision {
				return out, errDuelRevision
			}
			d.Revision++
			switch in.Action {
			case "accept", "decline", "cancel":
				if d.Status != world.DuelOffered {
					return out, errDuelAvailable
				}
				if in.Action == "cancel" && scope.RulerID != d.Parties[0].Profile.Ruler.ID ||
					in.Action != "cancel" && scope.RulerID != d.Parties[1].Profile.Ruler.ID {
					return out, errDuelAvailable
				}
				if in.Action == "accept" {
					if in.Terms != d.Terms {
						return out, errDuelTerms
					}
					if err := s.acceptDuel(ctx, tx, scope.WorldID, &d); err != nil {
						return out, err
					}
				} else {
					d.Status = world.DuelDeclined
				}
			case "act", "yield":
				if d.Status != world.DuelLive {
					return out, errDuelAvailable
				}
				var next expedition.State
				if in.Action == "yield" {
					next, out.Events, err = expedition.YieldDuel(d.Battle, scope.RulerID)
				} else {
					if in.Order == nil {
						return out, errInput
					}
					next, out.Events, err = expedition.ApplyFor(d.Battle, scope.RulerID, *in.Order)
				}
				if err != nil {
					return out, err
				}
				if err := s.applyDuel(ctx, tx, scope.WorldID, &d, next, out.Events, cal.CampaignTime); err != nil {
					return out, err
				}
			default:
				return out, errInput
			}
			if err := d.save(ctx, tx, scope.WorldID); err != nil {
				return out, err
			}
			out.Duel = d.view(scope.RulerID, cal.CampaignTime, nil)
			return out, nil
		})
}

func (s *store) applyDuel(ctx context.Context, tx *sql.Tx, worldID string, d *savedDuel, next expedition.State, events []expedition.Event, now time.Time) error {
	before := d.Battle
	d.Battle = next
	d.Recent = append(d.Recent, events...)
	d.Recent = slices.Clone(d.Recent[max(0, len(d.Recent)-24):])
	d.Due = now.Add(s.decisionWindow())
	if next.Result != nil {
		d.Status, d.Due = world.DuelFinished, time.Time{}
	}
	for _, entry := range d.Parties {
		member := duelScope(worldID, entry.Profile.Ruler.ID)
		if d.Terms.Consequential {
			if err := saveCompanyConsequences(ctx, tx, member, before, next); err != nil {
				return err
			}
		}
		if next.Result == nil {
			continue
		}
		if payout := d.payout(member.RulerID); payout > 0 {
			company, err := founder.Load(ctx, tx, founderRuler(member))
			if err != nil {
				return err
			}
			company.Purse += payout
			if _, err := founder.Save(ctx, tx, founderRuler(member), company); err != nil {
				return err
			}
		}
		at, err := loadLocation(ctx, tx, member)
		if err != nil {
			return err
		}
		if _, err := saveLocation(ctx, tx, member, at, entry.At.Hex.At, ""); err != nil {
			return err
		}
	}
	return nil
}

func (d savedDuel) payout(ruler string) int {
	winner := d.Battle.Result.Duel.Winner
	switch winner {
	case "":
		return d.Terms.Wager
	case ruler:
		return 2 * d.Terms.Wager
	default:
		return 0
	}
}
