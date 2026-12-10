// Package lobby presents the game's first connection to its installed world.
package lobby

import (
	"context"
	"errors"
	"fmt"
	"github.com/pridkett/bbs-common/cells"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
)

const kittyRequired = "The Realms requires Kitty graphics. Enable graphics on a compatible terminal and try again."
const workerUnavailable = "The Realms world is unavailable. Ask your sysop to check the world worker."

var errReturnToBBS = errors.New("caller returned to the BBS")

// Run opens a standalone or legacy host's single configured worker.
func Run(ctx context.Context, session *door.Session, client *world.Client, worldID string) error {
	return runLobby(ctx, session, []Realm{{ID: worldID}}, client)
}

// RunRealms opens the campaign list supplied by the trusted BBS launcher.
func RunRealms(ctx context.Context, session *door.Session, realms []Realm) error {
	return runLobby(ctx, session, realms, nil)
}

func runLobby(ctx context.Context, session *door.Session, realms []Realm, legacy *world.Client) error {
	supported, err := session.ProbeKitty()
	if err != nil {
		return normalExit(ctx, err)
	}
	if !supported || !screen.KittyAvailable(session) {
		return notice(session, kittyRequired)
	}
	if len(realms) == 0 {
		return notice(session, "No realms are available for your account.")
	}

	var subtitle string
	client := legacy
	var realm Realm
	if len(realms) == 1 {
		realm = realms[0]
		if !strings.EqualFold(realm.Name, "The Realms") {
			subtitle = realm.Name
		}
		if client == nil {
			client = world.NewClient(realm.Socket)
			defer client.Close()
		} else {
			subtitle = "Connected world  " + realm.ID
		}
		if !realmReady(ctx, client, realm.ID) {
			if ctx.Err() != nil {
				return nil
			}
			return notice(session, workerUnavailable)
		}
	}

	sound := doorsound.New(session)
	for ctx.Err() == nil {
		var action door.Key
		err = screen.WithKitty(session, func(terminal *screen.KittyScreen) error {
			var err error
			action, err = show(ctx, terminal, session, subtitle)
			return err
		})
		if err != nil || action == 0 {
			break
		}
		if len(realms) > 1 {
			err = browseRealms(ctx, session, realms, action, sound)
		} else {
			err = enterRealm(ctx, session, client, realm.ID, realm.Name, action, false, sound)
		}
		if err != nil {
			break
		}
	}
	if errors.Is(err, errReturnToBBS) {
		return nil
	}
	if errors.Is(err, screen.ErrUnavailable) {
		return notice(session, kittyRequired)
	}
	return normalExit(ctx, err)
}

func realmReady(ctx context.Context, client *world.Client, realmID string) bool {
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	status, err := client.Status(checkCtx, realmID)
	return err == nil && status.WorldID == realmID
}

func enterRealm(ctx context.Context, session *door.Session, client *world.Client, realmID, realmName string,
	action door.Key, canSwitch bool, sound *doorsound.Player,
) error {
	if action == 'A' {
		return runAdministration(ctx, session, client, realmID, realmName, canSwitch)
	}
	return runRulerMenu(ctx, session, client, realmID, realmName, canSwitch, sound)
}

func notice(session *door.Session, message string) error {
	if _, err := fmt.Fprintf(session, "\r\n%s\r\n", message); err != nil {
		return err
	}
	return session.Flush()
}

func normalExit(ctx context.Context, err error) error {
	if ctx.Err() != nil || errors.Is(err, door.ErrHangup) || errors.Is(err, door.ErrTimeUp) {
		return nil
	}
	return err
}

func clip(text string, width int) string { return cells.Truncate(text, width, "") }
func center(cols, width int) int         { return (cols-width)/2 + 1 }
