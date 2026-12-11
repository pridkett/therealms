package lobby

import (
	"context"
	"crypto/rand"
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func runSignatureSites(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, useCompany bool, sound *doorsound.Player) error {
	sites := refreshSignatureSites(ctx, client, scope)
	items := make([]screen.Item, 0, len(sites)+1)
	for i, site := range sites {
		items = append(items, screen.Item{Key: byte('1' + i), Label: site.Name, Detail: site.Objective})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	chosen, err := chooseAdventureArt(terminal, terminal.GetKey, screen.Menu{
		Title: "Encounter sites", Subtitle: "Choose where your company will investigate", Theme: screen.Amber, Items: items,
	}, func(item screen.Item) image.Image {
		i := int(item.Key) - '1'
		if i < 0 || i >= len(sites) {
			return nil
		}
		return signatureBriefingArt(sites[i].ID)
	})
	if err != nil || chosen < 0 || chosen >= len(sites) {
		return err
	}
	return runSignatureSite(ctx, terminal, client, scope, sites[chosen], useCompany, sound)
}

func runSignatureSite(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope,
	site expedition.SignatureSite, useCompany bool, sound *doorsound.Player) error {
	scene, err := client.Signature(ctx, world.SiteScope{Scope: scope, Site: site.ID})
	if err != nil {
		return err
	}
	if scene.Revision > 0 && scene.Result == nil {
		return playCampaignEncounter(ctx, terminal, client, scope, scene, sound)
	}
	items := []screen.Item{{Key: 'N', Label: site.Routes[0]}, {Key: 'S', Label: site.Routes[1]}}
	if scene.Result != nil {
		items = append(items, screen.Item{Key: 'R', Label: "Previous report"})
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back"})
	chosen, err := chooseAdventureArt(terminal, terminal.GetKey, screen.Menu{
		Title: site.Name, Info: []string{site.Objective, site.Arrival}, Theme: screen.Amber, Items: items,
	}, func(screen.Item) image.Image { return signatureBriefingArt(site.ID) })
	if err != nil || chosen < 0 || items[chosen].Key == 'B' {
		return err
	}
	if items[chosen].Key == 'R' {
		return playCampaignEncounter(ctx, terminal, client, scope, scene, sound)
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
	return playCampaignEncounter(ctx, terminal, client, scope, entry.Scene, sound)
}
