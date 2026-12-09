package lobby

import (
	"errors"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/westgateui"
)

func (e *founderEditor) portrait(name string, identity founder.VisualIdentity, battle bool) error {
	format, draw := "Portrait", westgateui.DetailedFounderPortrait
	if battle {
		format, draw = "Battle icon", westgateui.FounderSpritePortrait
	}
	picture, err := draw(identity)
	if err != nil {
		return err
	}
	caption := format + " / " + terminalText(name) + " / " + identity.Ancestry.Label() + " " + classLabel(identity.Class)
	err = (screen.Splash{PNG: picture, Caption: caption, Theme: screen.Amber}).Show(menuPort{e.terminal}, e.terminal.GetKey)
	if errors.Is(err, screen.ErrUnavailable) {
		e.message = "Enlarge the terminal to 42 columns and 15 rows to see the preview."
		return nil
	}
	return err
}
