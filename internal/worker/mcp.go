package worker

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/world"
)

type mcpSessionInput struct {
	Session string `json:"session_id" jsonschema:"Session ID from start_session"`
}

func (s *store) playerMCP() http.Handler {
	server := doormcp.NewGameServer("therealms", "0.1.0",
		"List or create a ruler, then start a session to control that ruler.")
	addCompanionSkill(server, s)
	doormcp.AddTool(server, "list_players", "List this account's rulers. If creation_blocked_reason is present, new rulers cannot be added. Existing rulers can still play.", false,
		func(ctx context.Context, c doormcp.Caller, in struct {
			After string `json:"after,omitempty" jsonschema:"Continuation cursor from the previous page"`
			Limit int    `json:"limit,omitempty" jsonschema:"Page size up to 100"`
		}) (world.RulerPage, error) {
			page, err := s.listRulers(ctx, world.RulerQuery{OwnerRef: mcpOwner(c), After: in.After, Limit: in.Limit})
			return page, mcpGameError(err)
		})
	doormcp.AddTool(server, "create_player", "Create one ruler for your account.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			RequestID string `json:"request_id" jsonschema:"A stable ID for this creation request"`
			Name      string `json:"name" jsonschema:"Ruler display name"`
		}) (world.Ruler, error) {
			ruler, err := s.createRuler(ctx, world.CreateRuler{OwnerRef: mcpOwner(c), RequestID: in.RequestID, Name: in.Name})
			return ruler, mcpGameError(err)
		})
	doormcp.AddTool(server, "start_session", "Start or resume an owned ruler for the current day. Use pending_encounter as the site for get_scene before moving. An active terminal or MCP controller in this world must finish first.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			RulerID   string `json:"ruler_id,omitempty" jsonschema:"Stable ID from list_players; optional only when exactly one ruler qualifies"`
			CopyToBBS *bool  `json:"copy_to_bbs,omitempty" jsonschema:"Welcome and notice copies to the Afterbaud mailbox; defaults on at first entry"`
		}) (world.SessionStart, error) {
			owner := mcpOwner(c)
			if in.RulerID != "" && !strings.Contains(in.RulerID, ":") {
				in.RulerID = "ruler:" + in.RulerID
			}
			scope, err := s.openSession(ctx, world.RulerRef{
				WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: in.RulerID, ControllerGrant: c.Grant,
				MailEntry: &world.MailEntryOptions{BoardID: c.BoardID, PlayerID: c.PlayerID, CopyToBBS: in.CopyToBBS},
			})
			return scope, mcpGameError(err)
		})
	doormcp.AddTool(server, "end_session", "End your ruler's session.", true,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (struct{}, error) {
			return struct{}{}, mcpGameError(s.endSession(ctx, mcpScope(c, in.Session)))
		})
	doormcp.AddTool(server, "get_ruler", "Read your ruler and current movement allowance. Expedition_seconds measures accumulated simulated time, including camp recovery.", false,
		func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.Snapshot, error) {
			out, err := s.snapshot(ctx, mcpScope(c, in.Session))
			return out, mcpGameError(err)
		})
	doormcp.AddTool(server, "spend_movement", "Spend movement for your ruler using the current revision.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string `json:"command_id" jsonschema:"A unique ID for this command; repeat it to recover the original receipt"`
			Revision  int64  `json:"expected_revision" jsonschema:"Revision from get_ruler"`
			Amount    int    `json:"amount" jsonschema:"Positive amount of movement to spend"`
		}) (world.Receipt, error) {
			receipt, err := s.spendMovement(ctx, world.SpendMovement{
				Scope: mcpScope(c, in.Session), CommandID: in.CommandID, ExpectedRevision: in.Revision, Amount: in.Amount,
			})
			return receipt, mcpGameError(err)
		})
	s.registerExpeditionTools(server)
	s.registerDuelTools(server)
	s.registerMissionTools(server)
	s.registerObservationTools(server)
	s.registerNPCTools(server)
	s.registerTravelTools(server)
	s.registerFounderTools(server)
	s.registerRecruitmentTools(server)
	s.registerInstructionTools(server)
	s.registerEquipmentTools(server)
	s.registerChestTools(server)
	s.registerCampTools(server)
	s.registerSocialTools(server)
	s.registerRendezvousTools(server)
	s.registerTempleTools(server)
	s.registerTownTools(server)
	s.registerTradeTools(server)
	s.registerArmyTools(server)
	s.registerFieldBattleTools(server)
	s.registerSiegeTools(server)
	s.registerCivicTools(server)
	s.registerCourtTools(server)
	if s.mail != nil {
		s.registerMailTools(server, s.mail)
	}
	return doormcp.BrokerHandler(server, s.worldID)
}

func mcpGameError(err error) error {
	if duelRuleError(err) {
		return doormcp.Refuse(err.Error())
	}
	switch {
	case errors.Is(err, errNPCChanged), errors.Is(err, errInput), errors.Is(err, errCommandID), errors.Is(err, errNoRuler),
		errors.Is(err, errTerminalController), errors.Is(err, errMCPController),
		errors.Is(err, errSelectRuler), isRulerCapacityError(err), errors.Is(err, errCreateReplay),
		errors.Is(err, town.ErrRevision), errors.Is(err, town.ErrStock), errors.Is(err, town.ErrProject),
		errors.Is(err, town.ErrReserve), errors.Is(err, town.ErrPriority), errors.Is(err, town.ErrUnfounded), errors.Is(err, errTownOccupied):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, civic.ErrControl), errors.Is(err, civic.ErrDemolition), errors.Is(err, civic.ErrRefugees):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, court.ErrExile), errors.Is(err, court.ErrHolding), errors.Is(err, court.ErrReserve), errors.Is(err, court.ErrGrant), errors.Is(err, court.ErrDays):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, siege.ErrSite), errors.Is(err, siege.ErrClock), errors.Is(err, siege.ErrEnded), errors.Is(err, siege.ErrWagon), errors.Is(err, siege.ErrDuration):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errFieldSite), errors.Is(err, errFieldUnavailable), errors.Is(err, errFieldRevision),
		errors.Is(err, armybattle.ErrOrder), errors.Is(err, armybattle.ErrTile), errors.Is(err, armybattle.ErrTarget):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errArmyRevision), errors.Is(err, formation.ErrBarracks), errors.Is(err, formation.ErrPasture),
		errors.Is(err, formation.ErrUnit), errors.Is(err, formation.ErrOrders), errors.Is(err, formation.ErrSupplies), errors.Is(err, formation.ErrRoute):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errConvoyWatch), errors.Is(err, caravan.ErrRoute), errors.Is(err, caravan.ErrTerms), errors.Is(err, caravan.ErrVehicle),
		errors.Is(err, caravan.ErrCapture), errors.Is(err, caravan.ErrCargo),
		errors.Is(err, outpost.ErrSite), errors.Is(err, errStoresQueued), errors.Is(err, outpost.ErrStores), errors.Is(err, outpost.ErrSupply), errors.Is(err, outpost.ErrStanding):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errSession), errors.Is(err, errOwner):
		return doormcp.Refuse("That ruler session is unavailable for this account.")
	default:
		return err
	}
}

func mcpOwner(c doormcp.Caller) world.OwnerRef {
	return world.OwnerRef{WorldID: c.World, OwnerID: world.BBSOwnerID(c.BoardID, c.PlayerID)}
}

func mcpScope(c doormcp.Caller, session string) world.Scope {
	owner := mcpOwner(c)
	return world.Scope{WorldID: owner.WorldID, OwnerID: owner.OwnerID, SessionID: session, ControllerGrant: c.Grant}
}
