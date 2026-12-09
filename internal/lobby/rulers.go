package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// A graphics-only door can supply its own interactive screens regardless of
// the host's preference for scrolling text menus.
type menuPort struct{ *door.Session }

func (p menuPort) ScreenProfile() door.ScreenProfile { return p.TerminalProfile() }

func terminalText(value string) string {
	value, _ = encoding.ReplaceUnsupported(charmap.CodePage437.NewEncoder()).String(value)
	return value
}

func runRulerMenu(ctx context.Context, session *door.Session, client *world.Client, worldID string) error {
	if session.Ctx.BoardID == "" || session.Ctx.PlayerID < 1 {
		return notice(session, "The board must identify your account before you can choose a ruler.")
	}
	owner := world.OwnerRef{WorldID: worldID, OwnerID: world.BBSOwnerID(session.Ctx.BoardID, session.Ctx.PlayerID)}
	query := world.RulerQuery{OwnerRef: owner, Limit: 8}
	var previous []string
	var message string
	for {
		page, err := client.ListRulers(ctx, query)
		if err != nil {
			return err
		}
		items := make([]screen.Item, 0, len(page.Rulers)+4)
		for i, ruler := range page.Rulers {
			label := terminalText(ruler.Name)
			if ruler.Occupied {
				label += " (active controller)"
			}
			items = append(items, screen.Item{Key: byte('1' + i), Label: label})
		}
		if page.Next != "" {
			items = append(items, screen.Item{Key: 'N', Label: "Next rulers"})
		}
		if len(previous) > 0 {
			items = append(items, screen.Item{Key: 'P', Label: "Previous rulers"})
		}
		items = append(items, screen.Item{Key: 'C', Label: "Create ruler"}, screen.Item{Key: 'B', Label: "Back"})
		selected, err := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
			Title: "Your rulers", Info: []string{message}, Items: items, Default: 0, Theme: screen.Amber,
		})
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		message = ""
		switch items[selected].Key {
		case 'N':
			previous = append(previous, query.After)
			query.After = page.Next
		case 'P':
			query.After = previous[len(previous)-1]
			previous = previous[:len(previous)-1]
		case 'C':
			name, err := askRulerName(session)
			if err != nil {
				return err
			}
			if name == "" {
				continue
			}
			ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: rand.Text(), Name: name})
			if err != nil {
				var remote *world.RemoteError
				if !errors.As(err, &remote) {
					return err
				}
				message = terminalText(remote.Message)
				continue
			}
			if err := openRuler(ctx, session, client, owner, ruler); err != nil {
				return err
			}
		default:
			ruler := page.Rulers[selected]
			if ruler.Occupied {
				replace, err := screen.Confirm(menuPort{session}, session.GetKey,
					"Take control?", "End the other controller session for this ruler?", false)
				if err != nil {
					return err
				}
				if !replace {
					continue
				}
			}
			if err := openRuler(ctx, session, client, owner, ruler); err != nil {
				return err
			}
		}
	}
}

func askRulerName(session *door.Session) (string, error) {
	var name []byte
	err := screen.WithKitty(session, func(*screen.KittyScreen) error {
		for {
			p := session.TerminalProfile()
			prompt := "Ruler name: " + string(name)
			session.Print("\x1b[2J\x1b[H" + clip(prompt, p.Cols-1) + "\r\nEnter saves. Escape cancels. ")
			key, err := session.GetKey()
			if err != nil {
				return err
			}
			switch key {
			case door.KeyEsc:
				name = nil
				return nil
			case door.KeyEnter:
				return nil
			case door.KeyBackspace:
				if len(name) > 0 {
					name = name[:len(name)-1]
				}
			default:
				if key >= 32 && key < 127 && len(name) < 48 {
					name = append(name, byte(key))
				}
			}
		}
	})
	return strings.TrimSpace(string(name)), err
}

func openRuler(ctx context.Context, terminal *door.Session, client *world.Client, owner world.OwnerRef, ruler world.Ruler) error {
	entry, err := prepareMailEntry(ctx, terminal, client, owner)
	if err != nil || entry == nil {
		return err
	}
	scope, err := client.StartSession(ctx, world.RulerRef{
		WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID, MailEntry: entry,
	})
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = client.EndSession(closeCtx, scope)
	}()
	snapshot, err := client.Snapshot(ctx, scope)
	if err != nil {
		return err
	}
	for {
		selected, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: terminalText(ruler.Name), Subtitle: "Board day " + snapshot.BoardDay,
			Info: []string{fmt.Sprintf("Movement remaining: %d", snapshot.RemainingMovement)}, Theme: screen.Amber,
			Items: []screen.Item{{Key: 'M', Label: "Messages"}, {Key: 'B', Label: "Back to your rulers"}},
		})
		if err != nil || selected != 0 {
			return err
		}
		if err := runMessages(ctx, terminal, client, scope); err != nil {
			return err
		}
	}
}
