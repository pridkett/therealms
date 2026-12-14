package main

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/therealms/internal/worker"
	"github.com/pridkett/therealms/world"
)

// Keep existing local stdio clients on the same tool catalog as the worker.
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
	return worker.LocalOperatorMCP(client, status.WorldID).Run(ctx, &mcp.StdioTransport{})
}
