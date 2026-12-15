// Package lobby presents the game's first connection to its installed world.
package lobby

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pridkett/bbs-common/cells"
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

	sound := doorsound.ForSession(session)
	doorsound.SetCurrent(sound)
	defer doorsound.SetCurrent(nil)
	for ctx.Err() == nil {
		var play bool
		err = screen.WithKitty(session, func(ks *screen.KittyScreen) (err error) {
			canvas := newFounderCanvas(ks)
			if operatorAllowed(session.Ctx) {
				canvas.tiles = &menuTiles{session: session}
				defer func() { err = errors.Join(err, canvas.tiles.clear(session)) }()
			}
			defer func() { err = errors.Join(err, canvas.Close()) }()
			for ctx.Err() == nil {
				available := discoverRealms(ctx, realms, legacy)
				var subtitle, cover string
				if len(available) == 1 {
					realm := available[0]
					subtitle, cover = realm.Name, realm.cover
					if legacy != nil && subtitle == "" {
						subtitle = "Connected world  " + realm.ID
					}
					if strings.EqualFold(subtitle, "The Realms") {
						subtitle = ""
					}
					base, closeClient := realm.connection(legacy)
					ready := realmReady(ctx, base, realm.ID)
					closeClient()
					if !ready {
						if ctx.Err() != nil {
							return nil
						}
						return errRealmUnavailable
					}
				}
				sound.Scene("title")
				action, err := show(ctx, canvas, session, subtitle, cover)
				if err != nil || action == 0 {
					return err
				}
				if action != 'A' {
					play = true
					return nil
				}
				if err := visitRealms(ctx, menuDisplay{session, canvas}, realms, legacy, action, sound); err != nil {
					return err
				}
			}
			return nil
		})
		if errors.Is(err, errRealmUnavailable) {
			return notice(session, workerUnavailable)
		}
		if err != nil || !play {
			break
		}
		err = visitRealms(ctx, menuDisplay{Session: session}, realms, legacy, 'P', sound)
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

func visitRealms(ctx context.Context, display menuDisplay, realms []Realm, legacy *world.Client, action door.Key, sound *doorsound.Player) error {
	available := discoverRealms(ctx, realms, legacy)
	if len(available) > 1 {
		return browseRealms(ctx, display, realms, legacy, available, action, sound)
	}
	return enterRealm(ctx, display, available[0], legacy, action, false, sound)
}

func realmReady(ctx context.Context, client *world.Client, realmID string) bool {
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	status, err := client.Status(checkCtx, realmID)
	return err == nil && status.WorldID == realmID
}

func enterRealm(ctx context.Context, session menuDisplay, realm Realm, legacy *world.Client,
	action door.Key, canSwitch bool, sound *doorsound.Player,
) error {
	base, closeClient := realm.connection(legacy)
	defer closeClient()
	client := realm.scopedClient(base)
	if canSwitch && !realmReady(ctx, client, realm.ID) {
		return errRealmUnavailable
	}
	if action == 'A' {
		return runAdministration(ctx, session, base, client, realm, canSwitch)
	}
	return runRulerMenu(ctx, session.Session, client, realm.ID, realm.Name, canSwitch, sound)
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
