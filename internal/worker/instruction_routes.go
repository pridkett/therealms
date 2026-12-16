package worker

import (
	"context"
	"errors"
	"net/http"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (s *store) instructionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/guild/instruction", westgateHandler(s.guildInstruction))
	mux.HandleFunc("POST /v1/guild/instruction/order", westgateHandler(s.orderInstruction))
}

func (s *store) registerInstructionTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_guild_instruction", "Read the current guild's actual instructors, tuition, qualified adventurers and master schools.", false,
		func(ctx context.Context, caller doormcp.Caller, input mcpSessionInput) (guildMCPView, error) {
			out, err := s.guildInstruction(ctx, mcpScope(caller, input.Session))
			return visibleGuild(out), instructionError(err)
		})
	doormcp.AddTool(server, "guild_instruction_order", "Train for the next level or permanently induct an eligible adventurer into a school present here.", true,
		func(ctx context.Context, caller doormcp.Caller, input struct {
			mcpSessionInput
			CommandID  string             `json:"command_id"`
			Action     string             `json:"action" jsonschema:"train or induct"`
			HeroID     string             `json:"hero_id"`
			Revision   int64              `json:"expected_company_revision"`
			Discipline founder.Discipline `json:"discipline,omitempty"`
		}) (guildMCPReceipt, error) {
			out, err := s.orderInstruction(ctx, world.InstructionOrder{
				Scope: mcpScope(caller, input.Session), CommandID: input.CommandID, Action: input.Action,
				HeroID: input.HeroID, Revision: input.Revision, Discipline: input.Discipline,
			})
			return guildMCPReceipt{out.CommandID, out.Paid, visibleGuild(out.Guild)}, instructionError(err)
		})
}

func instructionError(err error) error {
	if errors.Is(err, errInstructionGuild) || errors.Is(err, errInstructionTuition) || errors.Is(err, errInstructionTeaching) ||
		errors.Is(err, founder.ErrTraining) || errors.Is(err, founder.ErrInduction) || errors.Is(err, founder.ErrRevision) || errors.Is(err, errDuelRoster) {
		return doormcp.Refuse(err.Error())
	}
	return mcpGameError(err)
}
