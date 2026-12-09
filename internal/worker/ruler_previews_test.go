package worker

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestRulerPreviewUsesOnlyOwnedSavedCompanyAndCurrentSeat(t *testing.T) {
	now := instant("2026-12-09T12:00:00Z")
	config, _ := timedConfig(t, now)
	client, stop, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: "preview-owner"}
	stranger := world.OwnerRef{WorldID: config.WorldID, OwnerID: "preview-stranger"}
	ruler := createTestRuler(t, ctx, client, owner, "Warden")
	unfounded := createTestRuler(t, ctx, client, owner, "Squire")
	foreign := createTestRuler(t, ctx, client, stranger, "Visitor")
	stop()
	seat := court.Site{ID: "seat:preview", Name: "Silver Hills", Resource: "stone", At: travel.Hex{Q: 20}, Kind: "town"}
	key := founder.Key{WorldID: owner.WorldID, RulerID: ruler.ID}
	updateTradeFixture(t, config, func(tx *sql.Tx) error {
		if _, err := founder.Save(t.Context(), tx, key, founder.State{Confirmed: true,
			Town: &founder.Town{TownOffer: founder.TownOffers()[0]}, Heroes: []founder.Hero{
				{ID: "hero-old", Name: "Legacy", Level: 0},
				{ID: "hero-high", Name: "Experienced", Level: 7},
			}}); err != nil {
			return err
		}
		if _, err := founder.Save(t.Context(), tx, founder.Key{WorldID: owner.WorldID, RulerID: foreign.ID},
			founder.State{Heroes: []founder.Hero{{Level: 12}}}); err != nil {
			return err
		}
		scope := world.Scope{WorldID: owner.WorldID, RulerID: ruler.ID}
		if err := installCourtSeat(t.Context(), tx, scope, seat, now); err != nil {
			return err
		}
		return saveCourt(t.Context(), tx, key, court.State{Primary: seat.ID})
	})
	client, _, ctx = runTimedWorld(t, config)
	plain, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner})
	if err != nil || len(plain.Rulers) != 2 || plain.Rulers[0].Preview != nil || plain.Rulers[1].Preview != nil {
		t.Fatalf("legacy list changed its payload: %+v, %v", plain, err)
	}
	first, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner, IncludePreview: true, Limit: 1})
	if err != nil || len(first.Rulers) != 1 || first.Next != first.Rulers[0].ID {
		t.Fatalf("first preview page = %+v, %v", first, err)
	}
	second, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner, IncludePreview: true, Limit: 1, After: first.Next})
	if err != nil || len(second.Rulers) != 1 || second.Next != "" {
		t.Fatalf("second preview page = %+v, %v", second, err)
	}
	for _, entry := range []world.Ruler{first.Rulers[0], second.Rulers[0]} {
		preview := entry.Preview
		if preview == nil || entry.Occupied {
			t.Fatalf("preview missing or opened a controller: %+v", entry)
		}
		switch entry.ID {
		case ruler.ID:
			if !slices.Equal(preview.HeroLevels, []int{1, 7}) || preview.Settlement == nil ||
				preview.Settlement.ID != seat.ID || preview.Settlement.Name != seat.Name {
				t.Fatalf("preview did not read saved levels and the new seat: %+v", preview)
			}
		case unfounded.ID:
			if preview.Settlement != nil || len(preview.HeroLevels) != 0 {
				t.Fatalf("unfounded ruler inherited private data: %+v", preview)
			}
		default:
			t.Fatalf("owner list disclosed another ruler: %+v", entry)
		}
	}
}
