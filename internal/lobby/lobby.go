// Package lobby presents the game's first connection to its installed world.
package lobby

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
)

const kittyRequired = "The Realms requires Kitty graphics. Enable graphics on a compatible terminal and try again."
const workerUnavailable = "The Realms world is unavailable. Ask your sysop to check the world worker."

var errReturnToBBS = errors.New("caller returned to the BBS")

// Run checks the caller's terminal before connecting to the worker.
func Run(ctx context.Context, session *door.Session, client *world.Client, worldID string) error {
	supported, err := session.ProbeKitty()
	if err != nil {
		return normalExit(ctx, err)
	}
	if !supported || !screen.KittyAvailable(session) {
		return notice(session, kittyRequired)
	}

	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	status, err := client.Status(checkCtx, worldID)
	cancel()
	if ctx.Err() != nil {
		return nil
	}
	if err != nil || status.WorldID != worldID {
		return notice(session, workerUnavailable)
	}
	sound := doorsound.New(session)
	for ctx.Err() == nil {
		var action door.Key
		err = screen.WithKitty(session, func(terminal *screen.KittyScreen) error {
			var err error
			action, err = show(ctx, terminal, session, status.WorldID)
			return err
		})
		if err != nil || action == 0 {
			break
		}
		switch action {
		case 'P':
			err = runRulerMenu(ctx, session, client, worldID, sound)
		case 'A':
			err = runAdministration(ctx, session, client, worldID)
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

func clip(text string, width int) string { return text[:min(len(text), max(0, width))] }
func center(cols, width int) int         { return (cols-width)/2 + 1 }
