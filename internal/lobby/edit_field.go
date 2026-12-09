package lobby

import (
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
)

func editField(session *door.Session, title string, help []string, maxLength int) (string, bool, error) {
	prompt := screen.Prompt{
		Title: title, Lines: help, Theme: screen.Amber, Editing: true,
		Buttons: []screen.PromptButton{{Label: "Save", Key: door.KeyEnter}, {Label: "Cancel", Key: door.KeyEsc}},
	}
	var saved bool
	err := screen.WithKitty(session, func(terminal *screen.KittyScreen) error {
		for {
			key, err := terminal.Panels().ReadPrompt(session.GetKey, &prompt)
			if err != nil {
				return err
			}
			switch key {
			case door.KeyEnter:
				saved = true
				return nil
			case door.KeyEsc:
				return nil
			case door.KeyBackspace:
				if len(prompt.Field) > 0 {
					prompt.Field = prompt.Field[:len(prompt.Field)-1]
				}
			default:
				if key >= 32 && key < 127 && len(prompt.Field) < maxLength {
					prompt.Field += string(rune(key))
				}
			}
		}
	})
	return strings.TrimSpace(prompt.Field), saved, err
}
