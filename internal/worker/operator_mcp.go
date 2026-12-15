package worker

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

// Both roles use the supervised world's /mcp socket. Only the board supplies
// caller headers. A tool name or argument can never switch catalogs.
func (s *store) brokerMCP() http.Handler {
	player := s.playerMCP()
	server := operatorTools{inference: s.inferenceAdmin, social: s.socialAdmin, memories: s.npcMemories, list: s.listOperatorPlayers, ruler: s.operatorPlayer, inspect: s.operatorCharacter, edit: s.editOperatorCharacter, npcs: s.operatorNPCs, editNPC: s.editNPC}.server(s.worldID)
	admin := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, PropagateRequestCancellation: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, err := doormcp.DecodeCaller(r.Header, s.worldID)
		if err != nil {
			http.Error(w, "access denied", http.StatusForbidden)
			return
		}
		if caller.Admin {
			r.Body = http.MaxBytesReader(w, r.Body, 65536)
			admin.ServeHTTP(w, r)
			return
		}
		player.ServeHTTP(w, r)
	})
}

type operatorTools struct {
	inference func(context.Context, world.InferenceRequest) (world.InferenceStatus, error)
	social    func(context.Context, world.SocialRequest) (world.SocialView, error)
	memories  func(context.Context, world.NPCMemoryQuery) (world.NPCMemories, error)
	npcs      func(context.Context, world.NPCQuery) (world.NPCList, error)
	editNPC   func(context.Context, world.NPCEdit) (world.OperatorNPC, error)
	list      func(context.Context, world.OperatorPlayerQuery) (world.OperatorPlayerPage, error)
	ruler     func(context.Context, string, string) (world.OperatorPlayer, error)
	inspect   func(context.Context, world.OperatorCharacterRef) (world.OperatorCharacter, error)
	edit      func(context.Context, world.OperatorCharacterEdit) (world.OperatorCharacter, error)
}

// LocalOperatorMCP adapts the same operations for existing local stdio clients.
func LocalOperatorMCP(c *world.Client, worldID string) *mcp.Server {
	return operatorTools{inference: c.Inference, social: c.Social, memories: c.NPCMemories, list: c.ListOperatorPlayers, ruler: c.OperatorPlayer, inspect: c.OperatorCharacter, edit: c.EditOperatorCharacter, npcs: c.OperatorNPCs, editNPC: c.EditNPC}.server(worldID)
}

type operatorMCPRulerQuery struct {
	Search string `json:"search,omitempty" jsonschema:"Filter by ruler name or ID"`
	After  string `json:"after,omitempty" jsonschema:"Continuation cursor from the previous page"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Maximum number of rulers to return"`
}

type operatorMCPRulerRef struct {
	RulerID string `json:"ruler_id" jsonschema:"ID returned by operator_list_rulers"`
}

type operatorMCPCharacterRef struct {
	operatorMCPRulerRef
	HeroID string `json:"hero_id" jsonschema:"Hero ID returned by operator_inspect_ruler"`
}

type operatorMCPCharacterEdit struct {
	operatorMCPCharacterRef
	Revision          int64 `json:"revision" jsonschema:"Current character revision from operator_inspect_character"`
	AcknowledgeActive bool  `json:"acknowledge_active,omitempty" jsonschema:"Set only after confirming the risk of editing a hero with an active controller"`
	world.OperatorCharacterChanges
}

type operatorMCPCharacterView struct {
	world.OperatorCharacter
	Warnings []string `json:"warnings,omitempty"`
}

func (tools operatorTools) server(worldID string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "therealms-operator", Version: "0.1.0"}, &mcp.ServerOptions{
		Instructions: fmt.Sprintf("This operator session administers %s. Find the ruler and hero, then inspect the character before editing. Review active-session and encounter warnings before making a change.", worldID),
	})
	mcp.AddTool(server, operatorMCPTool("operator_list_rulers", "List rulers in the selected realm, including rulers controlled by other accounts.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPRulerQuery) (*mcp.CallToolResult, world.OperatorPlayerPage, error) {
			page, err := tools.list(ctx, world.OperatorPlayerQuery{WorldID: worldID, Search: in.Search, After: in.After, Limit: in.Limit})
			return nil, page, operatorToolError(err)
		})
	mcp.AddTool(server, operatorMCPTool("operator_inspect_ruler", "Read the selected ruler and the IDs, names and health of their heroes.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPRulerRef) (*mcp.CallToolResult, world.OperatorPlayer, error) {
			player, err := tools.ruler(ctx, worldID, in.RulerID)
			return nil, player, operatorToolError(err)
		})
	mcp.AddTool(server, operatorMCPTool("operator_inspect_character", "Read a hero's editable character sheet, the permitted choices, the current revision and any active-session or encounter warning.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPCharacterRef) (*mcp.CallToolResult, operatorMCPCharacterView, error) {
			character, err := tools.inspect(ctx, world.OperatorCharacterRef{WorldID: worldID, RulerID: in.RulerID, HeroID: in.HeroID})
			view := operatorMCPCharacterView{OperatorCharacter: character}
			if character.Active {
				view.Warnings = append(view.Warnings, "This player is active in the world. Confirm with the operator before setting acknowledge_active.")
			}
			if character.EncounterLocked {
				view.Warnings = append(view.Warnings, "A saved encounter is using this character and can prevent edits.")
			}
			return nil, view, operatorToolError(err)
		})
	mcp.AddTool(server, operatorMCPTool("operator_edit_character", "Save the supplied changes atomically. Use the latest inspected revision and catalog choices. Confirm with the operator before acknowledging an active controller. Encounter locks still apply.", false),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPCharacterEdit) (*mcp.CallToolResult, world.OperatorCharacter, error) {
			character, err := tools.edit(ctx, world.OperatorCharacterEdit{
				OperatorCharacterRef: world.OperatorCharacterRef{WorldID: worldID, RulerID: in.RulerID, HeroID: in.HeroID},
				Revision:             in.Revision, AcknowledgeActive: in.AcknowledgeActive, OperatorCharacterChanges: in.OperatorCharacterChanges,
			})
			return nil, character, operatorToolError(err)
		})
	tools.registerNPCs(server, worldID)
	tools.registerIntelligence(server, worldID)
	return server
}

func operatorMCPTool(name, description string, readOnly bool) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly}}
}

// Preserve actionable refusals without forwarding database or filesystem errors.
func operatorToolError(err error) error {
	var remote *world.RemoteError
	if err == nil || errors.As(err, &remote) {
		return err
	}
	if errors.Is(err, founder.ErrRevision) {
		return errCharacterChanged
	}
	for _, known := range []error{errInput, errPolicy, errNPCChanged, errOperatorPlayerMissing, errCharacterMissing, errCharacterChanged,
		errCharacterActive, errCharacterEncounter, errCharacterDraft, errCharacterInvalid} {
		if errors.Is(err, known) {
			return err
		}
	}
	return errors.New("The realm could not complete this operator request.")
}
