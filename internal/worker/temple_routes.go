package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/temple"
	"github.com/pridkett/therealms/world"
)

func (s *store) templeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/temple/list", westgateHandler(s.templeView))
	mux.HandleFunc("POST /v1/temple/treat", westgateHandler(s.orderTemple))
}

func (s *store) registerTempleTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_temple", "Read eligible treatment and costs at the temple your party is visiting. Omit the host for your home town.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Host string `json:"host_ruler_id,omitempty"`
		}) (world.TempleView, error) {
			view, err := s.templeView(ctx, world.RulerQueryScope{Scope: mcpScope(caller, in.Session), Target: in.Host})
			return view, templeError(err)
		})
	doormcp.AddTool(server, "temple_treat", "Pay for a quoted temple treatment from get_temple. A basic temple heals ordinary wounds for two gold.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Host      string         `json:"host_ruler_id,omitempty"`
			CommandID string         `json:"command_id"`
			Revision  int64          `json:"expected_revision"`
			Patient   string         `json:"patient"`
			Service   temple.Service `json:"service"`
		}) (world.TempleReceipt, error) {
			receipt, err := s.orderTemple(ctx, world.TempleOrder{
				Scope: mcpScope(caller, in.Session), Target: in.Host, CommandID: in.CommandID,
				Revision: in.Revision, Patient: in.Patient, Service: in.Service,
			})
			return receipt, templeError(err)
		})
}

func templeError(err error) error {
	switch {
	case errors.Is(err, errNoTemple), errors.Is(err, errTemplePrice),
		errors.Is(err, founder.ErrRevision), errors.Is(err, temple.ErrTreatment):
		return doormcp.Refuse(err.Error())
	default:
		return socialError(err)
	}
}
