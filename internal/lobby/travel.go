package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func runTravel(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, sound *doorsound.Player) error {
	if err := client.SaveSessionView(ctx, world.SessionCheckpoint{Scope: scope, View: world.ViewOverland}); err != nil {
		return err
	}
	view, err := client.Travel(ctx, scope)
	if err != nil {
		return err
	}
	var notice string
	if view.Location.Interior == expedition.AmbushSite {
		if notice, err = resumeAmbushOnMap(ctx, terminal, client, scope, sound); err != nil {
			return err
		}
	}
	var cursor overlandCursor
	refreshSignatureSites(ctx, client, scope)

	// A run of ordinary steps shares a display. Leave it before opening a
	// settlement, encounter, or other screen with its own input and art.
	var action byte
	var receipt world.TravelReceipt
	walk := func(display *overlandDisplay) error {
		for {
			doorsound.Scene("travel")
			view, err = client.Travel(ctx, scope)
			if err != nil {
				return err
			}
			menu, err := travelMenu(ctx, client, scope, view, notice)
			if err != nil {
				return err
			}
			var selected int
			if display != nil {
				selected, err = display.choose(ctx, terminal, client, scope, view, menu, notice, &cursor)
			} else {
				selected, err = screen.Choose(menuPort{terminal}, terminal.GetKey, menu)
			}
			if err != nil {
				return err
			}
			if selected < 0 {
				action = 'B'
				return nil
			}
			action = menu.Items[selected].Key
			if selected >= len(view.Neighbors) {
				return nil
			}
			receipt, err = client.MoveOverland(ctx, world.TravelMove{
				Scope: scope, CommandID: rand.Text(), Revision: view.Location.Revision, To: view.Neighbors[selected].At,
			})
			doorsound.Result(err, "march")
			if err != nil {
				var refusal *world.RemoteError
				if !errors.As(err, &refusal) {
					return err
				}
				notice = refusal.Message
				continue
			}
			cursor.partyMoved(receipt.View.Location.Hex.At)
			notice = ""

			if display == nil || receipt.Ambush != nil || (receipt.FirstVisit && len(overlandSites(receipt.View.Location.Hex.At)) > 0) {
				return nil
			}
			if receipt.View.Settlement != nil {
				notice = settlementArrival(*receipt.View.Settlement)
			}
		}
	}
	for {
		err = withOverlandDisplay(terminal, walk)
		if errors.Is(err, screen.ErrUnavailable) {
			err = walk(nil)
		}
		if err != nil {
			return err
		}
		if action == 'B' {
			return client.SaveSessionView(ctx, world.SessionCheckpoint{Scope: scope, View: world.ViewRuler})
		}
		switch action {
		case 'A':
			if view.Location.Interior == expedition.AmbushSite {
				notice, err = resumeAmbushOnMap(ctx, terminal, client, scope, sound)
			} else {
				notice, err = overlandActionResult(investigateOverland(ctx, terminal, client, scope, overlandSites(view.Location.Hex.At), sound))
			}
			if err != nil {
				return err
			}
			cursor.focused, cursor.drag = false, nil
			continue
		case 'I':
			if err := inspectLocalSettlement(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'M':
			if err := visitMarket(ctx, terminal, client, scope, view.Location.Hex.At); err != nil {
				return err
			}
			continue
		case 'R':
			if err := manageRoutes(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'Y':
			if err := visitTemple(ctx, terminal, client, scope, world.LocalTemple); err != nil {
				return err
			}
			continue
		case 'H':
			if err := runRecruitment(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'V':
			survey, err := client.SurveyFrontier(ctx, scope)
			if err != nil {
				return err
			}
			if err := showSurvey(terminal, survey.Known, view.Location.Hex.At, view.Location.Hex.Name); err != nil {
				return err
			}
			continue
		}
		if receipt.Ambush != nil {
			if err := showRoadsideAmbush(terminal); err != nil {
				return err
			}
			if notice, err = resumeAmbushOnMap(ctx, terminal, client, scope, sound); err != nil {
				return err
			}
			cursor.focused, cursor.drag = false, nil
			continue
		}
		if receipt.View.Settlement != nil {
			notice = settlementArrival(*receipt.View.Settlement)
		}
		if sites := overlandSites(receipt.View.Location.Hex.At); receipt.FirstVisit && len(sites) > 0 {
			investigate, err := announceEncounter(terminal, sites)
			if err != nil {
				return err
			}
			if investigate {
				notice, err = overlandActionResult(investigateOverland(ctx, terminal, client, scope, sites, sound))
				if err != nil {
					return err
				}
				cursor.focused, cursor.drag = false, nil
			}
		}
	}
}

func travelMenu(ctx context.Context, client *world.Client, scope world.Scope, view world.TravelView, notice string) (screen.Menu, error) {
	info := []string{fmt.Sprintf("%d movement left. Steps cost up to %d movement.",
		view.Remaining, view.Rules.UnitsPerHex)}
	if notice != "" {
		info = append(info, notice)
	}
	sites := overlandSites(view.Location.Hex.At)
	if view.Location.Interior != "" {
		info = append(info, partyLocationLabel(view.Location)+".")
	} else if view.ThresholdCost == 1 {
		info = append(info, "Investigate Westgate Pump House here for one movement.")
	}
	var items []screen.Item
	for i, near := range view.Neighbors {
		detail := fmt.Sprintf("%d movement · %s", overlandNeighborCost(view, i), near.Terrain)
		items = append(items, screen.Item{Key: neighborKey(view, i), Label: near.Name, Detail: detail})
	}
	items = append(items, screen.Item{Key: 'V', Label: "View surveyed terrain"})
	if view.Location.Interior == expedition.AmbushSite {
		items = append(items, screen.Item{Key: 'A', Label: "Resume ambush"})
	}
	if view.Location.Interior == "" {
		if len(sites) > 0 {
			items = append(items, screen.Item{Key: 'A', Label: "Investigate here"})
		}
		if view.PublicTemple != "" {
			items = append(items, screen.Item{Key: 'Y', Label: "Visit temple", Detail: "Treatment and recovery"})
		}
		if view.Settlement != nil {
			status := settlementTitle(*view.Settlement)
			label := "Inspect settlement"
			info = append(info, status)
			if unclaimedTownSite(*view.Settlement) {
				label = "Founding guide"
				info = append(info, "Unclaimed land · no town services")
				if controlsHomeSeat(view) {
					info = append(info, foundingSiteHint)
				}
			}
			items = append(items, screen.Item{Key: 'I', Label: label, Detail: status})
		}
		if _, market := world.NeutralMarketAt(view.Location.Hex.At); market {
			items = append(items, screen.Item{Key: 'M', Label: "Visit " + view.Location.Hex.Name, Detail: "Buy and sell grain, timber and stone"},
				screen.Item{Key: 'R', Label: "Routes and caravans", Detail: "Your wagons, markets and road troubles"})
		}
		recruitment, err := client.Recruitment(ctx, scope)
		if err != nil {
			return screen.Menu{}, err
		}
		if offer := recruitment.Offer; offer != nil && offer.Source == "wilderness" {
			items = append(items, screen.Item{Key: 'H', Label: "Speak to " + offer.Hero.Name, Detail: "A wandering adventurer"})
		}
	}
	items = append(items, screen.Item{Key: 'B', Label: "Back to your ruler"})
	return screen.Menu{
		Title: "Westgate overland map", Subtitle: view.Location.Hex.Name,
		Info: info, Items: items, Theme: screen.Amber,
	}, nil
}

func overlandSites(at travel.Hex) []expedition.SignatureSite {
	var result []expedition.SignatureSite
	switch at {
	case travel.PumpHouse:
		result = append(result, expedition.SignatureSite{ID: world.WestgateSite, Name: "Westgate Pump House",
			Objective: "Explore the flooded works and rescue the mill crew."})
	case expedition.OrchardGrounds:
		result = append(result, expedition.SignatureSite{ID: world.OrchardSite, Name: "Drowned Orchard",
			Objective: "Open the spillway and lead the pruners to safety."})
	}
	for _, site := range signatureSites() {
		if at.Q == site.Hex[0] && at.R == site.Hex[1] {
			result = append(result, site)
		}
	}
	return result
}

func investigateOverland(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope,
	sites []expedition.SignatureSite, sound *doorsound.Player) error {
	if len(sites) == 0 {
		return nil
	}
	site := sites[0]
	if len(sites) > 1 {
		items := make([]screen.Item, 0, len(sites)+1)
		for i, option := range sites {
			items = append(items, screen.Item{Key: byte('1' + i), Label: option.Name, Detail: option.Objective})
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		chosen, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
			Title: "Investigate here", Items: items, Theme: screen.Amber,
		})
		if err != nil || chosen < 0 || chosen >= len(sites) {
			return err
		}
		site = sites[chosen]
	}
	company, err := client.Founder(ctx, scope)
	if err != nil {
		return err
	}
	switch site.ID {
	case world.WestgateSite:
		scene, err := client.Westgate(ctx, scope)
		if err != nil {
			return err
		}
		if scene.Revision == 0 {
			var entered bool
			scene, entered, err = enterWestgate(ctx, terminal, client, scope, company)
			if err != nil || !entered {
				return err
			}
		}
		return playCampaignEncounter(ctx, terminal, client, scope, scene, sound)
	case world.OrchardSite:
		return runOrchard(ctx, terminal, client, scope, company.Confirmed, sound)
	default:
		return runSignatureSite(ctx, terminal, client, scope, site, company.Confirmed, sound)
	}
}

func resumeOverlandAmbush(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, sound *doorsound.Player) error {
	scene, err := client.Signature(ctx, world.SiteScope{Scope: scope, Site: expedition.AmbushSite})
	if err != nil {
		return err
	}
	return playCampaignEncounter(ctx, terminal, client, scope, scene, sound)
}

func resumeAmbushOnMap(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, sound *doorsound.Player) (string, error) {
	if message, err := overlandActionResult(resumeOverlandAmbush(ctx, terminal, client, scope, sound)); err != nil || message != "" {
		return message, err
	}
	return "", client.SaveSessionView(ctx, world.SessionCheckpoint{Scope: scope, View: world.ViewOverland})
}

func overlandActionResult(err error) (string, error) {
	var remote *world.RemoteError
	switch {
	case errors.As(err, &remote):
		return remote.Message, nil
	case errors.Is(err, westgateui.ErrSmall):
		return "Enlarge the terminal to at least 20 columns and 9 rows.", nil
	default:
		return "", err
	}
}

// announceEncounter stops the party the first time it reaches an encounter
// site, so the site cannot hide among the map markers. It reports whether the
// player chose to investigate right away.
func announceEncounter(terminal *door.Session, sites []expedition.SignatureSite) (bool, error) {
	site := sites[0]
	info := []string{"Your party has come upon " + site.Name + ".", site.Objective}
	if site.Arrival != "" {
		info = append(info, site.Arrival)
	}
	for _, other := range sites[1:] {
		info = append(info, "Also here: "+other.Name+".")
	}
	info = append(info, "Press A on the map whenever you stand here to investigate.")
	menu := screen.Menu{
		Title: "Encounter found",
		Info:  info,
		Items: []screen.Item{{Key: 'A', Label: "Investigate now"}, {Key: 'C', Label: "Continue on the map"}},
		Theme: screen.Amber,
	}
	picture := encounterArt(site)
	chosen, err := chooseAdventureWorkspace(terminal, terminal.GetKey, menu, func(screen.Item) image.Image { return picture }, paintAmbushBriefing)
	return chosen == 0, err
}

// encounterArt prefers the site's briefing plate and falls back to its
// painted map art.
func encounterArt(site expedition.SignatureSite) image.Image {
	if picture := signatureBriefingArt(site); picture != nil {
		return picture
	}
	atlas, err := loadRegionalAtlas()
	if err != nil {
		return nil
	}
	if site.ID == world.WestgateSite {
		return atlas.terrain[overlandMillSwatch]
	}
	return atlas.terrain[overlandArchSwatch]
}
