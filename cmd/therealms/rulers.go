package main

import (
	"context"
	"errors"
	"flag"
	"strconv"

	"github.com/pridkett/therealms/world"
)

func setRulerLimit(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("therealms ruler-limit", flag.ContinueOnError)
	socket := flags.String("socket", "", "world worker Unix socket path")
	worldID := flags.String("world-id", "", "stable installation world ID")
	boardID := flags.String("board-id", "", "BBS board ID for an account override")
	playerID := flags.Int64("player-id", 0, "BBS account number for an override")
	maximum := flags.String("limit", "", "nonnegative count, unlimited, or inherit for an account")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *socket == "" || *worldID == "" ||
		(*boardID == "" && *playerID != 0) || (*boardID != "" && *playerID < 1) {
		return errors.New("specify the world and socket, and both --board-id and --player-id for an account override")
	}
	limit := world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: *worldID}}
	if *playerID > 0 {
		limit.OwnerID = world.BBSOwnerID(*boardID, *playerID)
	}
	switch *maximum {
	case "unlimited":
	case "inherit":
		if limit.OwnerID == "" {
			return errors.New("only an account override may inherit")
		}
		limit.Inherit = true
	default:
		count, err := strconv.ParseInt(*maximum, 10, 64)
		if err != nil || count < 0 {
			return errors.New("--limit requires a nonnegative count, unlimited, or inherit")
		}
		limit.Limit = &count
	}
	client := world.NewClient(*socket)
	defer client.Close()
	return client.SetRulerLimit(ctx, limit)
}
