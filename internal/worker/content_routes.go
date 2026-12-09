package worker

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/pridkett/therealms/world"
)

func (s *store) contentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/admin/content", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		info, err := s.contentStatus(r.Context())
		writeResponse(w, info, err)
	})
	mux.HandleFunc("POST /v1/admin/content", func(w http.ResponseWriter, r *http.Request) {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		d.DisallowUnknownFields()
		var req world.InstallContentRequest
		if err := d.Decode(&req); err != nil {
			writeResponse(w, nil, errInput)
			return
		}
		var trailing any
		if !errors.Is(d.Decode(&trailing), io.EOF) {
			writeResponse(w, nil, errInput)
			return
		}
		info, err := s.installContent(r.Context(), req)
		writeResponse(w, info, err)
	})
	mux.HandleFunc("DELETE /v1/admin/content", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		info, err := s.useBuiltinContent(r.Context())
		writeResponse(w, info, err)
	})
}
