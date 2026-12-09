package worker

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (s *store) founderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/founder/catalog", func(w http.ResponseWriter, _ *http.Request) {
		writeResponse(w, s.founderCatalog(), nil)
	})
	mux.HandleFunc("POST /v1/founder/state", func(w http.ResponseWriter, r *http.Request) {
		var scope world.Scope
		if err := decode(w, r, &scope); err != nil {
			writeResponse(w, nil, err)
			return
		}
		state, err := s.founderState(r.Context(), scope)
		writeResponse(w, state, err)
	})
	mux.HandleFunc("POST /v1/founder/order", func(w http.ResponseWriter, r *http.Request) {
		var order world.FounderOrder
		if err := decode(w, r, &order); err != nil {
			writeResponse(w, nil, err)
			return
		}
		receipt, err := s.orderFounder(r.Context(), order)
		writeFounderResponse(w, receipt, err)
	})
}

func (s *store) founderCatalog() world.FounderCatalog {
	classes := founder.Classes()
	catalog := world.FounderCatalog{
		Classes: make([]world.FounderClass, len(classes)), Ancestries: s.playableAncestries(),
	}
	for i, class := range classes {
		catalog.Classes[i] = world.FounderClass{ClassOption: class, Kits: founder.Kits(class.ID)}
	}
	return catalog
}

func writeFounderResponse(w http.ResponseWriter, receipt world.FounderReceipt, err error) {
	var status int
	var code string
	switch {
	case errors.Is(err, founder.ErrRevision):
		status, code = http.StatusConflict, "founder_revision"
	case errors.Is(err, founder.ErrFoundingComplete):
		status, code = http.StatusConflict, "founding_complete"
	case errors.Is(err, founder.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_founder"
	default:
		writeResponse(w, receipt, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(world.RemoteError{Code: code, Message: err.Error()})
}
