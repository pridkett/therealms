package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"

	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/world"
)

func runArt(ctx context.Context, args []string) error {
	const usage = `Usage:
  therealms art install --socket PATH --world-id ID [--managed] --manifest PATH
  therealms art status --socket PATH --world-id ID [--managed]
  therealms art use-builtin --socket PATH --world-id ID [--managed]`
	if len(args) == 0 {
		return errors.New(usage)
	}
	command := args[0]
	flags := flag.NewFlagSet("therealms art "+command, flag.ContinueOnError)
	socket := flags.String("socket", "", "world worker Unix socket path")
	worldID := flags.String("world-id", "", "stable installation world ID")
	managed := flags.Bool("managed", false, "address a world created in Administration on this installation socket")
	var manifest string
	if command == "install" {
		flags.StringVar(&manifest, "manifest", "", "path to an authored art manifest")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *socket == "" || *worldID == "" {
		return errors.New(usage)
	}
	client := world.NewClient(*socket)
	defer client.Close()
	if *managed {
		client = client.ForRealm(*worldID)
	}
	var info world.ArtSkinInfo
	var err error
	switch command {
	case "install":
		if manifest == "" {
			return errors.New(usage)
		}
		var skin world.ArtSkin
		skin, err = artpack.ReadManifest(manifest)
		if err != nil {
			return err
		}
		info, err = client.InstallArt(ctx, *worldID, skin)
	case "status":
		info, err = client.ArtStatus(ctx, *worldID)
	case "use-builtin":
		info, err = client.UseBuiltinArt(ctx, *worldID)
	default:
		return errors.New(usage)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(info)
}
