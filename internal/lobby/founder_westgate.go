package lobby

import (
	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/expedition"
)

func chooseCompanyEntrance(terminal *door.Session, heroes int) (expedition.Approach, bool, error) {
	gallery := "Descend to the pin and winch."
	if heroes <= 2 {
		gallery = "Wedge the chain before turning the winch to hold the drake below."
	}
	items := []screen.Item{
		{Key: 'G', Label: "Gallery stairs", Detail: gallery},
		{Key: 'L', Label: "Loading doors", Detail: "Enter along the south bank."},
		{Key: 'B', Label: "Back"},
	}
	selected, err := screen.Choose(menuPort{terminal}, terminal.GetKey, screen.Menu{
		Title: "Choose your company's approach", Items: items, Default: 0, Theme: screen.Amber,
	})
	if err != nil || selected < 0 || items[selected].Key == 'B' {
		return "", false, err
	}
	if items[selected].Key == 'L' {
		return expedition.ApproachLoading, true, nil
	}
	return expedition.ApproachGallery, true, nil
}
