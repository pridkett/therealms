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
		}
		info = append(info, fmt.Sprintf("%s  %s", label, name))
	}
	if len(info) == 0 {
		info = []string{"Your ruler has no recorded Westgate property."}
	}
	_, err = screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Westgate records", Info: info, Theme: screen.Amber,
		Items: []screen.Item{{Key: 'B', Label: "Back to your ruler"}},
	})
	return err
}
