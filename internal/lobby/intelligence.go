package lobby

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
func integerField(label string, n int) operatorField {
	return operatorField{label, strconv.Itoa(n), 10}
}
func numeric(fields []string) string {
	for _, v := range fields {
		if n, err := strconv.Atoi(v); err != nil || n < 0 {
			return "Enter a nonnegative whole number."
		}
	}
	return ""
}
func adminResult(err error, success string) (string, error) {
	var remote *world.RemoteError
	if errors.As(err, &remote) {
		return remote.Message, nil
	}
	return success, err
}

func runIntelligence(ctx context.Context, t *door.Session, c *world.Client, id string, bg func(image.Point) image.Image) error {
	notice := ""
	for {
		q := world.InferenceRequest{WorldID: id}
		v, err := c.Inference(ctx, q)
		if err != nil {
			return err
		}
		p, u := v.Policy, v.Usage
		endpoint := v.Endpoint
		if !v.Configured {
			endpoint = "Check the worker’s REALMS_LLM_BASE_URL, API and credentials."
		}
		info := []string{notice, endpoint, fmt.Sprintf("%s · %d requests · %d generated · %d fallback", u.Day, u.Requests, u.Generated, u.Fallback), fmt.Sprintf("%d input · %d output tokens", u.Input, u.Output)}
		i, err := socialChoice(t, "NPC Intelligence", v.Provider+" · "+p.Model, info, []screen.Item{
			{Label: "Behavior and memory", Detail: "Inspect the cast, edit goals and review decisions."},
			{Label: "Dialogue · " + onOff(p.Enabled), Detail: "When enabled, conversations may be sent to this provider."},
			{Label: "Letter drafts · " + onOff(p.Background), Detail: "Allow background generation for replies to player letters."},
			{Label: "Model and timeout", Detail: fmt.Sprintf("%s · %ds", p.Model, p.Timeout)},
			{Label: "Daily limits", Detail: fmt.Sprintf("%d requests · %d input · %d output tokens", p.Requests, p.Input, p.Output)},
			{Label: "API · " + string(p.API), Detail: "Choose the request format for this realm. The endpoint and key stay on the worker."},
			{Label: "Test provider", Detail: "Send one budgeted test even when dialogue is off."},
		}, nil)
		if err != nil || i < 0 {
			return err
		}
		notice = ""
		switch i {
		case 0:
			if err = manageProfiles(ctx, t, c, id, bg); err != nil {
				return err
			}
			continue
		case 1:
			p.Enabled = !p.Enabled
		case 2:
			p.Background = !p.Background
		case 3:
			values, save, err := editOperatorForm(t, bg, operatorForm{Title: "Dialogue model", Fields: []operatorField{{"Model", p.Model, 120}, integerField("Timeout (1–8 seconds)", p.Timeout)}, Validate: func(v []string) string {
				n, e := strconv.Atoi(v[1])
				if e != nil || n < 1 || n > 8 {
					return "Timeout must be 1–8 seconds."
				}
				return ""
			}})
			if err != nil {
				return err
			}
			if !save {
				continue
			}
			p.Model = values[0]
			p.Timeout, _ = strconv.Atoi(values[1])
		case 4:
			values, save, err := editOperatorForm(t, bg, operatorForm{Title: "Budget per board day", Fields: []operatorField{integerField("Requests", p.Requests), integerField("Input tokens", p.Input), integerField("Output tokens", p.Output)}, Help: []string{"Zero stops requests. Built-in dialogue remains available."}, Validate: numeric})
			if err != nil {
				return err
			}
			if !save {
				continue
			}
			p.Requests, _ = strconv.Atoi(values[0])
			p.Input, _ = strconv.Atoi(values[1])
			p.Output, _ = strconv.Atoi(values[2])
		case 5:
			items := make([]screen.Item, len(v.APIs))
			for i, api := range v.APIs {
				items[i] = screen.Item{Label: string(api), Detail: "Use " + string(api) + " with " + v.Provider + "."}
			}
			j, err := socialChoice(t, "Dialogue API", v.Provider, []string{endpoint, "Save the protocol, then use Test provider to try it."}, items, nil)
			if err != nil {
				return err
			}
			if j < 0 {
				continue
			}
			p.API = v.APIs[j]
		case 6:
			yes, err := confirmAdventure(t, t.GetKey, "Test provider", "Send a "+string(p.API)+" test greeting and spend one request?", false)
			if err != nil {
				return err
			}
			if !yes {
				continue
			}
			q.Test = true
		}
		if !q.Test {
			q.Policy = &p
		}
		saved, err := c.Inference(ctx, q)
		notice, err = adminResult(err, "Policy saved.")
		if err != nil {
			return err
		}
		if saved.Result != "" {
			notice = saved.Result
		}
	}
}

func manageProfiles(ctx context.Context, t *door.Session, c *world.Client, id string, bg func(image.Point) image.Image) error {
	cast, err := c.OperatorNPCs(ctx, world.NPCQuery{WorldID: id})
	if err != nil {
		return err
	}
	pics, err := npcPictures()
	if err != nil {
		return err
	}
	for {
		var items []screen.Item
		for _, n := range cast.NPCs {
			items = append(items, screen.Item{Label: n.Name, Detail: n.SiteName + " · " + strings.Join(n.Quests, " · ")})
		}
		i, err := socialChoice(t, "People of the March", "Behavior, memory and news", nil, items, func(item screen.Item) image.Image {
			k := int(item.Key) - '1'
			if k < 0 || k >= len(items) {
				return nil
			}
			return pics[portraitID(cast.NPCs[k].ID)].Portrait
		})
		if err != nil || i < 0 {
			return err
		}
		n := cast.NPCs[i]
		if err = manageProfile(ctx, t, c, id, n, bg, func(screen.Item) image.Image { return pics[portraitID(n.ID)].Portrait }); err != nil {
			return err
		}
	}
}
func manageProfile(ctx context.Context, t *door.Session, c *world.Client, id string, n world.OperatorNPC, bg func(image.Point) image.Image, art adventureArtwork) error {
	notice := ""
	for {
		q := world.SocialRequest{WorldID: id, SocialQuery: world.SocialQuery{NPC: n.ID}}
		v, err := c.Social(ctx, q)
		if err != nil {
			return err
		}
		p := v.Profiles[0]
		i, err := socialChoice(t, n.Name, n.ID+" · "+n.SiteName, []string{notice, p.Voice, p.Goal}, []screen.Item{
			{Label: "Voice and goal"}, {Label: "Mode · " + p.Mode}, {Label: "Dialogue · " + p.Engine},
			{Label: "Letters · " + onOff(p.Mail)}, {Label: "Friend and discretion", Detail: fmt.Sprintf("Friend %s · social %d · discreet %d", p.Friend, p.Sociability, p.Discretion)},
			{Label: fmt.Sprintf("Relationships (%d)", len(v.Bonds)), Detail: "Review notes, decisions and promises."},
			{Label: fmt.Sprintf("Rumors (%d)", len(v.News)), Detail: "See sources or introduce public news."},
		}, art)
		if err != nil || i < 0 {
			return err
		}
		notice = ""
		switch i {
		case 0:
			values, save, err := editOperatorForm(t, bg, operatorForm{Title: n.Name, Fields: []operatorField{{"Voice", p.Voice, 128}, {"Goal", p.Goal, 160}}})
			if err != nil {
				return err
			}
			if !save {
				continue
			}
			p.Voice, p.Goal = values[0], values[1]
		case 1, 2:
			options := []string{"scripted", "reactive", "autonomous"}
			if i == 2 {
				options = []string{"inherit", "builtin", "llm"}
			}
			var rows []screen.Item
			for _, label := range options {
				rows = append(rows, screen.Item{Label: label})
			}
			j, err := socialChoice(t, n.Name, "Choose behavior", []string{"Realm limits apply to every NPC."}, rows, art)
			if err != nil {
				return err
			}
			if j < 0 {
				continue
			}
			if i == 1 {
				p.Mode = options[j]
			} else {
				p.Engine = options[j]
			}
		case 3:
			p.Mail = !p.Mail
		case 4:
			values, save, err := editOperatorForm(t, bg, operatorForm{Title: "Sharing news", Fields: []operatorField{{"Friend NPC ID", p.Friend, 64}, integerField("Sociability", p.Sociability), integerField("Discretion", p.Discretion)}, Help: []string{"Scores range from 0 to 100. Leave friend blank to stop sharing."}, Validate: func(v []string) string { return numeric(v[1:]) }})
			if err != nil {
				return err
			}
			if !save {
				continue
			}
			p.Friend = values[0]
			p.Sociability, _ = strconv.Atoi(values[1])
			p.Discretion, _ = strconv.Atoi(values[2])
		case 5:
			var rows []screen.Item
			for _, b := range v.Bonds {
				rows = append(rows, screen.Item{Label: b.Ruler, Detail: fmt.Sprintf("Trust %d · respect %d · fear %d · resentment %d. %s", b.Trust, b.Respect, b.Fear, b.Resentment, b.Promise)})
			}
			j, err := socialChoice(t, n.Name, "Relationships by ruler", nil, rows, art)
			if err != nil {
				return err
			}
			if j < 0 {
				continue
			}
			q.Ruler = v.Bonds[j].Ruler
			if err = manageMemory(ctx, t, c, q, bg); err != nil {
				return err
			}
			continue
		case 6:
			rows := []screen.Item{{Label: "Seed a rumor", Detail: "This story may reach other NPCs and rulers."}}
			for _, r := range v.News {
				rows = append(rows, screen.Item{Label: r.From, Detail: fmt.Sprintf("%s · %d hops · %s", r.Day, r.Hops, r.Text)})
			}
			j, err := socialChoice(t, n.Name, "Rumors", nil, rows, art)
			if err != nil {
				return err
			}
			if j != 0 {
				continue
			}
			values, save, err := editOperatorForm(t, bg, operatorForm{Title: "Seed a public rumor", Fields: []operatorField{{"Story", "", 180}}})
			if err != nil {
				return err
			}
			if !save {
				continue
			}
			q.Seed = &world.NewsSeed{NPC: n.ID, Text: values[0]}
		}
		if q.Seed == nil {
			q.Profile = &p
		}
		_, err = c.Social(ctx, q)
		notice, err = adminResult(err, "Saved.")
		if err != nil {
			return err
		}
	}
}

func manageMemory(ctx context.Context, t *door.Session, c *world.Client, q world.SocialRequest, bg func(image.Point) image.Image) error {
	notice := ""
	for {
		v, err := c.Social(ctx, q)
		if err != nil {
			return err
		}
		b := v.Bonds[0]
		items := []screen.Item{{Label: "Add memory"}, {Label: "Decisions", Detail: v.Preview.Action + " · " + v.Preview.Reason}, {Label: "Consolidate", Detail: "Keep pinned notes and up to eight notes total where possible."}}
		for _, m := range b.Notes {
			label := m.Source
			if m.Pinned {
				label = "★ " + label
			}
			items = append(items, screen.Item{Label: label, Detail: m.Day + " · " + m.Text})
		}
		i, err := socialChoice(t, "Memory", q.NPC+" · "+q.Ruler, []string{notice, b.Promise}, items, nil)
		if err != nil || i < 0 {
			return err
		}
		change := world.MemoryChange{NPC: q.NPC, Ruler: q.Ruler, Revision: b.Revision, Operation: "add"}
		switch i {
		case 0:
		case 1:
			var rows []screen.Item
			for j := len(b.History) - 1; j >= 0; j-- {
				d := b.History[j]
				rows = append(rows, screen.Item{Label: d.Action, Detail: d.Day + " · " + d.Reason + " · " + d.Text})
			}
			_, err = socialChoice(t, "Decisions", "Next · "+v.Preview.Action+" · "+v.Preview.Reason, nil, rows, nil)
			if err != nil {
				return err
			}
			continue
		case 2:
			yes, err := confirmAdventure(t, t.GetKey, "Consolidate", "Forget older unpinned notes?", false)
			if err != nil {
				return err
			}
			if !yes {
				continue
			}
			change.Operation = "consolidate"
		default:
			m := b.Notes[i-3]
			pin := "pin"
			if m.Pinned {
				pin = "unpin"
			}
			j, err := socialChoice(t, "Edit memory", m.Source, []string{m.Text}, []screen.Item{{Label: "Edit"}, {Label: pin}, {Label: "Forget"}}, nil)
			if err != nil {
				return err
			}
			if j < 0 {
				continue
			}
			change.ID = m.ID
			change.Operation = []string{"edit", pin, "forget"}[j]
			change.Text = m.Text
		}
		if change.Operation == "edit" || change.Operation == "add" {
			values, save, err := editOperatorForm(t, bg, operatorForm{Title: "Working memory", Fields: []operatorField{{"Note", change.Text, 220}}})
			if err != nil {
				return err
			}
			if !save {
				continue
			}
			change.Text = values[0]
		}
		update := q
		update.Change = &change
		_, err = c.Social(ctx, update)
		notice, err = adminResult(err, "Memory updated.")
		if err != nil {
			return err
		}
	}
}
