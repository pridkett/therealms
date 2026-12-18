package worker

import (
	"context"
	"errors"
	"slices"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func (s *store) registerObservationTools(server *doormcp.Server) {
	doormcp.AddTool(server, "get_westgate_records", "Read owned Westgate property and the site fixtures when the party is at Westgate.", false,
		func(ctx context.Context, caller doormcp.Caller, in mcpSessionInput) (mcpSiteRecords, error) {
			status, err := s.siteStatus(ctx, mcpScope(caller, in.Session))
			return projectRecords(status), mcpGameError(err)
		})
	doormcp.AddTool(server, "inspect_map", "Inspect the discovered encounter map or a rectangular subset of it. Bounds are one-based and inclusive.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSiteInput
			From *expedition.Point `json:"from,omitempty"`
			To   *expedition.Point `json:"to,omitempty"`
		}) (world.ObservedMap, error) {
			scene, err := s.readEncounterSite(ctx, mcpScope(caller, in.Session), in.Site)
			if err != nil {
				return world.ObservedMap{}, mcpExpeditionError(err)
			}
			out, err := observedMap(scene, in.From, in.To)
			return out, mcpExpeditionError(err)
		})
	doormcp.AddTool(server, "inspect_figure", "Inspect a party member or another currently visible figure from the scene.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSiteInput
			FigureID string `json:"figure_id"`
		}) (mcpFigure, error) {
			scene, err := s.readEncounterSite(ctx, mcpScope(caller, in.Session), in.Site)
			if err != nil {
				return mcpFigure{}, mcpExpeditionError(err)
			}
			i := slices.IndexFunc(scene.Actors, func(actor expedition.Actor) bool { return actor.ID == in.FigureID })
			if i < 0 {
				return mcpFigure{}, doormcp.Refuse("That figure is unavailable from this scene.")
			}
			return projectFigure(scene.Actors[i], scene.Active), nil
		})
	doormcp.AddTool(server, "inspect_feature", "Inspect a feature identified on your visible or remembered map, and see any legal actions.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSiteInput
			ID string `json:"feature_id" jsonschema:"Stable object ID from get_scene or inspect_map"`
		}) (world.ObservedFeature, error) {
			scene, err := s.readEncounterSite(ctx, mcpScope(caller, in.Session), in.Site)
			if err != nil {
				return world.ObservedFeature{}, mcpExpeditionError(err)
			}
			feature, visible := observedFeature(scene, in.ID)
			if !visible {
				return world.ObservedFeature{}, doormcp.Refuse("That feature is unavailable from this scene.")
			}
			return feature, nil
		})
	doormcp.AddTool(server, "read_events", "Read durable visible encounter events after a scene revision. Omit site for the current expedition, or Westgate when outside. Resume with next_cursor until more is false.", false,
		func(ctx context.Context, caller doormcp.Caller, in struct {
			mcpSessionInput
			Site   string `json:"site,omitempty" jsonschema:"Encounter site ID. Defaults to the current expedition, or Westgate outside."`
			Cursor int64  `json:"after_cursor,omitempty"`
			Limit  int    `json:"limit,omitempty" jsonschema:"Maximum number of command batches, up to 100"`
		}) (world.ObservedEvents, error) {
			events, err := s.observations(ctx, mcpScope(caller, in.Session), in.Site, in.Cursor, in.Limit)
			if errors.Is(err, errFutureObservation) {
				return world.ObservedEvents{}, doormcp.Refuse(err.Error())
			}
			return projectJournal(events), mcpExpeditionError(err)
		})
}
