package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/marketpack"
	"github.com/pridkett/therealms/world"
)

func runContent(ctx context.Context, args []string) error {
	const usage = `Usage:
  therealms content check [--manifest PATH]
  therealms content install --manifest PATH --socket PATH --world-id ID
  therealms content status|use-builtin --socket PATH --world-id ID`
	if len(args) == 0 {
		return errors.New(usage)
	}
	command := args[0]
	if command == "check" {
		return checkContent(args)
	}
	flags := flag.NewFlagSet("therealms content "+command, flag.ContinueOnError)
	socket := flags.String("socket", "", "world worker Unix socket path")
	worldID := flags.String("world-id", "", "stable installation world ID")
	var manifest string
	if command == "install" {
		flags.StringVar(&manifest, "manifest", "", "path to a compatible Westgate content pack")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *socket == "" || *worldID == "" {
		return errors.New(usage)
	}
	client := world.NewClient(*socket)
	defer client.Close()
	var info world.ContentPackInfo
	var err error
	switch command {
	case "install":
		if manifest == "" {
			return errors.New(usage)
		}
		data, err := os.ReadFile(manifest)
		if err != nil {
			return err
		}
		if packSchema(data) == expedition.SignatureSchema {
			if _, err := expedition.LoadSignaturePack(data); err != nil {
				return err
			}
			installed, err := client.InstallSignaturePack(ctx, world.SignaturePackInstall{WorldID: *worldID, Source: data})
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(installed)
		}
		if packSchema(data) == marketpack.Schema {
			if _, err := marketpack.Load(data); err != nil {
				return err
			}
			installed, err := client.InstallMarketPack(ctx, world.MarketPackInstall{WorldID: *worldID, Source: data})
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(installed)
		}
		if isOrchardBundle(data) {
			if _, err := expedition.LoadOrchardPack(data); err != nil {
				return err
			}
			installed, err := client.InstallOrchardPack(ctx, world.OrchardPackInstall{WorldID: *worldID, Source: data})
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(installed)
		}
		if _, err := expedition.ValidateContent(data); err != nil {
			return err
		}
		installed, err := client.InstallContent(ctx, *worldID, data)
		if err != nil {
			return err
		}
		info = installed
	case "status":
		info, err = client.ContentStatus(ctx, *worldID)
	case "use-builtin":
		info, err = client.UseBuiltinContent(ctx, *worldID)
	default:
		return errors.New(usage)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(info)
}

func checkContent(args []string) error {
	const usage = "Usage: therealms content check [--manifest PATH]"
	if len(args) == 0 || args[0] != "check" {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("therealms content check", flag.ContinueOnError)
	manifest := flags.String("manifest", "", "check this manifest against installed assets")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New(usage)
	}
	var pack content.Pack
	var err error
	if *manifest == "" {
		pack, err = expedition.BuiltInContent()
	} else {
		data, readErr := os.ReadFile(*manifest)
		if readErr != nil {
			return readErr
		}
		if packSchema(data) == expedition.SignatureSchema {
			pack, err := expedition.LoadSignaturePack(data)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(struct {
				Version string   `json:"version"`
				Sites   []string `json:"sites"`
			}{pack.Version, siteNames(pack)})
		}
		if packSchema(data) == marketpack.Schema {
			market, err := marketpack.Load(data)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(struct {
				Version string `json:"version"`
				Markets int    `json:"markets"`
				Hubs    int    `json:"hubs"`
			}{market.Version, len(market.Markets), len(market.Hubs)})
		}
		if isOrchardBundle(data) {
			orchard, err := expedition.LoadOrchardPack(data)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(orchard.Manifest)
		}
		pack, err = expedition.ValidateContent(data)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(pack)
}

func isOrchardBundle(data []byte) bool {
	return packSchema(data) == expedition.OrchardSchema
}

func packSchema(data []byte) string {
	var header struct{ Schema string }
	if json.Unmarshal(data, &header) != nil {
		return ""
	}
	return header.Schema
}

func siteNames(pack expedition.SignaturePack) []string {
	var names []string
	for _, site := range pack.Sites {
		names = append(names, site.Name)
	}
	return names
}
