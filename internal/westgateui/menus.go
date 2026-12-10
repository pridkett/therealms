package westgateui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func (b *board) inspect() error {
	for _, actor := range b.data.Actors {
		if actor.At != b.focus || actor.Escaped || actor.Destroyed {
			continue
		}
		bitmap, err := b.assets.portrait(actor.Kind)
		if err != nil {
			return err
		}
		if bitmap != nil {
			splash := screen.Splash{PNG: bitmap, Caption: terminalText(actor.Name), Theme: screen.Amber}
			if err := splash.Show(menuPort{b.port}, b.port.GetKey); !errors.Is(err, screen.ErrUnavailable) {
				return err
			}
		}
		info := []string{b.focusText()}
		if actor.Motive != "" {
			info = append(info, actor.Motive+".", actor.Morale+".")
		}
		if actor.Carried != nil {
			info = append(info, "Carries "+terminalText(actor.Carried.Name)+".")
		}
		_, err = screen.Choose(menuPort{b.port}, b.port.GetKey, screen.Menu{
			Title: terminalText(actor.Name), Info: info, Items: []screen.Item{{Key: 'B', Label: "Back to the pump house"}},
			Theme: screen.Amber,
		})
		return err
	}
	_, err := screen.Choose(menuPort{b.port}, b.port.GetKey, screen.Menu{
		Title: "Inspect square", Info: []string{b.focusText()}, Items: []screen.Item{{Key: 'B', Label: "Back to the pump house"}}, Default: 0,
		Theme: screen.Amber,
	})
	return err
}

func actionLabel(order expedition.Command, scene world.WestgateScene) string {
	if order.Kind == expedition.SearchMode {
		if scene.Searching {
			return "Turn search off"
		}
		return "Search mode (2 movement per step)"
	}
	if order.Kind == expedition.DisarmTrap {
		for _, actor := range scene.Actors {
			if actor.ID == order.Actor {
				return fmt.Sprintf("Disarm with %s (%+d, 1 movement)", terminalText(actor.Name), actor.DisarmBonus())
			}
		}
	}
	if order.Kind == expedition.OpenDoor {
		if scene.Exploring {
			return "Open door (1 movement)"
		}
		return "Open door (1 AP)"
	}
	if scene.Site == world.OrchardSite {
		if label := orchardActionLabel(order.Kind); label != "" {
			return label
		}
	}
	if order.Spell != "" {
		spell, _ := expedition.SpellInfo(order.Spell)
		switch order.Kind {
		case expedition.StartSpell:
			return fmt.Sprintf("Begin %s (%d AP, %d-turn cast)", spell.Name, spell.AP, spell.Turns)
		case expedition.DismissSpell:
			return "Dismiss " + spell.Name
		case expedition.ReleaseSpell:
			return "Release " + spell.Name
		case expedition.CastControl:
			for _, target := range scene.Actors {
				if target.ID == order.Target {
					return fmt.Sprintf("%s on %s (%d AP)", spell.Name, terminalText(target.Name), spell.AP)
				}
			}
		}
	}
	if order.Kind == expedition.Attack || order.Kind == expedition.FlamingShot {
		label := "Attack"
		if order.Kind == expedition.FlamingShot {
			label = "Kindled shot"
		}
		var who string
		var ap int
		for _, actor := range scene.Actors {
			if actor.ID == order.Target {
				who = terminalText(actor.Name)
			}
			if actor.ID == order.Actor && actor.Founder != nil {
				ap = actor.Founder.Weapon.AP
				if actor.Founder.Weapon.ID == string(founder.Thorn) {
					label = actor.Founder.Weapon.Name + " on"
				}
			}
		}
		if ap > 0 {
			return fmt.Sprintf("%s %s (%d AP)", label, who, ap)
		}
		return label + " " + who
	}
	label := strings.ReplaceAll(string(order.Kind), "_", " ")
	label = strings.ToUpper(label[:1]) + label[1:]
	for _, actor := range scene.Actors {
		if actor.ID == order.Target {
			return label + " " + terminalText(actor.Name)
		}
	}
	return label
}

func chooseAction(session *door.Session, scene world.WestgateScene, orders []expedition.Command) (expedition.Command, bool, error) {
	items := make([]screen.Item, 0, len(orders))
	keys := "123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for i, order := range orders[:min(len(orders), len(keys))] {
		items = append(items, screen.Item{Key: keys[i], Label: actionLabel(order, scene)})
	}
	title := "Westgate actions"
	if scene.Site == world.OrchardSite {
		title = terminalText(scene.Title) + " actions"
	} else if scene.Site == world.DuelSite {
		title = "Duel actions"
	} else if signaturePalette(scene.Site) != "" {
		title = scene.Title + " actions"
	}
	index, err := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
		Title: title, Items: items, Default: 0, Theme: screen.Amber,
	})
	if err != nil || index < 0 {
		return expedition.Command{}, false, err
	}
	return orders[index], true, nil
}

func showRoster(session *door.Session, scene world.WestgateScene) error {
	var info []string
	for _, hero := range scene.Actors {
		if hero.Team == expedition.Party {
			line := fmt.Sprintf("%s  HP %d/%d  AP %d/%d  %s",
				terminalText(hero.Name), hero.HP, hero.MaxHP, hero.AP, hero.MaxAP, hero.Condition())
			if look := hero.Founder; look != nil {
				line += fmt.Sprintf("  %s", terminalText(look.Weapon.Name))
				if look.Weapon.Ammunition != "" {
					line += fmt.Sprintf("  Ammo %d", hero.Ammunition)
				}
			}
			info = append(info, line)
		}
	}
	_, err := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
		Title: "Field party", Info: info, Items: []screen.Item{{Key: 'B', Label: "Back to the pump house"}}, Default: 0,
		Theme: screen.Amber,
	})
	return err
}

func showResult(session *door.Session, scene world.WestgateScene) error {
	outcome := scene.Result
	crossing := "Channel still flooded"
	if outcome.CrossingOpen {
		crossing = "Crossing open"
	}
	info := []string{fmt.Sprintf("Engineers safe: %d of 2", outcome.CrewSaved), crossing}
	title := "Westgate expedition report"
	if scene.Site == world.OrchardSite {
		title, info = orchardResult(scene)
	} else if scene.Site == expedition.AmbushSite {
		title = scene.Title + " report"
		switch outcome.Outcome {
		case expedition.Departed:
			info = []string{"The attackers are down. The trail is clear."}
		case expedition.Defeated:
			info = []string{"The attackers overran the company."}
		default:
			info = []string{"The company broke away from the attackers."}
		}
	} else if signaturePalette(scene.Site) != "" {
		title = scene.Title + " report"
		info = []string{fmt.Sprintf("People brought to safety: %d", outcome.CrewSaved)}
		if outcome.Outcome == expedition.Departed {
			info = append(info, "The company completed its objective.")
		}
	} else if scene.ReliefCrew {
		inspection := "Inspection lever still needs testing."
		if scene.LeverTested {
			inspection = "Inspection confirmed the gate held."
		}
		info = append(info, inspection)
	}
	if outcome.Outcome == expedition.Abandoned {
		info = append(info, "The expedition closed while disconnected. Pending loot was forfeited.")
	}
	var combat, mission founder.Experience
	for _, award := range outcome.Awards {
		combat = combat.Add(award.CombatExperience())
		mission = mission.Add(award.MissionExperience())
	}
	if combat.Numerator > 0 || mission.Numerator > 0 {
		info = append(info, fmt.Sprintf("Party XP earned: %s combat · %s mission", combat, mission))
	}
	for _, item := range outcome.Items {
		info = append(info, "Recovered: "+item.Name)
	}
	if outcome.Reprieved != "" {
		info = append(info, "A survivor wakes at the town temple.")
	}
	_, err := screen.Choose(menuPort{session}, session.GetKey, screen.Menu{
		Title: terminalText(title), Info: info, Items: []screen.Item{{Key: 'B', Label: "Back to your ruler"}}, Default: 0,
		Theme: screen.Amber,
	})
	return err
}
