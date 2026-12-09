package lobby

import (
	"context"
	"crypto/rand"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func runSignatureSites(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, useCompany bool, sound *doorsound.Player) error {
	sites := expedition.SignatureSites()
	items := make([]screen.Item, 0, len(sites)+1)
	for i, site := range sites {
		items = append(items, screen.Item{Key: byte('1' + i), Label: site.Name})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	chosen, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Encounter sites", Theme: screen.Amber, Items: items,
	})
	if err != nil || chosen < 0 || chosen >= len(sites) {
		return err
	}
	site := sites[chosen]
	scene, err := client.Signature(ctx, world.SiteScope{Scope: scope, Site: site.ID})
	if err != nil {
		return err
	}
	if scene.Revision > 0 && scene.Result == nil {
		return westgateui.Play(ctx, terminal, client, scope, scene, sound)
	}
	items = []screen.Item{{Key: 'N', Label: site.Routes[0]}, {Key: 'S', Label: site.Routes[1]}}
	if scene.Result != nil {
		items = append(items, screen.Item{Key: 'R', Label: "Previous report"})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	chosen, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: site.Name, Info: []string{site.Objective}, Theme: screen.Amber, Items: items,
	})
	if err != nil || chosen < 0 || items[chosen].Key == 'B' {
		return err
	}
	if items[chosen].Key == 'R' {
		return westgateui.Play(ctx, terminal, client, scope, scene, sound)
	}
	approach := expedition.SignatureNorth
	if items[chosen].Key == 'S' {
		approach = expedition.SignatureSouth
	}
	entry, err := client.StartSignature(ctx, world.WestgateStart{
		Scope: scope, Site: site.ID, CommandID: rand.Text(), UseCompany: useCompany, Approach: approach,
	})
	if err != nil {
		return err
	}
	return westgateui.Play(ctx, terminal, client, scope, entry.Scene, sound)
}
