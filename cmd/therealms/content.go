package main

import (
	"encoding/json"
	"errors"
	"flag"
	"os"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/expedition"
)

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
		pack, err = expedition.ValidateContent(data)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(pack)
}
