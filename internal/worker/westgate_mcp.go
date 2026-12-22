package worker

import (
	"context"
	"errors"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

type mcpSceneInput struct {
	mcpSiteInput
	Revision int64 `json:"expected_revision" jsonschema:"Scene revision from get_scene"`
}

type mcpSiteInput struct {
	mcpSessionInput
	Site string `json:"site,omitempty" jsonschema:"westgate-pump-house, drowned-orchard, roadside-ambush or a signature site ID such as cinder-tannery; required outside Westgate, including during a roadside ambush"`
}

func supportedEncounterSite(site string) bool {
	return site == "" || site == world.WestgateSite || site == world.OrchardSite || signatureRequestSite(site) != ""
}

func signatureRequestSite(site string) string {
	if expedition.ValidSignatureID(site) {
		return site
	}
	return ""
}

func (s *store) readEncounterSite(ctx context.Context, scope world.Scope, site string) (world.WestgateScene, error) {
	if !supportedEncounterSite(site) {
		return world.WestgateScene{}, errInput
	}
	if site == world.OrchardSite {
		return s.orchard(ctx, scope)
	}
	if signatureRequestSite(site) != "" {
		return s.signature(ctx, world.SiteScope{Scope: scope, Site: site})
	}
	return s.westgate(ctx, scope)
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
	doormcp.AddTool(server, "start_expedition", "Enter a site with the saved company or a sample party. Set explore to walk before contact at Westgate. Check get_overland for sites and costs. Confirm the exact entry cost when marching from another hex. Set full_scene to include tiles and recent events. Dragons draw breath on their initiative with a visible target and fire on their next turn. Unseen foes can act before you and are omitted from initiative.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSiteInput
			FullScene      bool                `json:"full_scene,omitempty"`
			CommandID      string              `json:"command_id" jsonschema:"Stable ID for this entry request"`
			Approach       expedition.Approach `json:"approach" jsonschema:"loading, gallery or toll for Westgate; orchard-upper or orchard-lower for the Orchard; north or south for other sites"`
			PartySize      int                 `json:"party_size,omitempty" jsonschema:"Sample novices from 1 to 4; omit when fielding the saved company"`
			ConfirmedCost  int                 `json:"confirmed_entry_cost,omitempty" jsonschema:"Exact entry_cost from get_overland, required for distant sites"`
			TravelRevision *int64              `json:"expected_travel_revision,omitempty" jsonschema:"Quoted location revision from get_overland"`
			UseCompany     bool                `json:"use_company,omitempty" jsonschema:"Field the confirmed company in its saved marching order"`
			Explore        bool                `json:"explore,omitempty" jsonschema:"Enter before contact and spend dungeon movement one square at a time"`
		}) (mcpReceipt, error) {
			if !supportedEncounterSite(in.Site) {
				return mcpReceipt{}, mcpExpeditionError(errInput)
			}
			start := s.startWestgate
			if in.Site == world.OrchardSite {
				start = s.startOrchard
			} else if signatureRequestSite(in.Site) != "" {
				start = s.startSignature
			}
			receipt, err := start(ctx, world.WestgateStart{
				Scope: mcpScope(caller, in.Session), Site: signatureRequestSite(in.Site), CommandID: in.CommandID,
				Approach: in.Approach, PartySize: in.PartySize, UseCompany: in.UseCompany, TravelRevision: in.TravelRevision, ConfirmedCost: &in.ConfirmedCost, Explore: in.Explore,
			})
			if err == nil && (in.Site == "" || in.Site == world.WestgateSite) && receipt.Scene.Result != nil {
				return mcpReceipt{}, doormcp.Refuse("Westgate is already completed for this cycle. Read get_scene for the saved result.")
			}
			out := projectReceipt(receipt)
			if in.Explore && in.Site != "" && in.Site != world.WestgateSite {
				out.Notice = "Explore applies only at Westgate. This site starts in initiative."
			}
			if t := out.Scene.Threat; t != nil && t.Kind == "dragon-breath" {
				out.Notice += " The dragon has already drawn breath. Leave the threatened cells before its next turn."
			}
			if !in.FullScene {
				out.Scene.compact(nil)
			}
			return out, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "get_scene", "Read visible figures, objectives, revision, actions and moves_xy_cost triples [x,y,cost]. For tiles and history set full_scene.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSiteInput
			FullScene bool `json:"full_scene,omitempty"`
		}) (mcpScene, error) {
			scene, err := s.readEncounterSite(ctx, mcpScope(caller, in.Session), in.Site)
			out := projectScene(scene)
			if !in.FullScene {
				out.compact(nil)
			}
			return out, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "preview_move", "Quote dungeon movement before contact or action points during initiative.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			At expedition.Point `json:"at" jsonschema:"One-based scene coordinates"`
		}) (expedition.MovePreview, error) {
			if !supportedEncounterSite(in.Site) {
				return expedition.MovePreview{}, mcpExpeditionError(errInput)
			}
			previewMove := s.previewWestgate
			if in.Site == world.OrchardSite {
				previewMove = s.previewOrchard
			} else if signatureRequestSite(in.Site) != "" {
				previewMove = s.previewSignature
			}
			path, err := previewMove(ctx, world.WestgatePreview{
				Scope: mcpScope(caller, in.Session), Site: signatureRequestSite(in.Site), Revision: in.Revision, At: in.At,
			})
			return path, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "preview_spell", "Preview the release footprint and visible targets of a ready spell. Allies can be affected.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			At expedition.Point `json:"at" jsonschema:"One-based center of the spell footprint"`
		}) (expedition.SpellPreview, error) {
			if !supportedEncounterSite(in.Site) {
				return expedition.SpellPreview{}, mcpExpeditionError(errInput)
			}
			previewSpell := s.previewWestgateSpell
			if in.Site == world.OrchardSite {
				previewSpell = s.previewOrchardSpell
			} else if signatureRequestSite(in.Site) != "" {
				previewSpell = s.previewSignatureSpell
			}
			preview, err := previewSpell(ctx, world.WestgatePreview{
				Scope: mcpScope(caller, in.Session), Site: signatureRequestSite(in.Site), Revision: in.Revision, At: in.At,
			})
			return preview, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "act", "Commit a legal order from get_scene. Returns events, changed, active and involved figures, legal actions and moves_xy_cost triples [x,y,cost]. Keep prior title, approach, objective and goals when omitted. Use omit_moves to skip paths. On threat_unchanged retain the last threat. Set full_scene for all figures, tiles and history. Use end_round to finish your remaining consecutive turns up to a delayed activation or leave_party to walk out after objectives. Retreat allows early departure and is equivalent to leave after success. Repeat its command ID and original revision to retrieve the same receipt after interruption.", true,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSceneInput
			OmitMoves    bool               `json:"omit_moves,omitempty"`
			CommandID    string             `json:"command_id" jsonschema:"Stable ID for this command"`
			FullScene    bool               `json:"full_scene,omitempty" jsonschema:"Include map tiles and recent event history in the receipt"`
			SiteRevision *int64             `json:"expected_site_revision,omitempty" jsonschema:"Shared site revision from get_scene"`
			Order        expedition.Command `json:"order" jsonschema:"Typed order from the current scene including actor and any target"`
		}) (mcpReceipt, error) {
			if !supportedEncounterSite(in.Site) {
				return mcpReceipt{}, doormcp.Refuse("Wrong site. Use the active encounter site from get_overland.")
			}
			order := s.orderWestgate
			if in.Site == world.OrchardSite {
				order = s.orderOrchard
			} else if signatureRequestSite(in.Site) != "" {
				order = s.orderSignature
			}
			in.Order.Cost, in.Order.Range, in.Order.Effect = nil, 0, ""
			receipt, err := order(ctx, world.WestgateOrder{
				Scope: mcpScope(caller, in.Session), Site: signatureRequestSite(in.Site), CommandID: in.CommandID, Revision: in.Revision, SiteRevision: in.SiteRevision, Order: in.Order,
			})
			// Leave the stored receipt intact for native clients and replays.
			out := projectReceipt(receipt)
			if !in.FullScene {
				out.Scene.compact(&receipt)
				if in.OmitMoves {
					out.Scene.Moves = nil
				}
			}
			return out, mcpExpeditionError(err)
		})
}

func mcpExpeditionError(err error) error {
	switch {
	case errors.Is(err, expedition.ErrIllegal), errors.Is(err, errWestgateNoMovement), errors.Is(err, errWestgateMissing), errors.Is(err, errOrchardMissing), errors.Is(err, errSignatureOver), errors.Is(err, errSignatureMissing), errors.Is(err, errUnfoundedCompany),
		errors.Is(err, errSharedCompany), errors.Is(err, errRosterLocked):
		return doormcp.Refuse(err.Error())
	case errors.Is(err, errSiteRevision), errors.Is(err, errWestgateRevision):
		return doormcp.Refuse("The encounter changed. Call get_scene for its current revision and legal orders.")
	default:
		return mcpTravelError(err)
	}
}
