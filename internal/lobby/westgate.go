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
			{Key: 'M', Label: "Messages"},
			{Key: 'P', Label: partyLabel},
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
			result, entered, err := enterWestgate(ctx, terminal, client, scope)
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
		if err := westgateui.Play(ctx, terminal, client, scope, scene, sound); err != nil {
			if !errors.Is(err, westgateui.ErrSmall) {
				return err
			}
			notice = "Enlarge the terminal to at least 20 columns and 9 rows."
		}
	}
}

func enterWestgate(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) (world.WestgateScene, bool, error) {
	choice, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Westgate Pump House", Subtitle: "Two engineers are trapped beyond the channel",
		Info: []string{"Travel and entry cost 37 movement."}, Theme: screen.Amber,
		Items: []screen.Item{
			{Key: 'G', Label: "Gallery stairs", Detail: "One novice. Wedge the chain before turning the winch."},
			{Key: 'L', Label: "Loading doors", Detail: "Four novices. Fight across the working bridge."},
			{Key: 'B', Label: "Back"},
		},
		Default: 0,
	})
	if err != nil || choice < 0 || choice > 1 {
		return world.WestgateScene{}, false, err
	}
	approach, partySize := expedition.ApproachGallery, 1
	if choice == 1 {
		approach, partySize = expedition.ApproachLoading, 4
	}
	receipt, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: rand.Text(), Approach: approach, PartySize: partySize,
	})
	return receipt.Scene, err == nil, err
}
