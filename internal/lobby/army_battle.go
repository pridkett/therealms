package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func fieldBattleMenu(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope) error {
	doorsound.Scene("war")
	for {
		view, err := client.FieldBattles(ctx, scope)
		if err != nil {
			return err
		}
		// The current battles are shown ahead of the saved results and targets.
		battles, targets := view.Battles[:min(8, len(view.Battles))], view.Targets[:min(8, len(view.Targets))]
		items := make([]screen.Item, 0, len(battles)+len(targets)+1)
		for i, battle := range battles {
			status := fmt.Sprintf("Round %d · %s turn", battle.Scene.Round, battle.Scene.Active)
			if battle.Scene.Winner != "" {
				status = "Won by the " + string(battle.Scene.Winner)
			}
			items = append(items, screen.Item{Key: byte('1' + i), Label: fmt.Sprintf("Battle at %d,%d", battle.At.Q, battle.At.R), Detail: status})
		}
		for i, target := range targets {
			items = append(items, screen.Item{Key: byte('A' + i), Label: "Engage " + target.Ruler.Name,
				Detail: fmt.Sprintf("%s faces %s at %d,%d", target.OwnArmy, target.Army, target.At.Q, target.At.R)})
		}
		items = append(items, screen.Item{Key: 'X', Label: "Back"})
		i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: "Field battles", Items: items, Theme: screen.Amber})
		if err != nil || i < 0 || items[i].Key == 'X' {
			return err
		}
		if i < len(battles) {
			if err := playFieldBattle(ctx, terminal, client, scope, battles[i].ID); err != nil {
				return err
			}
			continue
		}
		target := targets[i-len(battles)]
		choices := []screen.Item{{Key: 'H', Label: "Engage with my company if present"},
			{Key: 'A', Label: "Engage with formations only"}, {Key: 'B', Label: "Back"}}
		pick, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
			Title: "Order the engagement", Items: choices, Theme: screen.Amber,
		})
		if err != nil {
			return err
		}
		if pick < 0 || choices[pick].Key == 'B' {
			continue
		}
		out, err := client.StartFieldBattle(ctx, world.FieldBattleStart{Scope: scope, CommandID: rand.Text(),
			Army: target.OwnArmy, Target: target.Army, Opponent: target.Ruler.ID, Heroes: choices[pick].Key == 'H'})
		if err != nil {
			var remote *world.RemoteError
			if errors.As(err, &remote) && remote.Code == "field_order_unavailable" {
				_, err = chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: "Field battles",
					Info: []string{remote.Message}, Items: []screen.Item{{Key: 'B', Label: "Back"}}, Theme: screen.Amber})
				if err == nil {
					continue
				}
			}
			return err
		}
		if err := playFieldBattle(ctx, terminal, client, scope, out.Battle.ID); err != nil {
			return err
		}
	}
}

func playFieldBattle(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, id string) error {
	doorsound.Scene("war")
	var notice string
	for {
		view, err := client.FieldBattles(ctx, scope)
		if err != nil {
			return err
		}
		var current world.FieldBattle
		for _, battle := range view.Battles {
			if battle.ID == id {
				current = battle
				break
			}
		}
		if current.ID == "" {
			return nil
		}
		sc := current.Scene
		items := []screen.Item{{Key: 'P', Label: "Choose a piece", Disabled: sc.Controller() != scope.RulerID || sc.Winner != ""},
			{Key: 'E', Label: "End your side's turn", Disabled: sc.Controller() != scope.RulerID || sc.Winner != ""},
			{Key: 'W', Label: "Withdraw", Disabled: sc.Controller() != scope.RulerID || sc.Winner != ""},
			{Key: 'R', Label: "Refresh"}, {Key: 'B', Label: "Back"}}
		info := renderField(sc, scope.RulerID)
		if notice != "" {
			info = append(info, notice)
		}
		if len(sc.Events) > 0 {
			info = append(info, sc.Events[len(sc.Events)-1].Text)
		}
		title := fmt.Sprintf("%s battlefield · %s turn", sc.Terrain, sc.Active)
		if sc.Winner != "" {
			title = "Field won by the " + string(sc.Winner)
		}
		i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: title,
			Info: info, Items: items, Theme: screen.Amber})
		if err != nil || i < 0 || items[i].Key == 'B' {
			return err
		}
		var order armybattle.Order
		switch items[i].Key {
		case 'P':
			order, err = chooseFieldPiece(terminal, sc, scope.RulerID)
			if err != nil {
				return err
			}
		case 'E':
			order.Action = armybattle.End
		case 'W':
			order.Action = armybattle.Retreat
		}
		if order.Action == "" {
			continue
		}
		_, err = client.OrderFieldBattle(ctx, world.FieldBattleOrder{Scope: scope, CommandID: rand.Text(),
			Battle: id, Revision: current.Revision, Order: order})
		doorsound.Result(err, "war-horn")
		var remote *world.RemoteError
		switch {
		case err == nil:
			notice = ""
		case errors.As(err, &remote) && remote.Code == "field_order_unavailable":
			notice = remote.Message
		default:
			return err
		}
	}
}

func renderField(sc armybattle.State, ruler string) []string {
	lines := []string{"   012345678901"}
	for y, row := range sc.Board {
		var line strings.Builder
		fmt.Fprintf(&line, "%d  ", y)
		for x, cell := range row {
			icon := cell.Symbol
			for _, piece := range sc.Pieces {
				if piece.HP <= 0 || piece.At != (armybattle.Point{X: x, Y: y}) {
					continue
				}
				icon = "H"
				if piece.Hero == nil {
					icon = string(piece.Unit[0])
					if piece.Unit == "scouts" {
						icon = "C"
					}
				}
				if piece.Owner == ruler {
					icon = strings.ToUpper(icon)
				} else {
					icon = strings.ToLower(icon)
				}
				break
			}
			line.WriteString(icon)
		}
		lines = append(lines, line.String())
	}
	return append(lines, "Uppercase yours · H hero · S spears · B bows · C scouts · Y woods · ^ hill · ~ water")
}

func chooseFieldPiece(terminal *door.Session, scene armybattle.State, ruler string) (armybattle.Order, error) {
	var pieces []armybattle.Piece
	for _, p := range scene.Pieces {
		if p.Owner == ruler && p.HP > 0 {
			pieces = append(pieces, p)
		}
	}
	piece, selected, err := selectFieldPiece(terminal, "Your units", pieces)
	if err != nil || !selected {
		return armybattle.Order{}, err
	}
	options := []screen.Item{{Key: 'M', Label: "Move one square"}, {Key: 'A', Label: "Attack"},
		{Key: 'O', Label: "Open the town gate", Disabled: scene.Assault == nil || scene.Assault.Opened || piece.Side != armybattle.Attacker},
		{Key: 'G', Label: "Guard with remaining AP"},
		{Key: 'F', Label: "Prepare Fireball", Disabled: piece.Hero == nil || piece.Hero.Fires == 0},
		{Key: 'C', Label: "Cure one ally", Disabled: piece.Hero == nil || piece.Hero.Cures == 0},
		{Key: 'B', Label: "Back"}}
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: piece.Name,
		Info:  []string{fmt.Sprintf("%d/%d HP · %d AP · at %d,%d", piece.HP, piece.MaxHP, piece.AP, piece.At.X, piece.At.Y)},
		Items: options, Theme: screen.Amber})
	if err != nil || i < 0 || options[i].Key == 'B' {
		return armybattle.Order{}, err
	}
	out := armybattle.Order{Actor: piece.ID}
	switch options[i].Key {
	case 'G':
		out.Action = armybattle.Guard
	case 'O':
		out.Action = armybattle.OpenGate
	case 'A', 'C':
		friend := options[i].Key == 'C'
		var choices []armybattle.Piece
		for _, p := range scene.Pieces {
			if (p.Owner == ruler) == friend && (p.HP > 0 || friend && p.Hero != nil && p.HP > -10) {
				choices = append(choices, p)
			}
		}
		target, selected, err := selectFieldPiece(terminal, "Target", choices)
		if err != nil || !selected {
			return armybattle.Order{}, err
		}
		out.Target, out.Action = target.ID, armybattle.Attack
		if friend {
			out.Action, out.Spell = armybattle.Cast, armybattle.Cure
		}
	case 'M', 'F':
		raw, saved, err := editField(terminal, "Target square", []string{"Enter the x,y coordinates on the tactical board."}, 12)
		if err != nil || !saved {
			return armybattle.Order{}, err
		}
		if path, ok := parseWagonPath(travel.Hex{}, raw); ok && len(path) == 2 {
			out.To = armybattle.Point{X: path[1].Q, Y: path[1].R}
		} else {
			return armybattle.Order{}, nil
		}
		out.Action = armybattle.Move
		if options[i].Key == 'F' {
			out.Action, out.Spell = armybattle.Cast, armybattle.Fireball
		}
	}
	return out, nil
}

func selectFieldPiece(terminal *door.Session, title string, pieces []armybattle.Piece) (armybattle.Piece, bool, error) {
	const keys = "123456789ABC"
	items := make([]screen.Item, 0, len(pieces)+1)
	for i, piece := range pieces[:min(len(pieces), len(keys))] {
		detail := fmt.Sprintf("at %d,%d · %d HP · %d AP", piece.At.X, piece.At.Y, piece.HP, piece.AP)
		if piece.Hero == nil {
			detail += fmt.Sprintf(" · %d figures", piece.Figures())
		}
		items = append(items, screen.Item{Key: keys[i], Label: piece.Name, Detail: detail})
	}
	items = append(items, screen.Item{Key: 'X', Label: "Back"})
	i, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{Title: title,
		Items: items, Theme: screen.Amber})
	if err != nil || i < 0 || items[i].Key == 'X' {
		return armybattle.Piece{}, false, err
	}
	return pieces[i], true, nil
}
