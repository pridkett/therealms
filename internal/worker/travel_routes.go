package worker

import "net/http"

func (s *store) travelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/travel/map", westgateHandler(s.travelView))
	mux.HandleFunc("POST /v1/travel/move", westgateHandler(s.moveOverland))
	mux.HandleFunc("POST /v1/admin/movement", westgateHandler(s.setMovementRules))
}
