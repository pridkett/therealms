package worker

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/world"
)

func (s *store) westgateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/westgate/scene", westgateHandler(s.westgate))
	mux.HandleFunc("POST /v1/westgate/events", westgateHandler(func(ctx context.Context, req world.WestgateEventRequest) (world.ObservedEvents, error) {
		return s.observations(ctx, req.Scope, world.WestgateSite, req.Cursor, req.Limit)
	}))
	mux.HandleFunc("POST /v1/westgate/site", westgateHandler(s.siteStatus))
	mux.HandleFunc("POST /v1/admin/dungeon", westgateHandler(s.setDungeonIdle))
	mux.HandleFunc("POST /v1/westgate/start", westgateHandler(s.startWestgate))
	mux.HandleFunc("POST /v1/westgate/relief", westgateHandler(s.battleRelief))
	mux.HandleFunc("POST /v1/westgate/set-relief", westgateHandler(s.setBattleRelief))
	mux.HandleFunc("POST /v1/westgate/order", westgateHandler(s.orderWestgate))
	mux.HandleFunc("POST /v1/westgate/preview", westgateHandler(s.previewWestgate))
	mux.HandleFunc("POST /v1/westgate/preview-spell", westgateHandler(s.previewWestgateSpell))
}

func westgateHandler[I, O any](handle func(ctx context.Context, in I) (O, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in I
		if err := decode(w, r, &in); err != nil {
			writeResponse(w, nil, err)
			return
		}
		value, err := handle(r.Context(), in)
		writeResponse(w, value, err)
	}
}
