package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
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

func runRulerMenu(ctx context.Context, session *door.Session, client *world.Client, worldID, realmName string, canSwitch bool, sound *doorsound.Player) error {
	if session.Ctx.BoardID == "" || session.Ctx.PlayerID < 1 {
		return notice(session, "The board must identify your account before you can choose a ruler.")
	}
	owner := world.OwnerRef{WorldID: worldID, OwnerID: world.BBSOwnerID(session.Ctx.BoardID, session.Ctx.PlayerID)}
	query := world.RulerQuery{OwnerRef: owner, Limit: 8, IncludePreview: true}
	var previous []string
	var message string
	for {
		page, err := client.ListRulers(ctx, query)
		if err != nil {
			return err
		}
		items := make([]screen.Item, 0, len(page.Rulers)+5)
		for i, ruler := range page.Rulers {
			label := ruler.Name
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
		operator := operatorAllowed(session.Ctx)
		items = append(items, screen.Item{Key: 'C', Label: "Create ruler"})
		if canSwitch {
			items = append(items, screen.Item{Key: 'B', Label: "Choose another realm"})
		} else if operator {
			items = append(items, screen.Item{Key: 'B', Label: "Back to title"})
		}
		items = append(items, screen.Item{Key: 'Q', Label: "Return to BBS"})
		selected, err := chooseRulerPage(session, page.Rulers, items, len(previous)+1, message, realmName)
		if err != nil {
			return err
		}
		if selected < 0 {
			if canSwitch || operator {
				return nil
			}
			return errReturnToBBS
		}
		message = ""
		switch items[selected].Key {
		case 'N':
			previous = append(previous, query.After)
			query.After = page.Next
		case 'P':
			query.After = previous[len(previous)-1]
			previous = previous[:len(previous)-1]
		case 'B':
			return nil
		case 'Q':
			return errReturnToBBS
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
				message = remote.Message
				continue
			}
			if err := openRuler(ctx, session, client, owner, ruler, sound); err != nil {
				return err
			}
		default:
			ruler := page.Rulers[selected]
			if ruler.Occupied {
				replace, err := confirmAdventure(session, session.GetKey,
					"Take control?", "End the other controller session for this ruler?", false)
				if err != nil {
					return err
				}
				if !replace {
					continue
				}
			}
			if err := openRuler(ctx, session, client, owner, ruler, sound); err != nil {
				return err
			}
		}
	}
}

func askRulerName(session *door.Session) (string, error) {
	name, saved, err := editField(session, "Ruler name:", nil, 48)
	if err != nil || !saved {
		return "", err
	}
	return name, nil
}

func openRuler(ctx context.Context, terminal *door.Session, client *world.Client, owner world.OwnerRef, ruler world.Ruler, sound *doorsound.Player) error {
	entry, err := prepareMailEntry(ctx, terminal, client, owner)
	if err != nil || entry == nil {
		return err
	}
	scope, err := client.StartSession(ctx, world.RulerRef{
		WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID, MailEntry: entry, PresenceLease: true,
	})
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = client.EndSession(closeCtx, scope)
	}()
	presence, cancelPresence := context.WithCancel(ctx)
	defer cancelPresence()
	go keepRulerPresent(presence, client, scope)
	return rulerWorld(ctx, terminal, client, scope, ruler, sound)
}

func keepRulerPresent(ctx context.Context, client *world.Client, scope world.Scope) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = client.Snapshot(ctx, scope)
		}
	}
}
