package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/world"
)

func manageSieges(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	doorsound.Scene("war")
	var notice string
	for {
		view, err := client.Sieges(ctx, scope)
		if err != nil {
			return err
		}
		items := []screen.Item{}
		cases, targets := view.Sieges[:min(8, len(view.Sieges))], view.Targets[:min(8, len(view.Targets))]
		for i, st := range cases {
			detail := fmt.Sprintf("%d of %d supplied hours · %s", int(st.Elapsed/time.Hour), int(st.Required/time.Hour), st.Phase)
			items = append(items, screen.Item{Key: byte('1' + i), Label: st.Town, Detail: detail})
		}
		for i, target := range targets {
			items = append(items, screen.Item{Key: byte('A' + i), Label: "Declare at " + target.Name,
				Detail: fmt.Sprintf("%s · %d supplied days required", target.Army, view.DefaultDays)})
		}
		items = append(items, screen.Item{Key: 'O', Label: "Occupation and refugees"}, screen.Item{Key: 'X', Label: "Back"})
		var info []string
		if notice != "" {
			info = append(info, notice)
		}
		for _, occupied := range view.Conquests {
			if occupied.Controller == scope.RulerID {
				info = append(info, occupied.Name+" held · "+civicGoods(occupied.Stores))
			}
		}
		i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: "Sieges and holdings", Items: items, Info: info, Theme: screen.Amber})
		if err != nil || i < 0 || items[i].Key == 'X' {
			return err
		}
		if items[i].Key == 'O' {
			if err := manageCivic(ctx, terminal, client, scope); err != nil {
				return err
			}
			continue
		}
		if i < len(cases) {
			notice, err = showSiege(ctx, terminal, client, scope, cases[i])
			if err != nil {
				return err
			}
			continue
		}
		target := targets[i-len(cases)]
		confirm := []screen.Item{{Key: 'D', Label: "Declare siege"}, {Key: 'B', Label: "Back"}}
		pick, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: target.Name,
			Info:  []string{"One grain per formation funds one day. Your adventurers can leave the army at its camp."},
			Items: confirm, Theme: screen.Amber, Default: 1})
		if err != nil {
			return err
		}
		if pick != 0 {
			continue
		}
		_, err = client.OrderSiege(ctx, world.SiegeOrder{Scope: scope, CommandID: rand.Text(), Order: world.SiegeCommand{
			Directive: "declare", Army: target.Army, Origin: target.Origin, Target: target.Ruler.ID}})
		doorsound.Result(err, "siege-bell")
		if err != nil {
			if msg, ok := siegeRefusal(err); ok {
				notice = msg
				continue
			}
			return err
		}
		notice = "The army is maintaining the siege."
	}
}

func showSiege(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, st world.SiegeProjection) (string, error) {
	info := []string{fmt.Sprintf("Camp %d,%d · %d formations · %d grain", st.Camp.Q, st.Camp.R, st.Formations, st.Grain),
		fmt.Sprintf("%d of %d supplied hours", int(st.Elapsed/time.Hour), int(st.Required/time.Hour))}
	if !st.EarliestAssault.IsZero() {
		info = append(info, "Earliest with continued supply  "+st.EarliestAssault.Format("Jan 2 15:04 MST"))
	}
	isOwner := st.Attacker == scope.RulerID
	items := []screen.Item{
		{Key: 'S', Label: "Send a grain wagon", Disabled: !isOwner || !st.Active() || st.Phase == siege.Storming || st.Phase == siege.Relief},
		{Key: 'A', Label: "Storm with formations", Disabled: !isOwner || st.Phase != siege.Ready},
		{Key: 'H', Label: "Storm and field the company if present", Disabled: !isOwner || st.Phase != siege.Ready},
		{Key: 'L', Label: "Lift the siege", Disabled: !isOwner || !st.Active() || st.Phase == siege.Storming || st.Phase == siege.Relief},
		{Key: 'F', Label: "View the engagement", Disabled: st.Battle == ""},
		{Key: 'B', Label: "Back"},
	}
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: st.Town, Info: info, Items: items, Theme: screen.Amber})
	if err != nil || i < 0 || items[i].Key == 'B' {
		return "", err
	}
	switch items[i].Key {
	case 'F':
		return "", playFieldBattle(ctx, terminal, client, scope, st.Battle)
	case 'S':
		return sendSiegeGrain(ctx, terminal, client, scope, st)
	}
	order := world.SiegeCommand{Directive: "storm", ID: st.ID, Heroes: items[i].Key == 'H'}
	if items[i].Key == 'L' {
		order.Directive = "lift"
	}
	out, err := client.OrderSiege(ctx, world.SiegeOrder{Scope: scope, CommandID: rand.Text(), Order: order})
	doorsound.Result(err, "siege-bell")
	if err != nil {
		if msg, ok := siegeRefusal(err); ok {
			return msg, nil
		}
		return "", err
	}
	if out.Siege.Battle != "" && order.Directive == "storm" {
		return "The assault has begun.", playFieldBattle(ctx, terminal, client, scope, out.Siege.Battle)
	}
	return "The siege order was recorded.", nil
}

func sendSiegeGrain(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, st world.SiegeProjection) (string, error) {
	view, err := client.Trade(ctx, scope)
	if err != nil {
		return "", err
	}
	var wagon string
	for _, w := range view.Wagons {
		if w.Ready(view.Home) {
			wagon = w.ID
			break
		}
	}
	if wagon == "" {
		return "The supply order needs an empty wagon at home.", nil
	}
	text, saved, err := editField(terminal, "Siege grain", []string{"Send 1 to 12 grain to the camp in " + wagon + "."}, 2)
	if err != nil || !saved {
		return "", err
	}
	grain, err := strconv.Atoi(text)
	if err != nil {
		return "Enter a whole amount of grain.", nil
	}
	_, err = client.OrderTrade(ctx, world.TradeOrder{Scope: scope, CommandID: rand.Text(), Order: world.TradeCommand{
		Directive: "supply_siege", Wagon: wagon, Site: st.ID, Grain: grain}})
	if err != nil {
		if msg, ok := siegeRefusal(err); ok {
			return msg, nil
		}
		return "", err
	}
	return "The supply wagon is on the road.", nil
}

func siegeRefusal(err error) (string, bool) {
	var remote *world.RemoteError
	if errors.As(err, &remote) && (remote.Code == "siege_order_unavailable" || remote.Code == "town_order_unavailable" || remote.Code == "trade_order_unavailable") {
		return remote.Message, true
	}
	return "", false
}
