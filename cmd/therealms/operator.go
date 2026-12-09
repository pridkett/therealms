package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pridkett/therealms/internal/worker"
	"github.com/pridkett/therealms/world"
)

const operatorUsage = `Usage:
  therealms admin status --socket PATH --world-id ID [--json]
  therealms admin movement --socket PATH --world-id ID --ratio N --hexes N
  therealms admin dungeon --socket PATH --world-id ID --idle-days N
  therealms admin siege --socket PATH --world-id ID --days N
  therealms admin court --socket PATH --world-id ID --days N
  therealms admin backup --db PATH --backup PATH --world-id ID
  therealms admin restore --backup PATH --db PATH --world-id ID`

func runOperator(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(operatorUsage)
	}
	fs := flag.NewFlagSet("therealms admin "+args[0], flag.ContinueOnError)
	worldID := fs.String("world-id", "", "stable installation world ID")
	switch args[0] {
	case "-h", "--help", "help":
		_, err := fmt.Fprintln(os.Stdout, operatorUsage)
		return err
	case "status":
		socket := fs.String("socket", "", "private world worker socket")
		jsonOutput := fs.Bool("json", false, "emit machine-readable status")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *socket == "" || *worldID == "" {
			return errors.New("admin status requires --socket and --world-id")
		}
		client := world.NewClient(*socket)
		defer client.Close()
		status, err := client.OperatorStatus(ctx, *worldID)
		if err != nil {
			return err
		}
		if *jsonOutput {
			encoder := json.NewEncoder(os.Stdout)
			encoder.SetIndent("", "  ")
			return encoder.Encode(status)
		}
		_, err = fmt.Fprint(os.Stdout, formatOperatorStatus(status))
		return err
	case "movement":
		socket := fs.String("socket", "", "private world worker socket")
		ratio := fs.Int("ratio", 0, "maximum movement cost per overland step")
		hexes := fs.Int("hexes", 0, "daily allowance measured in maximum-cost steps")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *socket == "" || *worldID == "" || *ratio < 1 || *hexes < 1 {
			return errors.New("admin movement requires --socket, --world-id, --ratio and --hexes")
		}
		client := world.NewClient(*socket)
		defer client.Close()
		rules, err := client.SetMovementRules(ctx, world.TravelSettings{
			WorldID: *worldID, MovementRules: world.MovementRules{UnitsPerHex: *ratio, DailyHexes: *hexes},
		})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(rules)
	case "dungeon":
		socket := fs.String("socket", "", "private world worker socket")
		days := fs.Int("idle-days", 0, "elapsed inactive days before a dungeon resets")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *socket == "" || *worldID == "" || *days < 1 {
			return errors.New("admin dungeon requires --socket, --world-id and --idle-days")
		}
		client := world.NewClient(*socket)
		defer client.Close()
		settings, err := client.SetDungeonIdle(ctx, world.DungeonSettings{WorldID: *worldID, IdleDays: *days})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(settings)
	case "siege":
		socket := fs.String("socket", "", "private world worker socket")
		days := fs.Int("days", 0, "supplied days required for new sieges")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *socket == "" || *worldID == "" || *days < 1 || *days > 30 {
			return errors.New("admin siege requires --socket, --world-id and --days between 1 and 30")
		}
		client := world.NewClient(*socket)
		defer client.Close()
		settings, err := client.SetSiegeDuration(ctx, world.SiegeSettings{WorldID: *worldID, Days: *days})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(settings)
	case "court":
		socket := fs.String("socket", "", "private world worker socket")
		days := fs.Int("days", 0, "board days before an exiled court can resettle")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *socket == "" || *worldID == "" || *days < 1 || *days > 30 {
			return errors.New("admin court requires --socket, --world-id and --days between 1 and 30")
		}
		client := world.NewClient(*socket)
		defer client.Close()
		settings, err := client.SetCourtDelay(ctx, world.CourtSettings{WorldID: *worldID, Days: *days})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(settings)
	case "backup", "restore":
		database := fs.String("db", "", "world SQLite database path")
		backup := fs.String("backup", "", "standalone backup path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 || *database == "" || *backup == "" || *worldID == "" {
			return fmt.Errorf("admin %s requires --db, --backup and --world-id", args[0])
		}
		if args[0] == "restore" {
			return worker.Restore(ctx, *backup, *database, *worldID)
		}
		return worker.Backup(ctx, *database, *backup, *worldID)
	default:
		return fmt.Errorf("unknown admin command %q", args[0])
	}
}

func formatOperatorStatus(status world.OperatorStatus) string {
	var display strings.Builder
	fmt.Fprintf(&display, "The Realms Administration  |  %s  |  schema %d\n", status.WorldID, status.SchemaVersion)
	calendar := status.Calendar
	fmt.Fprintf(&display, "Board day %s, reset %s (%s)\n", calendar.BoardDay, calendar.BoardReset, calendar.BoardZone)
	fmt.Fprintf(&display, "Last rollover %s\nNext rollover %s\nCampaign clock %s\n",
		calendar.LastRollover.Format(time.RFC3339), calendar.NextRollover.Format(time.RFC3339), calendar.CampaignTime.Format(time.RFC3339))
	limit := "unlimited"
	if status.DefaultRulerLimit != nil {
		limit = fmt.Sprint(*status.DefaultRulerLimit)
	}
	fmt.Fprintf(&display, "Daily movement %d units, with a maximum of %d per overland step\n",
		status.DailyMovement, status.MovementRules.UnitsPerHex)
	if next := status.NextMovementRules; next != nil {
		fmt.Fprintf(&display, "Movement from board day %s will grant %d units, with a maximum of %d per overland step\n",
			next.EffectiveOn, next.Allowance(), next.UnitsPerHex)
	}
	fmt.Fprintf(&display, "Ruler limit %s (%d account overrides)\n", limit, status.RulerOverrides)
	fmt.Fprintf(&display, "Campaign effects %d pending, %d overdue\n", status.PendingCampaign, status.OverdueCampaign)
	if status.NextCampaign != nil {
		fmt.Fprintf(&display, "Next campaign effect %s\n", status.NextCampaign.Format(time.RFC3339))
	}
	fmt.Fprintf(&display, "Active controllers %d\n", len(status.Controllers))
	for _, controller := range status.Controllers {
		fmt.Fprintf(&display, "  %s (%s), board day %s, since %s\n", controller.RulerName, controller.RulerID,
			controller.BoardDay, controller.StartedAt.Format(time.RFC3339))
	}
	for _, pack := range status.ContentPacks {
		if pack.Error != "" {
			fmt.Fprintf(&display, "Content pack error %s\n", pack.Error)
		} else {
			fmt.Fprintf(&display, "Content pack %s %s (rules %s)\n", pack.Namespace, pack.Version, pack.Rules)
		}
	}
	mail := status.Mail
	fmt.Fprintf(&display, "BBS mail %d pending, %d failed\n", mail.Pending, mail.Failed)
	if mail.Binding.BoardID != "" {
		fmt.Fprintf(&display, "Board %s, installation %s\n", mail.Binding.BoardID, mail.Binding.InstallationID)
	}
	if mail.Binding.Identity != nil {
		fmt.Fprintf(&display, "Sender %s (%s)\n", mail.Binding.Identity.DisplayName, mail.Binding.Identity.ID)
	}
	if mail.OldestPending != nil {
		fmt.Fprintf(&display, "Oldest pending copy %s\n", mail.OldestPending.Format(time.RFC3339))
	}
	if mail.LastAck != nil {
		fmt.Fprintf(&display, "Last acknowledgment %s\n", mail.LastAck.Format(time.RFC3339))
	}
	fmt.Fprintln(&display, mail.Message)
	return display.String()
}
