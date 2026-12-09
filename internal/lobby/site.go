package lobby

import (
	"context"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

func siteRecords(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	site, err := client.WestgateSiteStatus(ctx, scope)
	if err != nil {
		return err
	}
	var info []string
	if site.Cycle != 0 {
		if site.CrossingOpen {
			info = append(info, "The pump-house crossing is open.")
		} else {
			info = append(info, "The pump-house crossing is flooded.")
		}
		if site.LockerOpened {
			info = append(info, "The tool locker has been opened.")
		}
	}
	for _, item := range site.Property {
		label := "Claimed"
		if item.Recovered {
			label = "Recovered"
		}
		name := item.Item
		switch name {
		case "millwright-hook":
			name = "Millwright's hook"
		case "reed-sling":
			name = "Reed sling"
		case "lamplighters-bow":
			name = "Lamplighter’s bow"
		}
		info = append(info, fmt.Sprintf("%s  %s", label, name))
	}
	for _, claim := range site.Claims {
		xp := 0
		for _, award := range claim.Awards {
			xp += award.MissionXP
		}
		result := "Rescued a Westgate crew"
		if claim.FirstFreight {
			result = "Opened the Westgate freight route"
		} else if claim.LeadRulerID != scope.RulerID {
			result = "Joined a Westgate rescue"
		}
		info = append(info, fmt.Sprintf("%s  %s, %d mission XP", claim.BoardDay, result, xp))
	}
	if len(info) == 0 {
		info = []string{"Your ruler has no Westgate records yet."}
	}
	_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Westgate records", Info: info, Theme: screen.Amber,
		Items: []screen.Item{{Key: 'B', Label: "Back to your ruler"}},
	})
	return err
}
