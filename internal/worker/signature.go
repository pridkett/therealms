package worker

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

var errSignatureOver = errors.New("this encounter is over. Check get_overland before giving another order")

var errSignatureMissing = errors.New("enter this encounter before giving an order")

func (s *store) signatureRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/signature/scene", westgateHandler(s.signature))
	mux.HandleFunc("POST /v1/signature/start", westgateHandler(s.startSignature))
	mux.HandleFunc("POST /v1/signature/order", westgateHandler(s.orderSignature))
	mux.HandleFunc("POST /v1/signature/preview", westgateHandler(s.previewSignature))
	mux.HandleFunc("POST /v1/signature/preview-spell", westgateHandler(s.previewSignatureSpell))
	mux.HandleFunc("POST /v1/signature/sites", westgateHandler(s.signatureSites))
	mux.HandleFunc("POST /v1/admin/signature-pack", func(w http.ResponseWriter, r *http.Request) {
		// A pack holds every site's words, so it is larger than an order.
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
		d.DisallowUnknownFields()
		var req world.SignaturePackInstall
		var trailing any
		if d.Decode(&req) != nil || !errors.Is(d.Decode(&trailing), io.EOF) {
			writeResponse(w, nil, errInput)
			return
		}
		installed, err := s.installSignaturePack(r.Context(), req)
		writeResponse(w, installed, err)
	})
}

func (s *store) signature(ctx context.Context, req world.SiteScope) (world.WestgateScene, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.WestgateScene{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &req.Scope, true); err != nil {
		return world.WestgateScene{}, err
	}
	current, err := loadSignature(ctx, tx, req.Scope, req.Site)
	if err != nil {
		return world.WestgateScene{}, err
	}
	player, err := readSnapshot(ctx, tx, req.Scope)
	if err != nil {
		return world.WestgateScene{}, err
	}
	return current.projection(player.RemainingMovement), tx.Commit()
}

func (s *store) startSignature(ctx context.Context, req world.WestgateStart) (world.WestgateReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req, func(tx *sql.Tx, scope world.Scope) (world.WestgateReceipt, error) {
		current, err := loadSignature(ctx, tx, scope, req.Site)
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
		if req.Site == expedition.AmbushSite {
			return world.WestgateReceipt{}, errSignatureMissing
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
		followers, err := travelFollowers(ctx, tx, scope.WorldID, scope.RulerID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if leader != "" || len(followers) > 0 {
			return world.WestgateReceipt{}, errFollowing
		}
		site := travel.Hex{Q: current.site.Hex[0], R: current.site.Hex[1]}
		rules, err := rulesOn(ctx, tx, scope.WorldID, scope.BoardDay)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		region, err := loadRegion(ctx, tx, scope.WorldID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		cost := expeditionEntryCost(region, from.Hex.At, site, rules.UnitsPerHex)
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
		var seed [8]byte
		rand.Read(seed[:])
		next, err := expedition.NewSignatureFrom(current.pack, req.Site, req.Approach, heroes, req.PartySize, binary.LittleEndian.Uint64(seed[:]))
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		next.ArtRevision, err = activeArtRevision(ctx, tx, scope.WorldID)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := spendTravel(ctx, tx, &player, cost); err != nil {
			return world.WestgateReceipt{}, err
		}
		if _, err := saveLocation(ctx, tx, scope, from, site, req.Site); err != nil {
			return world.WestgateReceipt{}, err
		}
		current.revision++
		current.state = next
		current.recent = []expedition.Event{{Kind: "signature_arrival", Text: current.site.Arrival}}
		if err := current.save(ctx, tx, scope, current.recent); err != nil {
			return world.WestgateReceipt{}, err
		}
		if err := saveCompanyConsequences(ctx, tx, scope, expedition.State{}, next); err != nil {
			return world.WestgateReceipt{}, err
		}
		return expeditionEntryReceipt(ctx, tx, scope, req.CommandID, cost, current.projection(player.RemainingMovement))
	})
}

func (s *store) orderSignature(ctx context.Context, req world.WestgateOrder) (world.WestgateReceipt, error) {
	return commitGameCommand(ctx, s, req.Scope, req.CommandID, req, func(tx *sql.Tx, scope world.Scope) (world.WestgateReceipt, error) {
		from, err := encounterLocation(ctx, tx, scope, req.Site)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		current, err := signatureAtRevision(ctx, tx, scope, req.Site, req.Revision)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		if current.state.Result != nil {
			return world.WestgateReceipt{}, errSignatureOver
		}
		if from.Interior != req.Site {
			return world.WestgateReceipt{}, errSignatureMissing
		}
		before := current.state
		next, events, err := expedition.Apply(current.state, req.Order)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		visible := expedition.SignatureEvents(current.state, next, events)
		if next.Result != nil {
			if next.Result.Outcome == expedition.Departed && req.Site != expedition.AmbushSite {
				if err := recordCompletion(ctx, tx, scope, next.SignatureName(), from.Hex.At); err != nil {
					return world.WestgateReceipt{}, err
				}
			}
			to := from.Hex.At
			if next.Result.Reprieved != "" {
				to, err = settledAt(ctx, tx, scope)
				if err != nil {
					return world.WestgateReceipt{}, err
				}
			}
			if _, err := saveLocation(ctx, tx, scope, from, to, ""); err != nil {
				return world.WestgateReceipt{}, err
			}
			if req.Site == expedition.AmbushSite {
				if _, err := tx.ExecContext(ctx, `UPDATE sessions SET play_view = ? WHERE world_id = ? AND session_id = ?`,
					world.ViewAmbushReport, scope.WorldID, scope.SessionID); err != nil {
					return world.WestgateReceipt{}, err
				}
			}
		}
		if err := saveCompanyConsequences(ctx, tx, scope, current.state, next); err != nil {
			return world.WestgateReceipt{}, err
		}
		current.revision++
		current.state = next
		current.recent = append(current.recent, visible...)
		current.recent = slices.Clone(current.recent[max(0, len(current.recent)-24):])
		if err := current.save(ctx, tx, scope, visible); err != nil {
			return world.WestgateReceipt{}, err
		}
		player, err := readSnapshot(ctx, tx, scope)
		if err != nil {
			return world.WestgateReceipt{}, err
		}
		return encounterReceipt(req.CommandID, before, "", current.projection(player.RemainingMovement), visible), nil
	})
}

func signatureAtRevision(ctx context.Context, tx *sql.Tx, scope world.Scope, site string, revision int64) (savedSignature, error) {
	current, err := loadSignature(ctx, tx, scope, site)
	if err != nil {
		return savedSignature{}, err
	}
	if current.revision == 0 {
		return savedSignature{}, errSignatureMissing
	}
	if revision != current.revision {
		return savedSignature{}, errWestgateRevision
	}
	return current, nil
}

func (s *store) signatureForPreview(ctx context.Context, req world.WestgatePreview) (expedition.State, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return expedition.State{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &req.Scope, true); err != nil {
		return expedition.State{}, err
	}
	current, err := signatureAtRevision(ctx, tx, req.Scope, req.Site, req.Revision)
	if err != nil {
		return expedition.State{}, err
	}
	return current.state, tx.Commit()
}

func (s *store) previewSignature(ctx context.Context, req world.WestgatePreview) (expedition.MovePreview, error) {
	state, err := s.signatureForPreview(ctx, req)
	if err != nil {
		return expedition.MovePreview{}, err
	}
	return expedition.PreviewMove(state, req.At)
}

func (s *store) previewSignatureSpell(ctx context.Context, req world.WestgatePreview) (expedition.SpellPreview, error) {
	state, err := s.signatureForPreview(ctx, req)
	if err != nil {
		return expedition.SpellPreview{}, err
	}
	return expedition.PreviewSpell(state, req.At)
}
