package worker

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/world"
)

// Art installation stays on the private world socket. The player MCP gateway
// offers neither an install handler nor a way to supply asset bytes.
func (s *store) artRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/art", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		result, err := s.artSnapshot(r.Context(), r.URL.Query().Get("revision"))
		writeArtResponse(w, result, err)
	})
	mux.HandleFunc("GET /v1/admin/art", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		result, err := s.artStatus(r.Context())
		writeResponse(w, result, err)
	})
	mux.HandleFunc("POST /v1/admin/art", func(w http.ResponseWriter, r *http.Request) {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, artpack.MaxRequestSize))
		d.DisallowUnknownFields()
		var request world.InstallArtRequest
		if err := d.Decode(&request); err != nil {
			writeResponse(w, nil, errInput)
			return
		}
		var trailing any
		if !errors.Is(d.Decode(&trailing), io.EOF) {
			writeResponse(w, nil, errInput)
			return
		}
		if request.WorldID != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		result, err := s.installArt(r.Context(), request.Skin)
		writeArtResponse(w, result, err)
	})
	mux.HandleFunc("DELETE /v1/admin/art", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		result, err := s.useBuiltinArt(r.Context())
		writeResponse(w, result, err)
	})
}

func writeArtResponse(w http.ResponseWriter, result any, err error) {
	var status int
	var code string
	switch {
	case errors.Is(err, artpack.ErrInvalid):
		status, code = http.StatusBadRequest, "art_invalid"
	case errors.Is(err, errArtVersion):
		status, code = http.StatusConflict, "art_version_conflict"
	case errors.Is(err, errArtMissing):
		status, code = http.StatusNotFound, "art_revision_missing"
	default:
		writeResponse(w, result, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(world.RemoteError{Code: code, Message: err.Error()})
}
