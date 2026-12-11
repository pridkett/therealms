package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
)

func manageCivic(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	doorsound.Scene("town")
	var notice string
	for {
		view, err := client.Civic(ctx, scope)
		if err != nil {
			return err
		}
		towns, refugees := view.Towns[:min(8, len(view.Towns))], view.Refugees[:min(8, len(view.Refugees))]
		var choices []screen.Item
		for i, town := range towns {
			choices = append(choices, screen.Item{Key: byte('1' + i), Label: town.Name,
				Detail: fmt.Sprintf("%s · %d households, %d citizens", town.Phase, town.Households, town.Citizens)})
		}
		for i, group := range refugees {
			choices = append(choices, screen.Item{Key: byte('A' + i), Label: fmt.Sprintf("%d households from %s", group.Households, group.Source),
				Detail: string(group.Status)})
		}
		choices = append(choices, screen.Item{Key: 'X', Label: "Back"})
		var info []string
		if notice != "" {
			info = []string{notice}
		}
		i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: "Occupation and refugees", Items: choices, Info: info, Theme: screen.Amber})
		if err != nil || i < 0 || choices[i].Key == 'X' {
			return err
		}
		var order world.CivicCommand
		if i < len(towns) {
			order, err = chooseOccupation(terminal, scope.RulerID, towns[i])
		} else {
			order, err = chooseRefugees(terminal, refugees[i-len(towns)])
		}
		if err != nil {
			return err
		}
		if order.Action == "" {
			continue
		}
		out, err := client.OrderCivic(ctx, world.CivicOrder{Scope: scope, CommandID: rand.Text(), Order: order})
		doorsound.Result(err, "build")
		var refusal *world.RemoteError
		switch {
		case err == nil:
			notice = "The civic decision is recorded."
			if order.Action == "intervene" {
				for _, town := range out.View.Towns {
					if town.Origin == order.Origin && town.Battle != "" {
						if err := playFieldBattle(ctx, terminal, client, scope, town.Battle); err != nil {
							return err
						}
					}
				}
			}
		case errors.As(err, &refusal) && (refusal.Code == "civic_order_unavailable" || refusal.Code == "town_order_unavailable" || refusal.Code == "siege_order_unavailable"):
			notice = refusal.Message
		default:
			return err
		}
	}
}

func chooseOccupation(terminal *door.Session, ruler string, st world.TownCondition) (world.CivicCommand, error) {
	owns := ruler == st.Controller && st.Phase != civic.Ruins && st.Battle == ""
	items := []screen.Item{
		{Key: 'D', Label: "Begin or continue demolition", Disabled: !owns || st.Phase == civic.Burning},
		{Key: 'K', Label: "Preserve what remains", Disabled: !owns},
		{Key: 'R', Label: "Fund repairs", Disabled: !owns || st.Phase == civic.Burning || len(st.Damage) == 0},
		{Key: 'I', Label: "Intervene with an adjacent army", Disabled: owns || st.Phase != civic.Burning},
		{Key: 'B', Label: "Back"},
	}
	detail := []string{fmt.Sprintf("%d resident households · %d citizens", st.Households, st.Citizens)}
	if len(st.Damage) > 0 {
		detail = append(detail, "Damaged  "+strings.Join(st.Damage, ", "))
	}
	if !st.NextLoss.IsZero() {
		detail = append(detail, "Next loss  "+st.NextLoss.Format("Jan 2 15:04 UTC"))
	}
	if st.Remaining > 0 {
		detail = append(detail, fmt.Sprintf("%d hours remain when demolition resumes", int(st.Remaining/time.Hour)))
	}
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: st.Name, Info: detail, Items: items, Theme: screen.Amber})
	if err != nil || i < 0 || items[i].Key == 'B' {
		return world.CivicCommand{}, err
	}
	order := world.CivicCommand{Origin: st.Origin}
	switch items[i].Key {
	case 'D':
		order.Action = "continue"
	case 'K':
		order.Action = "keep"
	case 'R':
		order.Action = "repair"
	case 'I':
		army, ok, err := editField(terminal, "Relief force", []string{"Enter the ID of an army adjacent to the town."}, 45)
		if err != nil || !ok {
			return world.CivicCommand{}, err
		}
		order.Action, order.Army = "intervene", army
	}
	return order, nil
}

func chooseRefugees(terminal *door.Session, r civic.Refugees) (world.CivicCommand, error) {
	items := []screen.Item{
		{Key: 'A', Label: "Welcome the households", Disabled: r.Status != civic.Waiting},
		{Key: 'R', Label: "Refuse settlement", Disabled: r.Status != civic.Waiting},
		{Key: 'P', Label: "Parley and offer safe settlement", Disabled: r.Status != civic.LocalRebels},
		{Key: 'B', Label: "Back"},
	}
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: r.Source,
		Info: []string{fmt.Sprintf("%d households · %s", r.Households, r.Status), "Cost  " + civicGoods(r.Cost())}, Items: items, Theme: screen.Amber})
	if err != nil || i < 0 || items[i].Key == 'B' {
		return world.CivicCommand{}, err
	}
	action := map[byte]string{'A': "admit", 'R': "refuse", 'P': "parley_rebels"}
	return world.CivicCommand{Action: action[items[i].Key], Community: r.ID}, nil
}
