package worker

import (
	"context"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

type mcpSceneInput struct {
	mcpSessionInput
	Revision int64 `json:"expected_revision" jsonschema:"Scene revision from get_scene"`
}

func (s *store) registerExpeditionTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_relief_commander", "Read your relief commander for future shared battles.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.ReliefCommander, error) {
			info, err := s.battleRelief(ctx, mcpScope(caller, in.Session))
			return info, mcpGameError(err)
		})
	doormcp.AddTool(server, "set_relief_commander", "Appoint a pact ally for future battles or clear the appointment. The ally must be in the battle to take over.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CommandID string `json:"command_id" jsonschema:"Stable ID for this appointment"`
			Ruler     string `json:"relief_ruler_id,omitempty" jsonschema:"Active pact ally from contacts; omit to clear"`
		}) (world.ReliefCommander, error) {
			info, err := s.setBattleRelief(ctx, world.ReliefOrder{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID, Ruler: in.Ruler,
			})
			if errors.Is(err, errBattleRelief) {
				return world.ReliefCommander{}, doormcp.Refuse(err.Error())
			}
			return info, mcpGameError(err)
		})
	doormcp.AddTool(server, "start_expedition", "Enter Westgate Pump House with the saved company or a sample party. Set explore to walk before contact. See get_overland for the entry cost.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			CommandID      string              `json:"command_id" jsonschema:"Stable ID for this entry request"`
			Approach       expedition.Approach `json:"approach" jsonschema:"loading, gallery or toll"`
			PartySize      int                 `json:"party_size,omitempty" jsonschema:"Sample novices from 1 to 4; omit when fielding the saved company"`
			TravelRevision *int64              `json:"expected_travel_revision,omitempty" jsonschema:"Quoted location revision from get_overland"`
			UseCompany     bool                `json:"use_company,omitempty" jsonschema:"Field the confirmed company in its saved marching order"`
			Explore        bool                `json:"explore,omitempty" jsonschema:"Enter before contact and spend dungeon movement one square at a time"`
		}) (world.WestgateReceipt, error) {
			receipt, err := s.startWestgate(ctx, world.WestgateStart{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID,
				Approach: in.Approach, PartySize: in.PartySize, UseCompany: in.UseCompany, TravelRevision: in.TravelRevision, Explore: in.Explore,
			})
			return receipt, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "get_scene", "Read the current visible Westgate map, party, legal decisions and scene revision for your active ruler.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (world.WestgateScene, error) {
			scene, err := s.westgate(ctx, mcpScope(caller, in.Session))
			return scene, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "preview_move", "Quote dungeon movement before contact or action points during initiative.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			At expedition.Point `json:"at" jsonschema:"One-based scene coordinates"`
		}) (expedition.MovePreview, error) {
			path, err := s.previewWestgate(ctx, world.WestgatePreview{
				Scope: mcpScope(caller, in.Session), Revision: in.Revision, At: in.At,
			})
			return path, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "preview_spell", "Preview the release footprint and visible targets of a ready spell. Allies can be affected.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			At expedition.Point `json:"at" jsonschema:"One-based center of the spell footprint"`
		}) (expedition.SpellPreview, error) {
			preview, err := s.previewWestgateSpell(ctx, world.WestgatePreview{
				Scope: mcpScope(caller, in.Session), Revision: in.Revision, At: in.At,
			})
			return preview, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "act", "Commit a legal order from get_scene. Repeat its command ID and original revision to retrieve the same receipt after interruption.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			CommandID    string             `json:"command_id" jsonschema:"Stable ID for this command"`
			SiteRevision *int64             `json:"expected_site_revision,omitempty" jsonschema:"Shared site revision from get_scene"`
			Order        expedition.Command `json:"order" jsonschema:"Typed order from the current scene including actor and any target"`
		}) (world.WestgateReceipt, error) {
			receipt, err := s.orderWestgate(ctx, world.WestgateOrder{
				Scope: mcpScope(caller, in.Session), CommandID: in.CommandID, Revision: in.Revision, SiteRevision: in.SiteRevision, Order: in.Order,
			})
			return receipt, mcpExpeditionError(err)
		})
}

func mcpExpeditionError(err error) error {
	switch {
	case errors.Is(err, expedition.ErrIllegal), errors.Is(err, errWestgateNoMovement), errors.Is(err, errWestgateMissing), errors.Is(err, errUnfoundedCompany),
		errors.Is(err, errSharedCompany), errors.Is(err, errRosterLocked):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errSiteRevision), errors.Is(err, errWestgateRevision):
		return doormcp.Refuse("The encounter changed. Call get_scene for its current revision and legal orders.")
	default:
		return mcpTravelError(err)
	}
}
