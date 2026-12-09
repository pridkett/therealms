package lobby

import (
	"context"
	"fmt"
	"image"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/world"
)

func partyLocationLabel(location world.Location) string {
	name := adventureLabel(location.Hex.Name)
	switch location.Interior {
	case world.WestgateSite:
		return "Inside Westgate Pump House"
	case world.OrchardSite:
		return "Inside Drowned Orchard"
	case world.DuelSite:
		return "In the duel yard near " + name
	case "":
		return name
	default:
		return "In an encounter near " + name
	}
}

func settlementTitle(site world.Settlement) string {
	switch site.Kind {
	case world.SettlementFounding:
		if site.Relation == world.SettlementReserved {
			return "Reserved founding site"
		}
		return "Unclaimed founding site"
	case world.SettlementRuins:
		return "Ruined town"
	case world.SettlementOutpost:
		if site.Developing {
			return "Developing outpost"
		}
		return "Established outpost"
	}
	if site.PrimarySeat && site.Relation == world.SettlementControlled {
		return "Your home seat"
	}
	if site.Occupied {
		return "Occupied town"
	}
	switch site.Relation {
	case world.SettlementControlled:
		return "Your town"
	case world.SettlementFriendly:
		return "Friendly town"
	default:
		return "Neutral town"
	}
}

func settlementAffiliation(site world.Settlement) string {
	if site.Controller == nil {
		return ""
	}
	name := adventureLabel(site.Controller.Name)
	switch site.Relation {
	case world.SettlementControlled:
		if site.Occupied {
			return "Occupied by your ruler"
		}
		return "Controlled by your ruler"
	case world.SettlementFriendly:
		return "Pact with " + name
	default:
		return "Controlled by " + name
	}
}

func settlementNotes(site world.Settlement) []string {
	var notes []string
	if affiliation := settlementAffiliation(site); affiliation != "" {
		notes = append(notes, affiliation+".")
	}
	switch site.Kind {
	case world.SettlementFounding:
		if site.Relation == world.SettlementReserved {
			notes = append(notes, "A charter claim reserves this site while its ruler founds their company.")
		} else {
			notes = append(notes, "Open country. A ruler can choose this site during founding while it remains available.")
		}
		notes = append(notes, "There are no town services here.")
	case world.SettlementRuins:
		notes = append(notes, "The settlement has ceased to function.")
	case world.SettlementOutpost:
		notes = append(notes, "This settlement has no town facilities.")
	case world.SettlementTown:
		if len(site.Services) > 0 {
			notes = append(notes, "Town facilities · "+strings.Join(site.Services, ", "))
		}
		if site.Relation == world.SettlementNeutral {
			notes = append(notes, "Your company can travel through. Local temple, guild and chest access require a pact.")
		}
	}
	if site.Resource != "" && site.Kind != world.SettlementRuins {
		notes = append(notes, "Local resource · "+adventureLabel(site.Resource))
	}
	return notes
}

func inspectLocalSettlement(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	for {
		view, err := client.Travel(ctx, scope)
		if err != nil || view.Settlement == nil {
			return err
		}
		site := *view.Settlement
		var items []screen.Item
		if site.Temple {
			items = append(items, screen.Item{Key: 'T', Label: "Visit the temple", Detail: "Review treatment for your company here."})
		}
		if site.Guild {
			items = append(items, screen.Item{Key: 'G', Label: "Visit the guild", Detail: "Browse recruitment and instruction at this town."})
		}
		if site.Chest {
			items = append(items, screen.Item{Key: 'C', Label: "Town chest", Detail: "Review equipment stored in this town."})
		}
		if site.Relation == world.SettlementControlled {
			switch {
			case site.Kind == world.SettlementTown && site.PrimarySeat:
				items = append(items, screen.Item{Key: 'N', Label: "Town governor", Detail: "Govern your home seat and manage its stores."})
			case site.Kind == world.SettlementOutpost:
				items = append(items, screen.Item{Key: 'M', Label: "Supply and caravans", Detail: "Manage routes and supplies for your outpost."})
			}
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		picture := settlementIllustration(site)
		choice, err := chooseAdventureArt(terminal, terminal.GetKey, screen.Menu{
			Title: adventureLabel(site.Name), Subtitle: settlementTitle(site), Info: settlementNotes(site), Items: items,
			Theme: screen.Amber, Dialog: picture == nil,
		}, func(screen.Item) image.Image { return picture })
		if err != nil || choice < 0 || items[choice].Key == 'B' {
			return err
		}
		switch items[choice].Key {
		case 'T':
			err = visitTemple(ctx, terminal, client, scope, world.LocalTemple)
		case 'G':
			err = runRecruitment(ctx, terminal, client, scope)
		case 'C':
			err = runTownChest(ctx, terminal, client, scope)
		case 'N':
			err = manageTown(ctx, terminal, client, scope)
		case 'M':
			err = manageRoutes(ctx, terminal, client, scope)
		}
		if err != nil {
			return err
		}
	}
}

func settlementIllustration(site world.Settlement) image.Image {
	if site.Kind != world.SettlementTown {
		return nil
	}
	picture, _ := art.SettlementReference(site.ID, site.Resource)
	return picture
}

func settlementArrival(site world.Settlement) string {
	return fmt.Sprintf("You reached %s · %s", adventureLabel(site.Name), settlementTitle(site))
}
