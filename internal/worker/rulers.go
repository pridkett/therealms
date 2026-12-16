package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

const rulerMigration = `
	ALTER TABLE rulers ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
	ALTER TABLE rulers ADD COLUMN creation_id TEXT;
	CREATE INDEX rulers_owner ON rulers(world_id, owner_id, ruler_id);
	CREATE UNIQUE INDEX rulers_creation ON rulers(world_id, owner_id, creation_id) WHERE creation_id IS NOT NULL;
	CREATE TABLE ruler_limits (
		world_id TEXT NOT NULL REFERENCES world(id),
		owner_id TEXT NOT NULL,
		maximum INTEGER CHECK(maximum IS NULL OR maximum >= 0),
		PRIMARY KEY (world_id, owner_id)
	) STRICT;
	ALTER TABLE sessions ADD COLUMN controller_grant TEXT NOT NULL DEFAULT '';
	UPDATE sessions AS old SET ended_ns = started_ns
	WHERE ended_ns IS NULL AND rowid <> (
		SELECT rowid FROM sessions AS latest
		WHERE latest.world_id = old.world_id AND latest.ruler_id = old.ruler_id AND latest.ended_ns IS NULL
		ORDER BY latest.started_ns DESC, latest.rowid DESC LIMIT 1
	);
	CREATE UNIQUE INDEX sessions_controller ON sessions(world_id, ruler_id) WHERE ended_ns IS NULL;
`

var (
	errRulerDisabled = errors.New("ruler creation is disabled for this account (limit 0). Ask the SysOp to raise the limit")
	errRosterLimit   = errors.New("this account has reached its ruler limit")
	errNoRuler       = errors.New("create a ruler before starting a session")
	errSelectRuler   = errors.New("select a ruler from the authorized roster")
	errCreateReplay  = errors.New("creation request ID was already used with a different ruler name")
)

func (s *store) checkOwner(owner world.OwnerRef) error {
	if owner.WorldID != s.worldID {
		return errWorld
	}
	if !validID.MatchString(owner.OwnerID) {
		return errInput
	}
	return nil
}

func (s *store) listRulers(ctx context.Context, query world.RulerQuery) (world.RulerPage, error) {
	if err := s.checkOwner(query.OwnerRef); err != nil {
		return world.RulerPage{}, err
	}
	if query.Limit < 0 || query.Limit > 100 || (query.After != "" && !validID.MatchString(query.After)) {
		return world.RulerPage{}, errInput
	}
	limit := query.Limit
	if limit == 0 {
		limit = 24
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.RulerPage{}, err
	}
	defer tx.Rollback()
	calendar, err := s.catchUp(ctx, tx)
	if err != nil {
		return world.RulerPage{}, err
	}
	activity, err := accountActivity(ctx, tx, query.OwnerRef, calendar)
	if err != nil {
		return world.RulerPage{}, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT r.ruler_id, COALESCE(NULLIF(r.display_name, ''), 'Founding ruler'),
		       EXISTS(SELECT 1 FROM sessions s WHERE s.world_id = r.world_id AND s.ruler_id = r.ruler_id AND s.ended_ns IS NULL
		           AND (s.presence_required = 0 OR s.presence_ns > ?))
		FROM rulers r WHERE r.world_id = ? AND r.owner_id = ? AND r.ruler_id > ?
		ORDER BY r.ruler_id LIMIT ?`, calendar.CampaignTime.UnixNano()-int64(battlePresenceTimeout), query.WorldID, query.OwnerID, query.After, limit+1)
	if err != nil {
		return world.RulerPage{}, err
	}
	defer rows.Close()
	page := world.RulerPage{Rulers: make([]world.Ruler, 0, limit), Activity: &activity}
	for rows.Next() {
		var ruler world.Ruler
		if err := rows.Scan(&ruler.ID, &ruler.Name, &ruler.Occupied); err != nil {
			return world.RulerPage{}, err
		}
		if len(page.Rulers) == limit {
			page.Next = page.Rulers[len(page.Rulers)-1].ID
			break
		}
		page.Rulers = append(page.Rulers, ruler)
	}
	if err := rows.Close(); err != nil {
		return world.RulerPage{}, err
	}
	if err := rows.Err(); err != nil {
		return world.RulerPage{}, err
	}
	if err := checkRulerCapacity(ctx, tx, query.OwnerRef); err != nil {
		if !isRulerCapacityError(err) {
			return world.RulerPage{}, err
		}
		page.CreationBlockedReason = err.Error()
	}
	if query.IncludePreview {
		for i := range page.Rulers {
			ruler := &page.Rulers[i]
			key := founder.Key{WorldID: query.WorldID, RulerID: ruler.ID}
			ruler.Preview, err = loadRulerPreview(ctx, tx, key)
			if err != nil {
				return world.RulerPage{}, err
			}
		}
	}
	return page, tx.Commit()
}

func loadRulerPreview(ctx context.Context, tx *sql.Tx, key founder.Key) (*world.RulerPreview, error) {
	company, err := founder.Load(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	court, err := loadCourt(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	preview := &world.RulerPreview{HeroLevels: make([]int, 0, len(company.Heroes)), Exiled: court.Exile.Active()}
	for _, hero := range company.Heroes {
		preview.HeroLevels = append(preview.HeroLevels, max(1, hero.Level))
	}
	settlement := company.Town
	if court.Primary != "" && court.Primary != key.RulerID {
		charter, err := founder.Load(ctx, tx, founder.Key{WorldID: key.WorldID, RulerID: court.Primary})
		if err != nil {
			return nil, err
		}
		settlement = charter.Town
	}
	if settlement != nil {
		preview.Settlement = &world.RulerSettlement{ID: settlement.ID, Name: settlement.Name, Output: settlement.Output}
	}
	return preview, nil
}

func (s *store) createRuler(ctx context.Context, request world.CreateRuler) (world.Ruler, error) {
	if err := s.checkOwner(request.OwnerRef); err != nil {
		return world.Ruler{}, err
	}
	name := strings.TrimSpace(request.Name)
	if !validID.MatchString(request.RequestID) || !validRulerName(name) {
		return world.Ruler{}, errInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.Ruler{}, err
	}
	defer tx.Rollback()
	var ruler world.Ruler
	err = tx.QueryRowContext(ctx, `SELECT ruler_id, display_name FROM rulers WHERE world_id = ? AND owner_id = ? AND creation_id = ?`,
		request.WorldID, request.OwnerID, request.RequestID).Scan(&ruler.ID, &ruler.Name)
	if err == nil {
		if ruler.Name != name {
			return world.Ruler{}, errCreateReplay
		}
		return ruler, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return world.Ruler{}, err
	}
	if err := checkRulerCapacity(ctx, tx, request.OwnerRef); err != nil {
		return world.Ruler{}, err
	}
	ruler = world.Ruler{ID: "ruler:" + rand.Text(), Name: name}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO rulers(world_id, ruler_id, owner_id, display_name, creation_id) VALUES (?, ?, ?, ?, ?)`,
		request.WorldID, ruler.ID, request.OwnerID, ruler.Name, request.RequestID); err != nil {
		return world.Ruler{}, err
	}
	return ruler, tx.Commit()
}

func isRulerCapacityError(err error) bool {
	return errors.Is(err, errRulerDisabled) || errors.Is(err, errRosterLimit) || errors.Is(err, errRealmFull)
}

// Listing previews the same policy that creation checks after resolving retries.
func checkRulerCapacity(ctx context.Context, tx *sql.Tx, owner world.OwnerRef) error {
	var maximum sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT maximum FROM ruler_limits WHERE world_id = ? AND owner_id IN (?, '')
		ORDER BY CASE WHEN owner_id = ? THEN 0 ELSE 1 END LIMIT 1`,
		owner.WorldID, owner.OwnerID, owner.OwnerID).Scan(&maximum)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if maximum.Valid {
		if maximum.Int64 == 0 {
			return errRulerDisabled
		}
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM rulers WHERE world_id = ? AND owner_id = ?`,
			owner.WorldID, owner.OwnerID).Scan(&count); err != nil {
			return err
		}
		if count >= maximum.Int64 {
			return fmt.Errorf("%w of %d", errRosterLimit, maximum.Int64)
		}
	}
	return checkRealmCapacity(ctx, tx, owner)
}

func validRulerName(name string) bool {
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 48 {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

func (s *store) setRulerLimit(ctx context.Context, limit world.RulerLimit) error {
	if limit.WorldID != s.worldID {
		return errWorld
	}
	if (limit.OwnerID != "" && !validID.MatchString(limit.OwnerID)) ||
		(limit.Limit != nil && *limit.Limit < 0) || (limit.Inherit && (limit.OwnerID == "" || limit.Limit != nil)) {
		return errInput
	}
	if limit.Inherit {
		_, err := s.db.ExecContext(ctx, `DELETE FROM ruler_limits WHERE world_id = ? AND owner_id = ?`, limit.WorldID, limit.OwnerID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO ruler_limits(world_id, owner_id, maximum) VALUES (?, ?, ?)
		ON CONFLICT(world_id, owner_id) DO UPDATE SET maximum = excluded.maximum`, limit.WorldID, limit.OwnerID, limit.Limit)
	return err
}
