package main

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/therealms/world"
)

// Operator MCP uses the same private Unix socket as the local admin commands.
// It has no listener and is never registered on the brokered player MCP route.
func runOperatorMCP(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("therealms operator-mcp", flag.ContinueOnError)
	socketPath := flags.String("socket", "", "private world worker Unix socket")
	worldID := flags.String("world-id", "", "stable installation world ID")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *socketPath == "" || *worldID == "" {
		return errors.New("operator-mcp requires --socket and --world-id")
	}
	client := world.NewClient(*socketPath)
	defer client.Close()
	status, err := client.Status(ctx, *worldID)
	if err != nil {
		return fmt.Errorf("connect to selected world: %w", err)
	}
	if status.WorldID != *worldID {
		return fmt.Errorf("selected realm %q differs from worker realm %q", *worldID, status.WorldID)
	}
	return operatorMCPServer(client, status.WorldID).Run(ctx, &mcp.StdioTransport{})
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

func operatorMCPServer(client *world.Client, worldID string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "therealms-operator", Version: "0.1.0"}, &mcp.ServerOptions{
		Instructions: fmt.Sprintf("This local operator session administers %s. Find the ruler and hero, then inspect the character before editing. Review active-session and encounter warnings before making a change.", worldID),
	})
	mcp.AddTool(server, operatorMCPTool("operator_list_rulers", "List rulers in the selected realm, including rulers controlled by other accounts.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPRulerQuery) (*mcp.CallToolResult, world.OperatorPlayerPage, error) {
			page, err := client.ListOperatorPlayers(ctx, world.OperatorPlayerQuery{WorldID: worldID, Search: in.Search, After: in.After, Limit: in.Limit})
			return nil, page, err
		})
	mcp.AddTool(server, operatorMCPTool("operator_inspect_ruler", "Read the selected ruler and the IDs, names and health of their heroes.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPRulerRef) (*mcp.CallToolResult, world.OperatorPlayer, error) {
			player, err := client.OperatorPlayer(ctx, worldID, in.RulerID)
			return nil, player, err
		})
	mcp.AddTool(server, operatorMCPTool("operator_inspect_character", "Read a hero's editable character sheet, the permitted choices, the current revision and any active-session or encounter warning.", true),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPCharacterRef) (*mcp.CallToolResult, operatorMCPCharacterView, error) {
			character, err := client.OperatorCharacter(ctx, world.OperatorCharacterRef{WorldID: worldID, RulerID: in.RulerID, HeroID: in.HeroID})
			view := operatorMCPCharacterView{OperatorCharacter: character}
			if character.Active {
				view.Warnings = append(view.Warnings, "This player is active in the world. Confirm with the operator before setting acknowledge_active.")
			}
			if character.EncounterLocked {
				view.Warnings = append(view.Warnings, "A saved encounter is using this character and can prevent edits.")
			}
			return nil, view, err
		})
	mcp.AddTool(server, operatorMCPTool("operator_edit_character", "Save the supplied changes atomically. Use the latest inspected revision and catalog choices. Confirm with the operator before acknowledging an active controller. Encounter locks still apply.", false),
		func(ctx context.Context, _ *mcp.CallToolRequest, in operatorMCPCharacterEdit) (*mcp.CallToolResult, world.OperatorCharacter, error) {
			character, err := client.EditOperatorCharacter(ctx, world.OperatorCharacterEdit{
				OperatorCharacterRef: world.OperatorCharacterRef{WorldID: worldID, RulerID: in.RulerID, HeroID: in.HeroID},
				Revision:             in.Revision, AcknowledgeActive: in.AcknowledgeActive, OperatorCharacterChanges: in.OperatorCharacterChanges,
			})
			return nil, character, err
		})
	return server
}

func operatorMCPTool(name, description string, readOnly bool) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly}}
}
