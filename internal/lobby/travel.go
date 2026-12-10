package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/world"
)

func runTravel(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	var notice string
	var cursor overlandCursor
	for {
		view, err := client.Travel(ctx, scope)
		if err != nil {
			return err
		}
		info := []string{fmt.Sprintf("%d movement left. Steps cost up to %d movement.",
			view.Remaining, view.Rules.UnitsPerHex)}
		if notice != "" {
			info = append(info, notice)
		}
		if view.Location.Interior != "" {
			info = append(info, partyLocationLabel(view.Location)+".")
		} else if view.ThresholdCost == 1 {
			info = append(info, "Choose Westgate Pump House from the ruler menu to enter here for one movement.")
		}
		var items []screen.Item
		for i, near := range view.Neighbors {
			detail := fmt.Sprintf("%d movement · %s", overlandNeighborCost(view, i), near.Terrain)
			items = append(items, screen.Item{Key: byte('1' + i), Label: near.Name, Detail: detail})
		}
		items = append(items, screen.Item{Key: 'V', Label: "View surveyed terrain"})
		if view.Location.Interior == "" {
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
			switch view.Location.Hex.At {
			case frontier.Market:
				items = append(items, screen.Item{Key: 'M', Label: "Market and shipping routes"})
			case frontier.Temple:
				items = append(items, screen.Item{Key: 'Y', Label: "Visit Lantern Abbey"})
			}
			recruitment, err := client.Recruitment(ctx, scope)
			if err != nil {
				return err
			}
			if offer := recruitment.Offer; offer != nil && offer.Source == "wilderness" {
				items = append(items, screen.Item{Key: 'H', Label: "Speak to " + terminalText(offer.Hero.Name), Detail: "A wandering adventurer"})
			}
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back to your ruler"})
		menu := screen.Menu{
			Title: "Westgate overland map", Subtitle: view.Location.Hex.Name,
			Info: info, Items: items, Theme: screen.Amber,
		}
		selected, err := chooseOverland(ctx, terminal, client, scope, view, menu, notice, &cursor)
		if errors.Is(err, screen.ErrUnavailable) {
			selected, err = screen.Choose(menuPort{terminal}, terminal.GetKey, menu)
		}
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		switch items[selected].Key {
		case 'I':
			if err := inspectLocalSettlement(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'M':
			if err := manageRoutes(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'Y':
			if err := visitTemple(ctx, terminal, client, scope, world.LanternAbbey); err != nil {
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
		receipt, err := client.MoveOverland(ctx, world.TravelMove{
			Scope: scope, CommandID: rand.Text(), Revision: view.Location.Revision, To: view.Neighbors[selected].At,
		})
		if err != nil {
			var refusal *world.RemoteError
			if !errors.As(err, &refusal) {
				return err
			}
			notice = terminalText(refusal.Message)
			continue
		}
		cursor.focus(receipt.View.Location.Hex.At)
		notice = ""
		if receipt.View.Settlement != nil {
			notice = settlementArrival(*receipt.View.Settlement)
		}
	}
}
