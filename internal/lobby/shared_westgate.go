package lobby

import (
	"context"
	"errors"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

var errPollSharedEntry = errors.New("check whether the leader crossed the threshold")

func waitForWestgateLeader(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, group world.RendezvousState) (world.WestgateScene, bool, error) {
	for group.Leader != "" {
		scene, err := client.Westgate(ctx, scope)
		if err != nil || scene.Revision > 0 {
			return scene, err == nil, err
		}
		_, err = screen.Choose(menuPort{terminal}, func() (door.Key, error) {
			key, ready, err := terminal.KeyWithin(time.Second)
			if err == nil && !ready {
				return 0, errPollSharedEntry
			}
			return key, err
		}, screen.Menu{
			Title: "Westgate Pump House", Subtitle: "Waiting for " + terminalText(group.LeaderName) + " to enter",
			Items: []screen.Item{{Key: 'B', Label: "Back"}}, Default: 0, Theme: screen.Amber,
		})
		if !errors.Is(err, errPollSharedEntry) {
			return world.WestgateScene{}, false, err
		}
		group, err = client.Rendezvous(ctx, scope)
		if err != nil {
			return world.WestgateScene{}, false, err
		}
	}
	scene, err := client.Westgate(ctx, scope)
	return scene, err == nil && scene.Revision > 0, err
}
