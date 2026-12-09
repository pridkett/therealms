package worker

import (
	"net/http"

	"github.com/pridkett/therealms/world"
)

func (s *store) rulerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/rulers/list", func(w http.ResponseWriter, r *http.Request) {
		var query world.RulerQuery
		if err := decode(w, r, &query); err != nil {
			writeResponse(w, nil, err)
			return
		}
		page, err := s.listRulers(r.Context(), query)
		writeResponse(w, page, err)
	})
	mux.HandleFunc("POST /v1/rulers/create", func(w http.ResponseWriter, r *http.Request) {
		var request world.CreateRuler
		if err := decode(w, r, &request); err != nil {
			writeResponse(w, nil, err)
			return
		}
		ruler, err := s.createRuler(r.Context(), request)
		writeResponse(w, ruler, err)
	})
	mux.HandleFunc("POST /v1/admin/ruler-limit", func(w http.ResponseWriter, r *http.Request) {
		var limit world.RulerLimit
		if err := decode(w, r, &limit); err != nil {
			writeResponse(w, nil, err)
			return
		}
		writeResponse(w, struct{}{}, s.setRulerLimit(r.Context(), limit))
	})
}
