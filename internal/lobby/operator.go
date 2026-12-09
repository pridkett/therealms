package lobby

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

func operatorAllowed(c door.Context) bool {
	return c.Operator && c.BoardID != "" && c.PlayerID > 0
}

func runAdministration(ctx context.Context, session *door.Session, client *world.Client, worldID string) error {
	if !operatorAllowed(session.Ctx) {
		return nil
	}
	var feedback string
	for {
		status, err := client.OperatorStatus(ctx, worldID)
		if err != nil {
			return err
		}
		limit := "unlimited"
		if status.DefaultRulerLimit != nil {
			limit = strconv.FormatInt(*status.DefaultRulerLimit, 10)
		}
		items := []screen.Item{
			{Key: 'W', Label: "World status"},
			{Key: 'P', Label: "Set movement policy"},
			{Key: 'L', Label: "Set ruler creation limit"},
			{Key: 'M', Label: "Mail"},
			{Key: 'B', Label: "Back to The Realms"},
		}
		info := []string{fmt.Sprintf("Board reset %s (%s)", status.Calendar.BoardReset, status.Calendar.BoardZone),
			"Current movement " + describeMovement(status.MovementRules), fmt.Sprintf("Default ruler limit %s", limit),
			terminalText(status.Mail.Message)}
		if next := status.NextMovementRules; next != nil {
			info = append(info, "Movement from board day "+next.EffectiveOn+" will allow "+describeMovement(*next))
		}
		if feedback != "" {
			info = append(info, feedback)
		}
		selected, err := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
			Title: "The Realms Administration", Subtitle: worldID, Theme: screen.Amber, Items: items, Info: info,
		})
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		feedback = ""
		switch items[selected].Key {
		case 'W':
			if err := showWorldStatus(session, status, limit); err != nil {
				return err
			}
		case 'P':
			feedback, err = changeMovementPolicy(ctx, session, client, worldID, status.MovementRules)
			if err != nil {
				return err
			}
		case 'L':
			value, saved, err := askOperatorValue(session, "Set ruler creation limit", []string{
				"Current default " + limit, "Type a nonnegative count or unlimited.",
			})
			if err != nil {
				return err
			}
			if !saved {
				continue
			}
			limit := world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: worldID}}
			if value != "unlimited" {
				parsed, err := strconv.ParseInt(value, 10, 64)
				if err != nil || parsed < 0 {
					feedback = "Enter a nonnegative count or unlimited."
					continue
				}
				limit.Limit = &parsed
			}
			if err := client.SetRulerLimit(ctx, limit); err != nil {
				feedback = terminalText(err.Error())
			} else {
				feedback = "Ruler creation limit saved for future rulers."
			}
		case 'M':
			if err := runOperatorMail(ctx, session, client, worldID); err != nil {
				return err
			}
		}
	}
}

func describeMovement(rules world.MovementRules) string {
	return fmt.Sprintf("%d daily hexes at %d units per hex", rules.DailyHexes, rules.UnitsPerHex)
}

func changeMovementPolicy(ctx context.Context, session *door.Session, client *world.Client, worldID string, current world.MovementRules) (string, error) {
	value, saved, err := askOperatorValue(session, "Set movement policy", []string{
		"Current movement " + describeMovement(current), "Enter daily hexes, then units per hex.",
		"Separate the two numbers with a space.",
	})
	if err != nil || !saved {
		return "", err
	}
	fields := strings.Fields(value)
	const invalid = "Enter two numbers from 1 to 1000, daily hexes first."
	if len(fields) != 2 {
		return invalid, nil
	}
	hexes, hexErr := strconv.Atoi(fields[0])
	units, unitErr := strconv.Atoi(fields[1])
	if hexErr != nil || unitErr != nil || hexes < 1 || hexes > 1000 || units < 1 || units > 1000 {
		return invalid, nil
	}
	rules, err := client.SetMovementRules(ctx, world.TravelSettings{
		WorldID: worldID, MovementRules: world.MovementRules{UnitsPerHex: units, DailyHexes: hexes},
	})
	if err != nil {
		return terminalText(err.Error()), nil
	}
	return "Movement policy saved for board day " + rules.EffectiveOn + ".", nil
}

func showWorldStatus(session *door.Session, status world.OperatorStatus, limit string) error {
	calendar := status.Calendar
	lines := []string{
		fmt.Sprintf("Board day %s. Reset %s (%s).", calendar.BoardDay, calendar.BoardReset, calendar.BoardZone),
		"Last rollover " + adminTime(calendar.LastRollover),
		"Next rollover " + adminTime(calendar.NextRollover),
		"Campaign clock " + adminTime(calendar.CampaignTime),
		"Current movement " + describeMovement(status.MovementRules),
		fmt.Sprintf("Ruler limit %s (%d account overrides)", limit, status.RulerOverrides),
		fmt.Sprintf("Campaign effects %d pending, %d overdue", status.PendingCampaign, status.OverdueCampaign),
		fmt.Sprintf("Active controllers %d", len(status.Controllers)),
	}
	if next := status.NextMovementRules; next != nil {
		lines = append(lines, "Movement from board day "+next.EffectiveOn+" will allow "+describeMovement(*next))
	}
	if status.NextCampaign != nil {
		lines = append(lines, "Next campaign effect "+adminTime(*status.NextCampaign))
	}
	for _, controller := range status.Controllers {
		lines = append(lines, fmt.Sprintf("%s, board day %s, since %s", terminalText(controller.RulerName),
			controller.BoardDay, adminTime(controller.StartedAt)))
	}
	for _, pack := range status.ContentPacks {
		if pack.Error != "" {
			lines = append(lines, "Content error "+terminalText(pack.Error))
		} else {
			lines = append(lines, fmt.Sprintf("Content pack %s %s (rules %s)", pack.Namespace, pack.Version, pack.Rules))
		}
	}
	return screen.InfoTheme(menuPort{session}, session.GetKey, "World status", lines, screen.Amber)
}

func runOperatorMail(ctx context.Context, session *door.Session, client *world.Client, worldID string) error {
	var feedback string
	for {
		status, err := client.MailDiagnostics(ctx, worldID)
		if err != nil {
			return err
		}
		info := []string{
			terminalText(status.Message),
			fmt.Sprintf("Board %s / installation %s", terminalText(status.Binding.BoardID), status.Binding.InstallationID),
			fmt.Sprintf("Pending copies %d / failed %d", status.Pending, status.Failed),
		}
		if status.Binding.Identity != nil {
			info = append(info, "Sender "+terminalText(status.Binding.Identity.DisplayName))
		}
		if status.OldestPending != nil {
			info = append(info, "Oldest pending copy "+adminTime(*status.OldestPending))
		}
		if status.LastAck != nil {
			info = append(info, "Last acknowledgment "+adminTime(*status.LastAck))
		}
		if feedback != "" {
			info = append(info, feedback)
		}
		items := []screen.Item{
			{Key: 'C', Label: "Check configuration"},
			{Key: 'T', Label: "Send test to my Renegade mailbox"},
			{Key: 'R', Label: "Retry pending"},
			{Key: 'B', Label: "Back to Administration"},
		}
		selected, err := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
			Title: "Mail administration", Theme: screen.Amber, Info: info, Items: items,
		})
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		switch items[selected].Key {
		case 'C':
			_, err = client.CheckMail(ctx, worldID)
			feedback = "Sender configuration checked."
		case 'R':
			_, err = client.RetryMail(ctx, worldID)
			feedback = "Pending copies queued for retry."
		case 'T':
			receipt, sendErr := client.SendTestMail(ctx, world.MailTestRequest{
				MailAdminRequest: world.MailAdminRequest{WorldID: worldID},
				RecipientID:      session.Ctx.PlayerID, RequestID: rand.Text(),
			})
			err = sendErr
			feedback = fmt.Sprintf("Test delivered to your mailbox (message %d).", receipt.MessageID)
		}
		if err != nil {
			feedback = terminalText(err.Error())
		}
	}
}

func adminTime(at time.Time) string { return at.UTC().Format("2006-01-02 15:04 UTC") }

func askOperatorValue(session *door.Session, title string, help []string) (string, bool, error) {
	prompt := screen.Prompt{
		Title: title, Lines: help, Theme: screen.Amber, Editing: true,
		Buttons: []screen.PromptButton{{Label: "Save", Key: door.KeyEnter}, {Label: "Cancel", Key: door.KeyEsc}},
	}
	var saved bool
	err := screen.WithKitty(session, func(terminal *screen.KittyScreen) error {
		for {
			key, err := terminal.Panels().ReadPrompt(session.GetKey, &prompt)
			if err != nil {
				return err
			}
			switch key {
			case door.KeyEnter:
				saved = true
				return nil
			case door.KeyEsc:
				return nil
			case door.KeyBackspace:
				if len(prompt.Field) > 0 {
					prompt.Field = prompt.Field[:len(prompt.Field)-1]
				}
			default:
				if key >= 32 && key < 127 && len(prompt.Field) < 32 {
					prompt.Field += string(rune(key))
				}
			}
		}
	})
	return strings.ToLower(strings.TrimSpace(prompt.Field)), saved, err
}
