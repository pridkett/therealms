package worker

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/pridkett/therealms/world"
)

func (s *store) clockRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/sessions/start", func(w http.ResponseWriter, r *http.Request) {
		var ruler world.RulerRef
		if err := decode(w, r, &ruler); err != nil {
			writeResponse(w, nil, err)
			return
		}
		terminal := r.URL.Query().Get("terminal") == "1"
		ruler.PresenceLease = ruler.PresenceLease || terminal
		start, err := s.openSession(r.Context(), ruler)
		writeResponse(w, start, err)
		if err == nil && terminal {
			s.watchTerminalPresence(w, r, start.Scope)
		}
	})
	mux.HandleFunc("POST /v1/sessions/end", func(w http.ResponseWriter, r *http.Request) {
		var exit world.SessionExit
		if err := decode(w, r, &exit); err != nil {
			writeResponse(w, nil, err)
			return
		}
		err := s.leaveSession(r.Context(), exit)
		writeResponse(w, struct{}{}, err)
	})
	mux.HandleFunc("POST /v1/sessions/view", func(w http.ResponseWriter, r *http.Request) {
		var checkpoint world.SessionCheckpoint
		if err := decode(w, r, &checkpoint); err != nil {
			writeResponse(w, nil, err)
			return
		}
		writeResponse(w, struct{}{}, s.saveSessionView(r.Context(), checkpoint))
	})
	mux.HandleFunc("GET /v1/calendar", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		calendar, err := s.tick(r.Context())
		writeResponse(w, calendar, err)
	})
	mux.HandleFunc("POST /v1/campaign/schedule", func(w http.ResponseWriter, r *http.Request) {
		var effect world.CampaignEffect
		if err := decode(w, r, &effect); err != nil {
			writeResponse(w, nil, err)
			return
		}
		err := s.schedule(r.Context(), effect)
		writeResponse(w, struct{}{}, err)
	})
	mux.HandleFunc("GET /v1/campaign/events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		after, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		if err != nil || after < 0 {
			writeResponse(w, nil, errInput)
			return
		}
		events, err := s.campaignEvents(r.Context(), after)
		writeResponse(w, events, err)
	})
	mux.HandleFunc("POST /v1/commands/advance-expedition", func(w http.ResponseWriter, r *http.Request) {
		var command world.AdvanceExpedition
		if err := decode(w, r, &command); err != nil {
			writeResponse(w, nil, err)
			return
		}
		receipt, err := s.advanceExpedition(r.Context(), command)
		writeResponse(w, receipt, err)
	})
}

func (s *store) watchTerminalPresence(w http.ResponseWriter, r *http.Request, scope world.Scope) {
	ctx := r.Context()
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = s.leaveSession(closeCtx, world.SessionExit{Scope: scope, Interrupted: true})
	}()
	if err := http.NewResponseController(w).Flush(); err != nil {
		return
	}
	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if _, err := s.snapshot(ctx, scope); err != nil {
				return
			}
		}
	}
}
