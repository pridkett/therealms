package lobby

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/world"
)

const (
	potentialTownSite = "Potential town site"
	foundingSiteHint  = "Start with Settler stores in Town governor."
)

func unclaimedTownSite(site world.Settlement) bool {
	return site.Kind == world.SettlementFounding && site.Relation == world.SettlementUnclaimed
}

func controlsHomeSeat(view world.TravelView) bool {
	return view.Home != nil && view.Home.Relation == world.SettlementControlled
}

func partyLocationLabel(location world.Location) string {
	name := adventureLabel(location.Hex.Name)
	switch location.Interior {
	case world.WestgateSite:
		return "Inside Westgate Pump House"
	case world.OrchardSite:
		return "Inside Drowned Orchard"
	case expedition.AmbushSite:
		return "Ambushed near " + name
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
		return potentialTownSite
	case world.SettlementRuins:
		return "Ruined town"
	case world.SettlementOutpost:
		return "Developing outpost"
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
			notes = append(notes, "Unclaimed land. Settlers can establish an outpost here.")
		}
		notes = append(notes, "There are no town services here.")
	case world.SettlementRuins:
		notes = append(notes, "The settlement has ceased to function.")
	case world.SettlementOutpost:
		notes = append(notes, "This settlement has no town facilities.")
	case world.SettlementTown:
		if len(site.Services) > 0 {
			notes = append(notes, "Town facilities · "+strings.Join(site.Services, ", "))
		} else if !site.Chest {
			notes = append(notes, "There are no town services here.")
		}
		if site.Relation == world.SettlementNeutral && len(site.Services) > 0 {
			notes = append(notes, "Your company can travel through. Local temple, guild and chest access require a pact.")
		}
	}
	if site.Resource != "" && site.Kind != world.SettlementRuins {
		notes = append(notes, "Local resource · "+adventureLabel(site.Resource))
	}
	return notes
}

func inspectLocalSettlement(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	doorsound.Scene("settlement")
	for {
		view, err := client.Travel(ctx, scope)
		if err != nil || view.Settlement == nil {
			return err
		}
		site := *view.Settlement
		if unclaimedTownSite(site) {
			return showFoundingGuide(terminal, site, controlsHomeSeat(view))
		}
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

func showFoundingGuide(terminal *door.Session, site world.Settlement, hasHome bool) error {
	name := adventureLabel(site.Name)
	notes := []string{"Unclaimed land. There are no town services here."}
	if hasHome {
		notes = append(notes,
			"1. Fund Settler stores in Town governor and wait for the project to finish.",
			fmt.Sprintf("2. In Routes and caravans, select this site and choose Send settlers. You need a ready wagon at home, %d households, and a surveyed route.", outpost.Households),
			fmt.Sprintf("3. Keep the outpost supplied for %d development days to make it a town.", outpost.RequiredDays))
	} else {
		notes = append(notes, "To settle a first town, choose a site offered during ruler founding. A landless ruler can check resettlement in Court and reserves.")
	}
	_, _, err := founderGraphicChoice(menuDisplay{Session: terminal}, 'B', func(size image.Point, _ door.Key) (founderFrame, error) {
		return paintFoundingGuide(size, name, notes), nil
	}, nil, nil)
	if errors.Is(err, screen.ErrUnavailable) {
		_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: name, Subtitle: potentialTownSite, Info: notes, Theme: screen.Amber,
			Items: []screen.Item{{Key: 'B', Label: "Back"}},
		})
	}
	return err
}

func paintFoundingGuide(size image.Point, name string, notes []string) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	width, inset := min(size.X-p.u(32), p.u(556)), p.u(18)
	lines := wrapAdventureNotes(p, notes, width-2*inset)
	row := p.u(20)
	height := 2*inset + p.u(107) + row*len(lines)
	panel := image.Rect(0, 0, width, height).Add(image.Pt((size.X-width)/2, (size.Y-height)/2))
	p.fill(panel, founderWell)
	paintFounderPanel(p, panel)
	inside := panel.Inset(inset)
	band := func(y, height int) image.Rectangle {
		top := inside.Min.Y + p.u(y)
		return image.Rect(inside.Min.X, top, inside.Max.X, top+p.u(height))
	}
	p.write(band(0, 35), name, 27, true, founderPaper, false)
	paintOverlandSiteFlag(p, image.Pt(inside.Min.X+p.u(8), band(35, 25).Min.Y+p.u(12)), false)
	status := band(35, 25)
	status.Min.X += p.u(23)
	p.write(status, potentialTownSite, 15, true, overlandPotential, false)
	paintFounderRule(p, inside.Min.X, inside.Max.X, band(61, 1).Min.Y)
	y := band(67, 1).Min.Y
	for _, line := range lines {
		p.write(image.Rect(inside.Min.X, y, inside.Max.X, y+row), line, 15, false, founderPaper, false)
		y += row
	}
	frame := founderFrame{Image: p.NRGBA, text: append([]string{name, potentialTownSite}, notes...)}
	button := image.Rect(inside.Max.X-p.u(122), inside.Max.Y-p.u(34), inside.Max.X, inside.Max.Y)
	p.sheetButton(&frame, button, 'B', 'B', "Back")
	frame.text = append(frame.text, "[B] Back")
	return frame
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
