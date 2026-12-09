package lobby

import (
	"context"
	"crypto/rand"
	"errors"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func runOrchard(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, useCompany bool, sound *doorsound.Player) error {
	scene, err := client.Orchard(ctx, scope)
	if err != nil {
		return err
	}
	if scene.Revision > 0 && scene.Result == nil {
		return westgateui.Play(ctx, terminal, client, scope, scene, sound)
	}
	items := []screen.Item{
		{Key: 'K', Label: "Keeper's footbridge", Detail: "Show Keeper Halwen the marks left by the flood."},
		{Key: 'S', Label: "Maintenance stair", Detail: "Clear the lower crossing and approach the spillway."},
		{Key: 'B', Label: "Back"},
	}
	if scene.Result != nil {
		items = append([]screen.Item{{Key: 'R', Label: "Previous expedition report"}}, items...)
	}
	chosen, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Drowned Orchard", Subtitle: "Follow the path from the river bend",
		Info:  []string{"Reach the spillway and guide both pruners to higher ground."},
		Items: items, Theme: screen.Amber,
	})
	if err != nil || chosen < 0 || items[chosen].Key == 'B' {
		return err
	}
	if items[chosen].Key == 'R' {
		return westgateui.Play(ctx, terminal, client, scope, scene, sound)
	}
	approach := expedition.ApproachOrchardUpper
	if items[chosen].Key == 'S' {
		approach = expedition.ApproachOrchardLower
	}
	entry, err := client.StartOrchard(ctx, world.WestgateStart{
		Scope: scope, CommandID: rand.Text(), UseCompany: useCompany, Approach: approach,
	})
	if err != nil {
		return err
	}
	picture, err := art.OrchardAssets.ReadFile("tiles/drowned-orchard/arrival.png")
	if err != nil {
		return err
	}
	intro := screen.Splash{PNG: picture, Caption: terminalText(entry.Scene.Title), Theme: screen.Amber}
	if err := intro.Show(menuPort{terminal}, terminal.GetKey); err != nil && !errors.Is(err, screen.ErrUnavailable) {
		return err
	}
	return westgateui.Play(ctx, terminal, client, scope, entry.Scene, sound)
}
