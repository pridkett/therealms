package lobby

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

const rulerLimitTitle = "Set maximum number of rulers per BBS user"

func operatorAllowed(c door.Context) bool {
	return c.Operator && c.BoardID != "" && c.PlayerID > 0
}

func runAdministration(ctx context.Context, session menuDisplay, base, client *world.Client, realm Realm, canSwitch bool) error {
	if !operatorAllowed(session.Ctx) {
		return nil
	}
	worldID, realmName := realm.ID, realm.Name
	if realmName == "" {
		realmName = worldID
	}
	backLabel := "Back to title"
	if canSwitch {
		backLabel = "Choose another realm"
	}
	limitLabel := rulerLimitTitle
	if realm.rootID != "" {
		limitLabel = "Rulers per BBS user"
	}
	items := []screen.Item{
		{Key: 'W', Label: "World status"},
		{Key: 'P', Label: "Set movement policy"},
		{Key: 'L', Label: limitLabel},
		{Key: 'R', Label: "Reset current day"},
		{Key: 'A', Label: "Advance current day"},
		{Key: 'E', Label: "Edit players"},
		{Key: 'M', Label: "Mail administration"},
		{Key: 'N', Label: "Edit NPCs"},
		{Key: 'I', Label: "NPC Intelligence"},
		{Key: 'Y', Label: "Bestiary"},
		{Key: 'B', Label: backLabel},
	}
	if realm.rootID != "" {
		items = append([]screen.Item{
			{Key: 'C', Label: "Create world"},
			{Key: 'S', Label: "Configure world"},
		}, items...)
	}
	var pane actionPane
	focus := door.Key('W')
	var feedback operatorFeedback
	for ctx.Err() == nil {
		status, err := client.OperatorStatus(ctx, worldID)
		if err != nil {
			return err
		}
		backdrop := func(size image.Point) image.Image {
			d := operatorDashboard{status: status, realmName: realmName, items: items}
			return d.paint(&pane, size, session.Geometry().Cells, focus).Image
		}
		key, err := chooseOperatorDashboard(session, &pane, status, realmName, items, focus, feedback)
		if err != nil || key == 'B' || key == 0 {
			return err
		}
		focus = key
		switch key {
		case 'C':
			var created world.RealmProfile
			created, feedback, err = createWorld(ctx, session, base, realm.rootID, backdrop)
			if created.ID != "" {
				worldID, realmName = created.ID, created.Name
				client = base.ForRealm(worldID)
				focus = 'S'
			}
		case 'S':
			realmName, feedback, err = configureWorld(ctx, session, client, worldID, realmName, backdrop)
		case 'W':
			err = showWorldStatus(session, status, realmName)
		case 'P':
			feedback, err = changeMovementPolicy(ctx, session, client, worldID, status, backdrop)
		case 'L':
			feedback, err = changeRulerLimit(ctx, session, client, worldID, status.DefaultRulerLimit, backdrop)
		case 'R', 'A':
			feedback, err = changeOperatorDay(ctx, session, client, worldID, realmName, status.Calendar, key, backdrop)
		case 'E':
			err = runOperatorPlayers(ctx, session, client, worldID, realmName)
		case 'M':
			err = runOperatorMail(ctx, session, client, worldID, realmName)
		case 'I':
			err = runIntelligence(ctx, session, client, worldID, backdrop)
		case 'N':
			err = runOperatorNPCs(ctx, session, client, worldID)
		case 'Y':
			err = runOperatorBestiary(session)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

type operatorFeedback struct {
	text   string
	failed bool
}

func chooseOperatorDashboard(session menuDisplay, pane *actionPane, status world.OperatorStatus, realmName string,
	items []screen.Item, focus door.Key, feedback operatorFeedback,
) (door.Key, error) {
	d := operatorDashboard{status: status, realmName: realmName, items: items, feedback: feedback}
	key, _, err := founderGraphicChoice(session, focus, func(size image.Point, current door.Key) (founderFrame, error) {
		return d.paint(pane, size, session.Geometry().Cells, current), nil
	}, nil, nil)
	if !errors.Is(err, screen.ErrUnavailable) {
		return key, err
	}
	menu := screen.Menu{Title: "The Realms Administration", Subtitle: realmName, Items: items, Theme: screen.Amber}
	lines := operatorDashboardLines(status, realmName, nil, feedback)
	menu.Info = lines[2:]
	index, err := screen.Choose(menuPort{session.Session}, session.GetKey, menu)
	if err != nil || index < 0 {
		return 0, err
	}
	return door.Key(items[index].Key), nil
}

func describeMovement(rules world.MovementRules) string {
	return fmt.Sprintf("%d units per day, with a maximum of %d per overland step", rules.Allowance(), rules.UnitsPerHex)
}

func operatorRulerLimit(value *int64) string {
	if value == nil {
		return "Unlimited"
	}
	return strconv.FormatInt(*value, 10)
}

func changeMovementPolicy(ctx context.Context, session menuDisplay, client *world.Client,
	worldID string, status world.OperatorStatus, backdrop func(image.Point) image.Image,
) (operatorFeedback, error) {
	current := status.MovementRules
	note := "Starts at the next board reset and stays in effect until replaced."
	if next := status.NextMovementRules; next != nil {
		current = *next
		note = "Starts on board day " + next.EffectiveOn + " and stays in effect until replaced."
	}
	form := operatorForm{
		Title: "Set movement policy",
		Help:  []string{note},
		Fields: []operatorField{
			{Label: "Daily steps at maximum cost", Value: strconv.Itoa(current.DailyHexes), Limit: 4},
			{Label: "Maximum cost per overland step", Value: strconv.Itoa(current.UnitsPerHex), Limit: 4},
		},
		Validate: func(values []string) string {
			if _, ok := readMovementPolicy(values); !ok {
				return "Enter a whole number from 1 to 1000 in each field."
			}
			return ""
		},
		Preview: func(values []string) string {
			if rules, ok := readMovementPolicy(values); ok {
				return fmt.Sprintf("Daily allowance %d movement units", rules.Allowance())
			}
			return ""
		},
	}
	values, saved, err := editOperatorForm(session, backdrop, form)
	if err != nil || !saved {
		return operatorFeedback{}, err
	}
	request, _ := readMovementPolicy(values)
	rules, err := client.SetMovementRules(ctx, world.TravelSettings{WorldID: worldID, MovementRules: request})
	if err != nil {
		return operatorFeedback{text: err.Error(), failed: true}, nil
	}
	return operatorFeedback{text: "Movement policy saved for board day " + rules.EffectiveOn + ". It stays in effect until replaced."}, nil
}

func readMovementPolicy(values []string) (world.MovementRules, bool) {
	steps, stepsErr := strconv.Atoi(strings.TrimSpace(values[0]))
	maximum, maxErr := strconv.Atoi(strings.TrimSpace(values[1]))
	rules := world.MovementRules{UnitsPerHex: maximum, DailyHexes: steps}
	return rules, stepsErr == nil && maxErr == nil && rules.ValidPolicy()
}

func changeRulerLimit(ctx context.Context, session menuDisplay, client *world.Client,
	worldID string, current *int64, backdrop func(image.Point) image.Image,
) (operatorFeedback, error) {
	form := operatorForm{
		Title: rulerLimitTitle,
		Help: []string{
			"Type Unlimited to remove the default cap for this realm.",
			"Enter 0 to block new rulers, or enter the maximum allowed per account.",
		},
		Fields: []operatorField{
			{Label: "Maximum rulers per BBS user", Value: operatorRulerLimit(current), Limit: 19},
		},
		Validate: func(values []string) string {
			if _, ok := readOperatorRulerLimit(values[0]); !ok {
				return "Enter zero, a positive whole number, or unlimited."
			}
			return ""
		},
	}
	values, saved, err := editOperatorForm(session, backdrop, form)
	if err != nil || !saved {
		return operatorFeedback{}, err
	}
	limit, _ := readOperatorRulerLimit(values[0])
	if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: worldID}, Limit: limit}); err != nil {
		return operatorFeedback{text: err.Error(), failed: true}, nil
	}
	return operatorFeedback{text: "Maximum rulers per BBS user saved."}, nil
}

func readOperatorRulerLimit(value string) (*int64, bool) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "unlimited") {
		return nil, true
	}
	limit, err := strconv.ParseInt(value, 10, 64)
	return &limit, err == nil && limit >= 0
}

func adminTime(at time.Time) string { return at.UTC().Format("2006-01-02 15:04 UTC") }
