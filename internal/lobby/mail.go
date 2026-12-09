package lobby

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
)

func prepareMailEntry(ctx context.Context, terminal *door.Session, client *world.Client, owner world.OwnerRef) (*world.MailEntryOptions, error) {
	options := &world.MailEntryOptions{BoardID: terminal.Ctx.BoardID, PlayerID: terminal.Ctx.PlayerID}
	prefs, err := client.MailEntry(ctx, world.MailAccount{
		WorldID: owner.WorldID, OwnerID: owner.OwnerID, BoardID: options.BoardID, PlayerID: options.PlayerID,
	})
	if err != nil {
		return nil, err
	}
	if !prefs.FirstEntryRequired {
		return options, nil
	}
	items := []screen.Item{
		{Key: 'C', Label: "Continue with Renegade mailbox copies"},
		{Key: 'N', Label: "Continue with in-game notices only"},
		{Key: 'B', Label: "Back to your rulers"},
	}
	selected, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
		Title: "Welcome to The Realms",
		Info: []string{
			"Read mission notices and siege letters in Messages.",
			"You can change Renegade mailbox copies at any time.",
		},
		Items: items, Default: 0, Theme: screen.Amber,
	})
	if err != nil || selected < 0 || items[selected].Key == 'B' {
		return nil, err
	}
	enabled := items[selected].Key == 'C'
	options.CopyToBBS = &enabled
	return options, nil
}

func runMessages(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, sound *doorsound.Player) error {
	var before int64
	var previous []int64
	for {
		inbox, err := client.ListMail(ctx, scope, before, 5)
		if err != nil {
			return err
		}
		prefs, err := client.MailPreferences(ctx, scope)
		if err != nil {
			return err
		}
		items := make([]screen.Item, 0, len(inbox.Notices)+4)
		for i, item := range inbox.Notices {
			marker := "  "
			if item.Unread {
				marker = "* "
			}
			items = append(items, screen.Item{Key: byte('1' + i), Label: marker + terminalText(item.Subject)})
		}
		if inbox.NextBefore != 0 {
			items = append(items, screen.Item{Key: 'N', Label: "Older messages"})
		}
		if len(previous) > 0 {
			items = append(items, screen.Item{Key: 'P', Label: "Newer messages"})
		}
		setting := "off"
		if prefs.CopyToBBS {
			setting = "on"
		}
		items = append(items, screen.Item{Key: 'C', Label: "Renegade mailbox copies: " + setting},
			screen.Item{Key: 'B', Label: "Back to your ruler"})
		selected, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
			Title: "Messages", Subtitle: fmt.Sprintf("%d unread", inbox.Unread), Items: items, Theme: screen.Amber,
		})
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		switch items[selected].Key {
		case 'N':
			previous = append(previous, before)
			before = inbox.NextBefore
		case 'P':
			before = previous[len(previous)-1]
			previous = previous[:len(previous)-1]
		case 'C':
			enabled := !prefs.CopyToBBS
			message := "Send BBS copies of new notices?"
			if !enabled {
				message = "Stop new copies and cancel copies still pending?"
			}
			confirmed, err := confirmAdventure(terminal, terminal.GetKey, "Renegade mailbox copies", message, false)
			if err != nil {
				return err
			}
			if confirmed {
				if _, err := client.SetMailCopies(ctx, scope, enabled); err != nil {
					return err
				}
			}
		default:
			message, err := client.ReadMail(ctx, scope, inbox.Notices[selected].Number)
			if err != nil {
				return err
			}
			if err := readMessage(terminal, message, sound); err != nil {
				return err
			}
		}
	}
}

func readMessage(terminal *door.Session, mail world.MailNotice, sound *doorsound.Player) error {
	copy := "In-game only"
	switch mail.CopyState {
	case world.CopyPending:
		copy = "BBS copy pending"
	case world.CopyDelivered:
		copy = "BBS copy delivered"
	}
	document := screen.Document{Title: terminalText(mail.Subject), Lines: []screen.DocumentLine{
		{{Text: "From " + terminalText(mail.Sender)}},
		{{Text: mail.ReceivedAt.Format("2006-01-02 15:04 UTC") + " / " + copy}}, nil,
	}}
	if mail.Format == "markdown-lite-v1" {
		if body, err := screen.MarkdownDocument("# Message\n\n"+terminalText(mail.Body), screen.DocumentStyle{}); err == nil && len(body.Lines) > 0 {
			document.Lines = append(document.Lines, body.Lines...)
		}
	}
	if len(document.Lines) == 3 {
		for _, line := range strings.Split(mail.Body, "\n") {
			document.Lines = append(document.Lines, screen.DocumentLine{{Text: terminalText(line)}})
		}
	}
	onVisible := func() {
		if mail.FirstRead {
			sound.Play("notification")
			mail.FirstRead = false
		}
	}
	if err := showAdventureLetter(terminal, document, onVisible); !errors.Is(err, screen.ErrUnavailable) {
		return err
	}
	pager := screen.NewDocumentPager(document)
	return screen.WithKitty(terminal, func(_ *screen.KittyScreen) error {
		for {
			profile := terminal.TerminalProfile()
			width := max(2, profile.Cols-1)
			page := pager.Page(width, max(1, profile.Rows-4))
			var output strings.Builder
			fmt.Fprintf(&output, "\x1b[2J\x1b[H\x1b[1m%s\x1b[0m\r\n\r\n", clip(page.Title, width))
			for _, line := range page.Lines {
				output.WriteString(line.String() + "\r\n")
			}
			fmt.Fprintf(&output, "\x1b[%d;1H%s", profile.Rows, clip("Arrows or PgUp/PgDn scroll. Enter or Esc closes.", width))
			if _, err := terminal.Write([]byte(output.String())); err != nil {
				return err
			}
			if err := terminal.Flush(); err != nil {
				return err
			}
			onVisible()
			key, err := terminal.GetKey()
			if err != nil || pager.Navigate(key) {
				return err
			}
		}
	})
}
