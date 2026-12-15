package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
)

func portraitID(id string) string {
	switch id {
	case "keeper-halwen":
		return "orchard-keeper"
	case "westgate-sawyer":
		return "engineer"
	}
	return "orchard-pruner"
}
func peopleBackdrop(size image.Point) image.Image {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	return p.NRGBA
}

func socialChoice(t menuDisplay, title, sub string, info []string, items []screen.Item, art adventureArtwork) (int, error) {
	for i := range items {
		if items[i].Key == 0 && i < 9 {
			items[i].Key = byte('1' + i)
		}
	}
	menu := screen.Menu{Title: title, Subtitle: sub, Items: append(items, screen.Item{Key: 'B', Label: "Back"}), Info: info}
	i, err := t.chooseAdventureArt(menu, art)
	if i >= len(items) {
		i = -1
	}
	return i, err
}

func runPeople(ctx context.Context, t *door.Session, c *world.Client, scope world.Scope) error {
	pics, err := npcPictures()
	if err != nil {
		return err
	}
	for {
		v, err := c.People(ctx, scope)
		if err != nil {
			return err
		}
		var items []screen.Item
		for _, a := range v.People {
			place := fmt.Sprintf("%s (%d, %d)", a.Site, a.Hex.Q, a.Hex.R)
			if a.Nearby {
				place = "Here · " + place
			}
			items = append(items, screen.Item{Label: a.Name, Detail: place + " · " + a.Role + " · " + a.Disposition + ". " + a.Promise})
		}
		items = append(items, screen.Item{Key: 'R', Label: "Rumors", Detail: fmt.Sprintf("%d stories heard. Talk to people near you for news.", len(v.Rumors))})
		info := []string{"Visit your home town to meet the sawyer. Find the crew at the Drowned Orchard."}
		i, err := socialChoice(menuDisplay{Session: t}, "People of the March", "Meet people, keep promises and exchange letters", info, items, func(item screen.Item) image.Image {
			k := int(item.Key) - '1'
			if k < 0 || k >= len(v.People) {
				return nil
			}
			return pics[portraitID(v.People[k].ID)].Portrait
		})
		if err != nil || i < 0 {
			return err
		}
		if i == len(v.People) {
			var stories []screen.Item
			for _, r := range v.Rumors {
				who := r.To
				for _, p := range v.People {
					if p.ID == r.To {
						who = p.Name
					}
				}
				stories = append(stories, screen.Item{Label: who, Detail: r.Day + " · " + r.Text})
			}
			_, err = socialChoice(menuDisplay{Session: t}, "Rumors", "Stories heard by this ruler", nil, stories, nil)
		} else {
			err = talk(ctx, t, c, scope, v.People[i], pics)
		}
		if err != nil {
			return err
		}
	}
}

var conversationLabels = map[string]string{"ask_work": "Ask about work", "ask_rumors": "Ask for news", "say": "Speak freely", "write_letter": "Write a letter", "intimidate": "Intimidate", "apologize": "Apologize", "promise_rescue": "Promise a rescue", "request_favor": "Ask a favor", "greet": "Greet"}

func talk(ctx context.Context, t *door.Session, c *world.Client, scope world.Scope, a world.Person, pics map[string]westgateui.BestiaryArt) error {
	feedback := ""
	art := func(screen.Item) image.Image { return pics[portraitID(a.ID)].Portrait }
	for {
		var items []screen.Item
		for _, action := range a.Actions {
			items = append(items, screen.Item{Label: conversationLabels[action]})
		}
		items = append(items, screen.Item{Key: 'H', Label: "Conversation history"})
		info := []string{feedback}
		if a.Pending {
			info = append(info, "The courier has your letter. Check Messages tomorrow.")
		}
		if a.Promise != "" {
			info = append(info, "Your promise · "+a.Promise)
		}
		info = append(info, strings.Join(a.Quests, " · "))
		i, err := socialChoice(menuDisplay{Session: t}, a.Name, a.Site+" · "+a.Disposition, info, items, art)
		if err != nil || i < 0 {
			return err
		}
		if i == len(a.Actions) {
			var history []screen.Item
			for j := len(a.History) - 1; j >= 0; j-- {
				d := a.History[j]
				detail := d.Text
				if d.Message != "" {
					detail = "You · " + d.Message + "    “" + d.Text + "”"
				}
				history = append(history, screen.Item{Label: d.Day + " · " + strings.ReplaceAll(d.Action, "_", " "), Detail: detail})
			}
			if _, err = socialChoice(menuDisplay{Session: t}, a.Name, "Recent conversations", nil, history, art); err != nil {
				return err
			}
			continue
		}
		q := world.Conversation{NPC: a.ID, Revision: a.Revision, Action: a.Actions[i], CommandID: rand.Text()}
		if q.Action == "write_letter" || q.Action == "say" {
			values, save, err := editOperatorForm(menuDisplay{Session: t}, peopleBackdrop, operatorForm{Title: conversationLabels[q.Action] + " · " + a.Name, Fields: []operatorField{{Label: "Message", Limit: 180}}, Help: []string{"When enabled, the realm's dialogue provider can read your words."}, SubmitLabel: "Send"})
			if err != nil {
				return err
			}
			if !save || strings.TrimSpace(values[0]) == "" {
				continue
			}
			q.Message = values[0]
		}
		if q.Action == "intimidate" {
			yes, err := confirmAdventure(t, t.GetKey, "Intimidate", "This may cost you trust and respect. Continue?", false)
			if err != nil {
				return err
			}
			if !yes {
				continue
			}
		}
		d, err := c.Converse(ctx, world.ConversationOrder{Scope: scope, Conversation: q})
		var remote *world.RemoteError
		if errors.As(err, &remote) {
			feedback = remote.Message
		} else if err != nil {
			return err
		} else {
			feedback = d.Text
		}
		view, err := c.People(ctx, scope)
		if err != nil {
			return err
		}
		found := false
		for _, p := range view.People {
			if p.ID == a.ID {
				a = p
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
}
