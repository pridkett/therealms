package lobby

import (
	"context"
	"crypto/rand"
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/therealms/world"
)

func changeOperatorDay(ctx context.Context, session *door.Session, client *world.Client, worldID, realmName string,
	calendar world.Calendar, key door.Key, backdrop func(image.Point) image.Image,
) (operatorFeedback, error) {
	form := operatorForm{
		Title: "Reset current day", SubmitLabel: "Reset day", DefaultCancel: true,
		Help: []string{
			realmName + " · Board day " + calendar.BoardDay,
			"Refill daily movement for every ruler in this realm.",
			"Play continues on this board day and the campaign clock stays in place.",
		},
	}
	update := client.ResetDay
	if key == 'A' {
		form.Title, form.SubmitLabel = "Advance current day", "Advance day"
		form.Help[1] = "Start the next board day and refresh daily movement."
		form.Help[2] = "Run the normal rollover, including siege progression and other scheduled effects."
		update = client.AdvanceDay
	}
	_, accepted, err := editOperatorForm(session, backdrop, form)
	if err != nil || !accepted {
		return operatorFeedback{}, err
	}
	result, err := update(ctx, world.OperatorDayRequest{WorldID: worldID, BoardDay: calendar.BoardDay, RequestID: rand.Text()})
	if err != nil {
		return operatorFeedback{text: err.Error(), failed: true}, nil
	}
	message := "Daily movement reset for " + result.BoardDay + "."
	if key == 'A' {
		message = "Advanced to board day " + result.BoardDay + "."
	}
	return operatorFeedback{text: message}, nil
}
