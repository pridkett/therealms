package worker

import "net/http"

func (s *store) socialRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/social/contacts", westgateHandler(s.contacts))
	mux.HandleFunc("POST /v1/social/profile", westgateHandler(s.publicProfile))
	mux.HandleFunc("POST /v1/social/order", westgateHandler(s.orderPact))
	mux.HandleFunc("POST /v1/social/facilities", westgateHandler(s.alliedAccess))
}
