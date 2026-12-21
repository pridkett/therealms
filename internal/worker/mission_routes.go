package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

func (s *store) missionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/missions/board", westgateHandler(s.missionBoard))
	mux.HandleFunc("POST /v1/missions/pursue", westgateHandler(s.pursueMission))
}

func (s *store) registerMissionTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_mission_board", "Read public opportunities and the five latest survey discoveries, Westgate claims and successful signature or Orchard runs, including replays. Read get_scene for detailed results.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (mcpMissionBoard, error) {
			out, err := s.missionBoard(ctx, mcpScope(c, in.Session))
			return projectBoard(in.Session, out), mcpGameError(err)
		})
	doormcp.AddTool(server, "pursue_mission", "Accept an available mission offer and record your company’s interest for game notices.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string `json:"command_id"`
			OfferID   string `json:"offer_id" jsonschema:"ID of an available offer from get_mission_board"`
		}) (mcpOffer, error) {
			out, err := s.pursueMission(ctx, world.MissionPursuit{Scope: mcpScope(c, in.Session), CommandID: in.CommandID, OfferID: in.OfferID})
			if errors.Is(err, errMissionUnavailable) {
				return mcpOffer{}, doormcp.Refuse(err.Error())
			}
			return projectOffer(in.Session, out), mcpGameError(err)
		})
}
