package lobby

import (
	"context"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func showRealmMessage(terminal *door.Session, title, message, button string) error {
	_, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
		Title: title, Info: []string{message}, Theme: screen.Amber,
		Items: []screen.Item{{Key: 'B', Label: button}},
	})
	return err
}

func showBusyRealm(terminal *door.Session, title, message string) error {
	selected, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
		Title: title, Info: []string{message}, Theme: screen.Amber,
		Items: []screen.Item{{Key: 'B', Label: "Back"}, {Key: 'Q', Label: "Return to BBS"}},
	})
	if err == nil && selected == 1 {
		return errReturnToBBS
	}
	return err
}

func resumeWorld(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope,
	resume *world.SessionResume, sound *doorsound.Player) error {
	position, err := client.Travel(ctx, scope)
	if err != nil {
		return err
	}
	interior := position.Location.Interior
	overland := resume != nil && (resume.View == world.ViewOverland || resume.View == world.ViewAmbushReport)
	if interior == "" && !overland && (resume == nil || !resume.Interrupted) {
		return nil
	}
	message := "Continuing where you left off."
	switch {
	case resume != nil && resume.Interrupted:
		message = "Your previous connection ended without leaving the realm. You’re taking over where you left off."
	case interior != "":
		message = "Continuing your saved encounter. The current turn and company state are ready."
	case overland:
		message = "Continuing on the overland map at your company’s saved position."
	}
	if err := showRealmMessage(terminal, "Resume play", message, "Continue"); err != nil {
		return err
	}
	if resume != nil && resume.View == world.ViewAmbushReport {
		if err := resumeOverlandAmbush(ctx, terminal, client, scope, sound); err != nil {
			return err
		}
	}
	if interior == expedition.AmbushSite || interior == "" && overland {
		return runTravel(ctx, terminal, client, scope, sound)
	}
	if interior == "" {
		return nil
	}
	var scene world.WestgateScene
	switch interior {
	case world.WestgateSite:
		scene, err = client.Westgate(ctx, scope)
	case world.OrchardSite:
		scene, err = client.Orchard(ctx, scope)
	case world.DuelSite:
		list, err := client.Duels(ctx, scope)
		if err != nil {
			return err
		}
		for _, duel := range list.Duels {
			if duel.Status == world.DuelLive {
				match, err := client.Duel(ctx, world.DuelQuery{Scope: scope, ID: duel.ID})
				if err != nil {
					return err
				}
				return westgateui.PlayDuel(ctx, terminal, client, scope, match, sound)
			}
		}
		return nil
	default:
		scene, err = client.Signature(ctx, world.SiteScope{Scope: scope, Site: interior})
	}
	if err != nil {
		return err
	}
	if scene.Revision > 0 && scene.Result == nil {
		if err := playCampaignEncounter(ctx, terminal, client, scope, scene, sound); err != nil {
			return err
		}
	}
	if overland {
		return runTravel(ctx, terminal, client, scope, sound)
	}
	return nil
}
