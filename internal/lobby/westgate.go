package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/pridkett/doorgames-common/companion"
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func rulerWorld(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, ruler world.Ruler, sound *doorsound.Player) error {
	if err := client.SaveSessionView(ctx, world.SessionCheckpoint{Scope: scope, View: world.ViewRuler}); err != nil {
		return err
	}
	// A launch link belongs to one installation. Never reuse it for
	// another world selected from the realm picker.
	var helper *companion.Widget
	if scope.WorldID == terminal.Ctx.InstallationID {
		helper = companion.NewWidget(terminal, scope.RulerID)
	}
	var notice string
	setupShown := false
	focus := door.Key('W')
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
		position, err := client.Travel(ctx, scope)
		if err != nil {
			return err
		}
		if position.Settlement != nil {
			doorsound.Scene("settlement")
		} else {
			doorsound.Scene("hub")
		}
		items := adventureHubItems(scene, company.Confirmed)
		if position.Location.Interior == expedition.AmbushSite {
			for i := range items {
				if items[i].Key == 'T' {
					items[i].Label = "Resume roadside ambush"
				}
			}
		}
		if position.Settlement != nil {
			items = append(items, screen.Item{Key: 'I', Label: "Local settlement", Detail: settlementTitle(*position.Settlement)})
		}
		if hint := helper.HintKey('!'); hint != "" {
			items = append(items, screen.Item{Key: '!', Label: strings.TrimPrefix(hint, "[!] ")})
		}
		selected, shown, err := chooseAdventureHub(terminal, adventureHub{
			ruler: adventureLabel(ruler.Name), boardDay: scope.BoardDay,
			remaining: position.Remaining, notice: adventureLabel(notice), company: company, position: position, items: items,
		}, focus)
		if err != nil || selected < 0 || items[selected].Key == 'B' {
			return err
		}
		if items[selected].Key == '!' {
			// The graphical canvas has closed. Return directly to this hub
			// after the private ANSI question, without submitting a game action.
			focus = shown
			if err := helper.Run(nil); err != nil {
				return err
			}
			continue
		}
		focus = door.Key(items[selected].Key)
		switch items[selected].Key {
		case 'V':
			if err := runPeople(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		case 'I':
			if err := inspectLocalSettlement(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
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
					notice = remote.Message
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
					notice = remote.Message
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
			if err := runTravel(ctx, terminal, client, scope, sound); err != nil {
				return err
			}
			continue
		case 'O':
			if err := runMissionBoard(ctx, terminal, client, scope, sound); err != nil {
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
				notice = remote.Message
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
		companyDetail := fmt.Sprintf("%d adventurers in saved marching order.", len(company.Heroes))
		if len(company.Heroes) == 1 {
			companyDetail = "One adventurer in saved marching order."
		}
		items = append([]screen.Item{{Key: 'F', Label: "Field your company", Detail: companyDetail}}, items...)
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
	choice, err := chooseWestgateBriefing(terminal, terminal.GetKey, screen.Menu{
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
