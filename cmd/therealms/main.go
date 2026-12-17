package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/lobby"
	"github.com/pridkett/therealms/internal/worker"
	"github.com/pridkett/therealms/world"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) (err error) {
	const usage = `Usage:
  therealms serve --db PATH --socket PATH --world-id ID [--board-zone ZONE] [--board-reset HH:MM]
  therealms status --socket PATH --world-id ID
  therealms admin status|backup|restore
  therealms mail status|check|retry|test --socket PATH --world-id ID
  therealms content check [--manifest PATH]
  therealms content install|status|use-builtin --socket PATH --world-id ID
  therealms art install|status|use-builtin --socket PATH --world-id ID
  therealms map check|guide [--file PATH]   (therealms map --help for details)
  therealms door --socket PATH --world-id ID
  therealms mcp --dir WORLD --mcp-socket PATH --mcp-world ID
  therealms operator-mcp --socket PATH --world-id ID
  therealms ruler-limit --socket PATH --world-id ID --limit LIMIT`
	if len(args) == 0 {
		return errors.New(usage)
	}
	if args[0] != "door" {
		// Workers and commands with no caller session log to Afterbaud's
		// pipe, or stderr. The door logs through its session.
		door.StartLogging()
		defer door.FlushLogs(time.Second)
	}
	if operatorChange(args) {
		defer func() { logOperatorChange(args, err) }()
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Println(usage)
		return nil
	case "serve":
		flags := flag.NewFlagSet("therealms serve", flag.ContinueOnError)
		var config worker.Config
		flags.StringVar(&config.Database, "db", "", "world SQLite database path")
		flags.StringVar(&config.Socket, "socket", "", "world worker Unix socket path")
		flags.StringVar(&config.WorldID, "world-id", "", "stable installation world ID")
		flags.StringVar(&config.BoardZone, "board-zone", "", "IANA timezone for a new world (defaults to the Afterbaud board zone or UTC)")
		flags.StringVar(&config.Seed, "world-seed", "", "specific uint64 terrain seed for a new world")
		flags.StringVar(&config.BoardReset, "board-reset", "", "HH:MM local rollover for a new world (default 00:00)")
		flags.DurationVar(&config.BattleDecisionWindow, "battle-decision-timeout", 0, "shared battle turn decision deadline (default 3m)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New(usage)
		}
		config.Inference = worker.InferenceEnvironment()
		config.BoardZoneFallback = boardZone()
		config.AllowedAncestries = os.Getenv("REALMS_ALLOWED_ANCESTRIES")
		return worker.Run(ctx, config)
	case "ruler-limit":
		return setRulerLimit(ctx, args[1:])
	case "operator-mcp":
		return runOperatorMCP(ctx, args[1:])
	case "mcp":
		flags := flag.NewFlagSet("therealms mcp", flag.ContinueOnError)
		var mcp doormcp.WorkerFlags
		mcp.AddFlags(flags)
		flags.Usage = func() {
			fmt.Fprintln(flags.Output(), "Usage of therealms mcp (admin-characters-v1):")
			flags.PrintDefaults()
		}
		dir := flags.String("dir", ".", "installed world directory")
		decisionWindow := flags.Duration("battle-decision-timeout", 0, "shared battle turn decision deadline (default 3m)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New(usage)
		}
		return worker.Run(ctx, worker.Config{
			Database: filepath.Join(*dir, "world.db"), Socket: mcp.Socket, WorldID: mcp.World,
			BoardZoneFallback: boardZone(), BattleDecisionWindow: *decisionWindow,
			AllowedAncestries: os.Getenv("REALMS_ALLOWED_ANCESTRIES"),
		})
	case "content":
		return runContent(ctx, args[1:])
	case "art":
		return runArt(ctx, args[1:])
	case "map":
		return runMap(args[1:])
	case "admin":
		return runOperator(ctx, args[1:])
	case "mail":
		return runMail(ctx, args[1:])
	case "status", "door":
		flags := flag.NewFlagSet("therealms "+args[0], flag.ContinueOnError)
		socketPath := flags.String("socket", "", "world worker Unix socket path")
		worldID := flags.String("world-id", "", "stable installation world ID")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		rawRealms, hasRealms := os.LookupEnv(lobby.RealmListEnvironment)
		if !hasRealms {
			rawRealms, hasRealms = os.LookupEnv("RENEGADE_REALMS_JSON")
		}
		pickRealm := args[0] == "door" && hasRealms
		if flags.NArg() != 0 || (!pickRealm && (*socketPath == "" || *worldID == "")) {
			return errors.New(usage)
		}
		if args[0] == "door" {
			return runDoor(ctx, *socketPath, *worldID, rawRealms, pickRealm)
		}
		client := world.NewClient(*socketPath)
		defer client.Close()
		status, err := client.Status(ctx, *worldID)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	default:
		return errors.New(usage)
	}
}

// operatorChange reports whether args is a sysop command that changes the
// world, which the door log records.
func operatorChange(args []string) bool {
	switch args[0] {
	case "ruler-limit":
		return true
	case "admin", "content", "art", "mail":
		if len(args) < 2 {
			return false
		}
		switch args[1] {
		case "status", "check", "help", "-h", "--help":
			return false
		}
		return true
	}
	return false
}

func logOperatorChange(args []string, err error) {
	command := args[0]
	if len(args) > 1 {
		command += " " + args[1]
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		slog.Error("sysop command failed", "command", command, "args", args[1:], "error", err)
		return
	}
	if err == nil {
		slog.Info("sysop command", "command", command, "args", args[1:])
	}
}

func runDoor(ctx context.Context, socketPath, worldID, rawRealms string, pickRealm bool) (err error) {
	var realms []lobby.Realm
	if pickRealm {
		realms, err = lobby.DecodeRealms(rawRealms)
		if err != nil {
			return err
		}
	}
	launch, err := door.LoadContext()
	if err != nil {
		return err
	}
	session, err := door.Open(launch, os.Stdin, os.Stdout, door.Options{})
	if err != nil {
		return err
	}
	defer session.Close()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("door panicked", "panic", fmt.Sprint(r), "stack", string(debug.Stack()))
			panic(r)
		}
		switch {
		case err == nil || ctx.Err() != nil:
		case errors.Is(err, door.ErrHangup), errors.Is(err, door.ErrIdle), errors.Is(err, door.ErrTimeUp):
			slog.Info("caller left", "world", worldID, "reason", err.Error())
		default:
			slog.Error("door ended with an error", "world", worldID, "error", err)
		}
	}()
	if pickRealm {
		return lobby.RunRealms(ctx, session, realms)
	}
	client := world.NewClient(socketPath)
	defer client.Close()
	return lobby.Run(ctx, session, client, worldID)
}

func boardZone() string {
	if value, ok := os.LookupEnv("AFTERBAUD_BOARD_ZONE"); ok {
		return value
	}
	return os.Getenv("RENEGADE_BOARD_ZONE")
}
