package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

var operatorMailActions = []screen.Item{
	{Key: 'C', Label: "Check configuration"},
	{Key: 'T', Label: "Send test to my Renegade mailbox"},
	{Key: 'R', Label: "Retry pending"},
	{Key: 'D', Label: "Connection details"},
	{Key: 'B', Label: "Back to Administration"},
}

func runOperatorMail(ctx context.Context, session *door.Session, client *world.Client, worldID, realmName string) error {
	var feedback string
	var failed bool
	focus := door.Key('C')
	for {
		status, err := client.MailDiagnostics(ctx, worldID)
		if err != nil {
			return err
		}
		action, nextFocus, err := founderGraphicChoice(session, focus, func(size image.Point, focus door.Key) (founderFrame, error) {
			return paintOperatorMail(size, focus, status, realmName, feedback, failed), nil
		}, nil, nil)
		if errors.Is(err, screen.ErrUnavailable) {
			selected, fallbackErr := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
				Title: "Mail administration", Subtitle: realmName, Theme: screen.Amber,
				Info: operatorMailSummary(status, feedback), Items: operatorMailActions,
			})
			if fallbackErr != nil || selected < 0 {
				return fallbackErr
			}
			action, err = door.Key(operatorMailActions[selected].Key), nil
			nextFocus = action
		}
		if err != nil || action == 'B' {
			return err
		}
		focus = nextFocus
		switch action {
		case 'D':
			if err := showOperatorDetails(session, "Mail connection details", realmName, "Back to mail", operatorMailDetails(status, session.Ctx.BoardID)); err != nil {
				return err
			}
			continue
		case 'C':
			_, err = client.CheckMail(ctx, worldID)
			feedback = "Sender configuration checked."
		case 'R':
			_, err = client.RetryMail(ctx, worldID)
			feedback = "Pending copies queued for retry."
		case 'T':
			focus = 'C'
			receipt, sendErr := client.SendTestMail(ctx, world.MailTestRequest{
				MailAdminRequest: world.MailAdminRequest{WorldID: worldID},
				RecipientID:      session.Ctx.PlayerID, RequestID: rand.Text(),
			})
			err = sendErr
			feedback = fmt.Sprintf("Test delivered to your mailbox (message %d).", receipt.MessageID)
		}
		failed = err != nil
		if failed {
			feedback = terminalText(err.Error())
		}
	}
}

func operatorMailSummary(status world.MailDiagnostics, feedback string) []string {
	lines := []string{terminalText(status.Message), fmt.Sprintf("Pending copies %d / failed %d", status.Pending, status.Failed)}
	if status.Binding.Identity != nil {
		lines = append(lines, "Sender "+terminalText(status.Binding.Identity.DisplayName))
	}
	if status.OldestPending != nil {
		lines = append(lines, "Oldest pending copy "+adminTime(*status.OldestPending))
	}
	if status.LastAck != nil {
		lines = append(lines, "Last acknowledgment "+adminTime(*status.LastAck))
	}
	if feedback != "" {
		lines = append(lines, feedback)
	}
	return lines
}

func operatorMailDetails(status world.MailDiagnostics, launchBoard string) []string {
	board := status.Binding.BoardID
	if board == "" {
		board = launchBoard
	}
	if board == "" {
		board = "Unavailable"
	}
	lines := []string{
		"BBS board ID " + terminalText(board),
		"Renegade identifies this BBS with this value. The same stored database keeps its ID across upgrades and restarts. A fresh database gets its own ID. In-memory boards get a new ID each time they start.",
	}
	if status.Binding.InstallationID != "" {
		lines = append(lines, "Door installation ID "+terminalText(status.Binding.InstallationID))
	}
	if status.CheckedAt != nil {
		lines = append(lines, "Last configuration check "+adminTime(*status.CheckedAt))
	}
	return append(lines, operatorMailSummary(status, "")...)
}

func paintOperatorMail(size image.Point, focus door.Key, status world.MailDiagnostics, realmName, feedback string, failed bool) founderFrame {
	p, main, footer := newOperatorDashboard(size, "Mail administration", realmName)
	defer p.close()
	frame := founderFrame{Image: p.NRGBA, text: append([]string{"Mail administration", realmName}, operatorMailSummary(status, feedback)...)}
	accent, state := founderGold, "Delivery paused"
	if status.Binding.State == doormail.Ready {
		accent, state = operatorJade, "Delivery ready"
	}
	gap := p.u(11)
	split := main.Min.X + main.Dx()*53/100
	upper := main.Min.Y + main.Dy()*55/100
	delivery := operatorCard(p, image.Rect(main.Min.X, main.Min.Y, split-gap/2, upper-gap/2), "BBS sender", accent)
	p.write(operatorLine(p, delivery, 0, 27), state, 23, true, founderPaper, false)
	messageTop := delivery.Min.Y + p.u(31)
	if status.Binding.Identity != nil {
		p.write(operatorLine(p, delivery, 30, 18), "Sender "+adventureLabel(status.Binding.Identity.DisplayName), 15, true, accent, false)
		messageTop += p.u(21)
	}
	p.paragraph(image.Rect(delivery.Min.X, messageTop, delivery.Max.X, delivery.Max.Y), adventureLabel(status.Message), 15, founderMuted)

	queue := operatorCard(p, image.Rect(main.Min.X, upper+gap/2, split-gap/2, main.Max.Y), "Delivery queue", founderGold)
	failureInk := operatorJade
	if status.Failed > 0 {
		failureInk = operatorRose
	}
	operatorCounters(p, queue, fmt.Sprintf("%d pending", status.Pending), fmt.Sprintf("%d failed", status.Failed), failureInk)
	if status.OldestPending != nil {
		p.write(operatorLine(p, queue, 31, 16), "Oldest pending "+adminTime(*status.OldestPending), 14, false, founderMuted, false)
	}
	if status.LastAck != nil {
		p.write(operatorLine(p, queue, 48, 16), "Last acknowledgment "+adminTime(*status.LastAck), 14, false, founderMuted, false)
	}

	actions := image.Rect(split+gap/2, main.Min.Y, main.Max.X, main.Max.Y)
	rows := operatorMailActions[:len(operatorMailActions)-1]
	rowHeight := p.u(45)
	for i, item := range rows {
		y := actions.Min.Y + i*rowHeight
		bounds := image.Rect(actions.Min.X, y, actions.Max.X, y+rowHeight-p.u(6))
		key := door.Key(item.Key)
		paintAdventureMenuRow(p, bounds, item, key == focus)
		frame.controls = append(frame.controls, founderControl{box: bounds, focus: key, action: key})
		frame.order = append(frame.order, key)
		frame.text = append(frame.text, item.Label)
	}
	if feedback != "" {
		feedbackBox := image.Rect(actions.Min.X, actions.Min.Y+len(rows)*rowHeight, actions.Max.X, actions.Max.Y)
		ink := operatorJade
		if failed {
			ink = operatorRose
		}
		p.panel(feedbackBox, founderWell, founderBrass)
		p.paragraph(feedbackBox.Inset(p.u(9)), adventureLabel(feedback), 15, ink)
	}
	paintOperatorActions(p, footer, &frame, focus, operatorMailActions[len(rows):])
	return frame
}
