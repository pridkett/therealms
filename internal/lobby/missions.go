package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
)

func runMissionBoard(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, sound *doorsound.Player) error {
	var message string
	for {
		board, err := client.MissionBoard(ctx, scope)
		if err != nil {
			return err
		}
		items := make([]screen.Item, 0, len(board.Offers)+len(board.Recent)+1)
		for i, offer := range board.Offers {
			items = append(items, screen.Item{Key: byte('1' + i), Label: terminalText(offer.Title), Detail: missionStatus(offer.Status)})
		}
		for _, record := range board.Recent {
			items = append(items, screen.Item{Label: terminalText(record.Title), Detail: missionStatus(record.Status), Disabled: true})
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back to your ruler"})
		if message == "" && len(board.Offers) == 0 {
			message = "No new offers within reach. Explore farther to find other leads."
		}
		selected, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
			Title: "Mission board", Info: []string{message}, Items: items, Theme: screen.Amber,
		})
		if err != nil || selected < 0 || selected >= len(board.Offers) {
			return err
		}
		message, err = showMissionOffer(ctx, terminal, client, scope, board.Offers[selected], sound)
		if err != nil {
			return err
		}
	}
}

func missionStatus(status string) string {
	switch status {
	case world.MissionAvailable:
		return "Available"
	case world.MissionPursued:
		return "Accepted"
	case world.MissionInProgress:
		return "Expedition under way"
	case world.MissionLead:
		return "Exploration lead"
	case world.MissionTacticalLead:
		return "Tactical lead"
	case world.MissionDiscovered:
		return "Surveyed"
	default:
		return "Completed"
	}
}

func showMissionOffer(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, offer world.MissionEntry, sound *doorsound.Player) (string, error) {
	info := []string{offer.Rumor, offer.Objective, offer.Reward}
	info = append(info, offer.Approaches...)
	info = append(info, offer.Availability)
	for i := range info {
		info[i] = terminalText(info[i])
	}
	items := []screen.Item{{Key: 'B', Label: "Back to the mission board"}}
	if offer.Status != world.MissionInProgress {
		items = append(items, screen.Item{Key: 'T', Label: "Open overland map"})
	}
	if offer.Status == world.MissionAvailable {
		items = append(items, screen.Item{Key: 'A', Label: "Accept mission"})
	}
	subtitle := fmt.Sprintf("%s   (%d,%d)   %s", offer.Patron, offer.At.Q, offer.At.R, missionStatus(offer.Status))
	selected, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
		Title: terminalText(offer.Title), Subtitle: terminalText(subtitle), Info: info, Items: items, Theme: screen.Amber,
	})
	if err != nil || selected < 0 {
		return "", err
	}
	switch items[selected].Key {
	case 'A':
		entry, err := client.PursueMission(ctx, world.MissionPursuit{Scope: scope, CommandID: rand.Text(), OfferID: offer.ID})
		if err != nil {
			var remote *world.RemoteError
			if errors.As(err, &remote) {
				return terminalText(remote.Message), nil
			}
			return "", err
		}
		return "Accepted " + terminalText(entry.Title) + ".", nil
	case 'T':
		return "", runTravel(ctx, terminal, client, scope, sound)
	default:
		return "", nil
	}
}
