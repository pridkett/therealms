package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func rulerWorld(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, ruler world.Ruler, sound *doorsound.Player) error {
	var notice string
	setupShown := false
	for {
		company, err := client.Founder(ctx, scope)
		if err != nil {
			return err
		}
		if !setupShown && !company.Confirmed {
			setupShown = true
			if err := runFounder(ctx, terminal, client, scope, company); err != nil {
				return err
			}
			continue
		}
		scene, err := client.Westgate(ctx, scope)
		if err != nil {
			return err
		}
		label := "Westgate Pump House"
		switch {
		case scene.Result != nil:
			label = "Westgate expedition report"
		case scene.Revision > 0:
			label = "Resume Westgate Pump House"
		}
		info := []string{fmt.Sprintf("Movement remaining: %d", scene.Remaining)}
		if notice != "" {
			info = append(info, notice)
		}
		partyLabel := "Party"
		if !company.Confirmed {
			partyLabel = "Continue founding"
		}
		items := []screen.Item{
			{Key: 'W', Label: label},
			{Key: 'E', Label: "Drowned Orchard"},
			{Key: 'K', Label: "Encounter sites"},
			{Key: 'T', Label: "Overland map"},
			{Key: 'O', Label: "Mission board"},
			{Key: 'R', Label: "Camp"},
			{Key: 'C', Label: "Westgate records"},
			{Key: 'M', Label: "Messages"},
			{Key: 'U', Label: "Contacts"},
			{Key: 'J', Label: "Expedition rendezvous"},
			{Key: 'D', Label: "Relief commander"},
			{Key: 'F', Label: "Duels"},
			{Key: 'Y', Label: "Home temple"},
			{Key: 'H', Label: "Recruitment"},
			{Key: 'N', Label: "Town governor"},
			{Key: 'P', Label: partyLabel},
			{Key: 'Q', Label: "Company equipment"},
			{Key: 'Z', Label: "Court and reserves", Disabled: !company.Confirmed},
			{Key: 'B', Label: "Back to your rulers"},
		}
		selected, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
			Title: terminalText(ruler.Name), Subtitle: "Board day " + scope.BoardDay,
			Info: info, Theme: screen.Amber, Items: items, Default: 0,
		})
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		switch items[selected].Key {
		case 'Z':
			if err := manageCourt(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'Q':
			if err := runEquipment(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'F':
			if err := runDuels(ctx, terminal, client, scope, sound); err != nil {
				return err
			}
			continue
		case 'D':
			if err := runBattleRelief(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'K':
			if err := runSignatureSites(ctx, terminal, client, scope, company.Confirmed, sound); err != nil {
				var remote *world.RemoteError
				if errors.As(err, &remote) {
					notice = terminalText(remote.Message)
				} else if errors.Is(err, westgateui.ErrSmall) {
					notice = "Enlarge the terminal to at least 20 columns and 9 rows."
				} else {
					return err
				}
			}
			continue
		case 'E':
			if err := runOrchard(ctx, terminal, client, scope, company.Confirmed, sound); err != nil {
				var remote *world.RemoteError
				if errors.As(err, &remote) {
					notice = terminalText(remote.Message)
				} else if errors.Is(err, westgateui.ErrSmall) {
					notice = "Enlarge the terminal to at least 20 columns and 9 rows."
				} else {
					return err
				}
			}
			continue
		case 'J':
			if err := runRendezvous(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'N':
			if err := manageTown(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'Y':
			if err := visitTemple(ctx, terminal, client, scope, ""); err != nil {
				return err
			}
			continue
		case 'H':
			if err := runRecruitment(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'U':
			if err := runSocial(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'C':
			if err := siteRecords(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'T':
			if err := runTravel(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'O':
			if err := runMissionBoard(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'R':
			battle, err := runCamp(ctx, terminal, client, scope, sound)
			if err != nil {
				return err
			}
			if !battle {
				continue
			}
			scene, err = client.Westgate(ctx, scope)
			if err != nil {
				return err
			}
		case 'M':
			if err := runMessages(ctx, terminal, client, scope, sound); err != nil {
				return err
			}
			continue
		case 'P':
			if err := runFounder(ctx, terminal, client, scope, company); err != nil {
				return err
			}
			continue
		}
		notice = ""
		if scene.Revision == 0 {
			result, entered, err := enterWestgate(ctx, terminal, client, scope, company)
			if err != nil {
				var remote *world.RemoteError
				if !errors.As(err, &remote) {
					return err
				}
				notice = terminalText(remote.Message)
				continue
			}
			if !entered {
				continue
			}
			scene = result
		}
		if err := playCampaignEncounter(ctx, terminal, client, scope, scene, sound); err != nil {
			if !errors.Is(err, westgateui.ErrSmall) {
				return err
			}
			notice = "Enlarge the terminal to at least 20 columns and 9 rows."
		}
	}
}

func enterWestgate(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, company world.FounderState) (world.WestgateScene, bool, error) {
	group, err := client.Rendezvous(ctx, scope)
	if err != nil {
		return world.WestgateScene{}, false, err
	}
	if group.Leader != "" {
		return waitForWestgateLeader(ctx, terminal, client, scope, group)
	}
	view, err := client.Travel(ctx, scope)
	if err != nil {
		return world.WestgateScene{}, false, err
	}
	items := []screen.Item{
		{Key: 'X', Label: "Explore Westgate", Detail: "Follow your company through the pump house before contact."},
		{Key: 'G', Label: "Gallery stairs", Detail: "One sample novice. Wedge the chain before turning the winch."},
		{Key: 'O', Label: "Toll collector", Detail: "Ask for the crew in exchange for safe passage."},
		{Key: 'L', Label: "Loading doors", Detail: "Four sample adventurers, including a wizard with prepared area spells."},
		{Key: 'B', Label: "Back"},
	}
	if company.Confirmed {
		items = append([]screen.Item{{Key: 'F', Label: "Field your company", Detail: fmt.Sprintf("%d adventurers in saved marching order.", len(company.Heroes))}}, items...)
	}
	if len(group.Followers) > 0 {
		items = []screen.Item{{Key: 'B', Label: "Back"}}
		if company.Confirmed {
			items = append([]screen.Item{{Key: 'F', Label: "Field both companies", Detail: "The leader pays for the shared entrance."}}, items...)
		}
	}
	if view.ThresholdCost == 0 {
		return world.WestgateScene{}, false, &world.RemoteError{Code: "travel_budget",
			Message: "Travel closer to Westgate from the overland map before entering."}
	}
	choice, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Westgate Pump House", Subtitle: "Escort the mill crew to safety",
		Info: []string{fmt.Sprintf("Travel and entry cost %d movement.", view.ThresholdCost),
			fmt.Sprintf("A qualifying company earns %d mission XP.", expedition.WestgateMissionXP)}, Theme: screen.Amber,
		Items:   items,
		Default: 0,
	})
	if err != nil || choice < 0 || items[choice].Key == 'B' {
		return world.WestgateScene{}, false, err
	}
	request := world.WestgateStart{Scope: scope, CommandID: rand.Text(), TravelRevision: &view.Location.Revision}
	switch items[choice].Key {
	case 'X':
		partySize := len(company.Heroes)
		if !company.Confirmed {
			partySize = 4
		}
		approach, selected, err := chooseCompanyEntrance(terminal, partySize)
		if err != nil || !selected {
			return world.WestgateScene{}, false, err
		}
		request.Approach, request.PartySize = approach, partySize
		request.Explore, request.UseCompany = true, company.Confirmed
	case 'O':
		request.Approach, request.PartySize = expedition.ApproachToll, 1
	case 'G':
		request.Approach, request.PartySize = expedition.ApproachGallery, 1
	case 'L':
		request.Approach, request.PartySize = expedition.ApproachLoading, 4
	case 'F':
		approach, selected, err := chooseCompanyEntrance(terminal, len(company.Heroes))
		if err != nil || !selected {
			return world.WestgateScene{}, false, err
		}
		request.Approach, request.UseCompany = approach, true
	}
	receipt, err := client.StartWestgate(ctx, request)
	return receipt.Scene, err == nil, err
}
