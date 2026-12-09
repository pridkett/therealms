package lobby

import (
	"errors"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/westgateui"
)

func (e *founderEditor) portrait(name string, class founder.Class, ancestry founder.Ancestry, kit string, appearance founder.Appearance) error {
	picture, err := westgateui.FounderPortrait(class, ancestry, kit, appearance)
	if err != nil {
		return err
	}
	caption := terminalText(name) + " / " + titleWord(string(ancestry)) + " " + classLabel(class)
	err = (screen.Splash{PNG: picture, Caption: caption, Theme: screen.Amber}).Show(menuPort{e.terminal}, e.terminal.GetKey)
	if errors.Is(err, screen.ErrUnavailable) {
		e.message = "Enlarge the terminal to 42 columns and 15 rows to see the preview."
		return nil
	}
	return err
}
