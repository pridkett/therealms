package lobby

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/westgateui"
	"github.com/pridkett/therealms/world"
	imagescale "golang.org/x/image/draw"
)

func npcPictures() (map[string]westgateui.BestiaryArt, error) {
	entries, err := expedition.Bestiary()
	if err != nil {
		return nil, err
	}
	pictures := map[string]westgateui.BestiaryArt{}
	for _, e := range entries {
		if e.ID != "orchard-keeper" && e.ID != "orchard-pruner" && e.ID != "engineer" {
			continue
		}
		art, err := westgateui.LoadBestiaryArt(e, 128)
		if err != nil {
			return nil, err
		}
		pictures[e.ID] = art
	}
	return pictures, nil
}

func runOperatorNPCs(ctx context.Context, session *door.Session, c *world.Client, id string) error {
	pics, err := npcPictures()
	if err != nil {
		return err
	}
	focus := door.Key('1')
	feedback := ""
	for {
		list, err := c.OperatorNPCs(ctx, world.NPCQuery{WorldID: id})
		if err != nil {
			return err
		}
		cast := list.NPCs
		if len(cast) == 0 {
			return nil
		}
		loaded := map[door.Key]bool{}
		key, _, err := founderGraphicChoice(session, focus, func(size image.Point, k door.Key) (founderFrame, error) {
			i := int(k - '1')
			if !loaded[k] {
				detail, err := c.OperatorNPCs(ctx, world.NPCQuery{WorldID: id, ID: cast[i].ID})
				if err != nil {
					return founderFrame{}, err
				}
				cast[i] = detail.NPCs[0]
				loaded[k] = true
			}
			return paintNPCs(size, cast, i, pics, feedback), nil
		}, nil, nil)
		if errors.Is(err, screen.ErrUnavailable) {
			return nil
		}
		if err != nil || key == 'B' {
			return err
		}
		focus = key
		i := int(key - '1')
		npc := cast[i]
		values, save, err := editOperatorForm(session, func(sz image.Point) image.Image { return paintNPCs(sz, cast, i, pics, "").Image }, operatorForm{
			Title: "Rename " + npc.Name, Fields: []operatorField{{Label: "Display name", Value: npc.Name, Limit: world.MaxOperatorHeroName}},
			Help: []string{"New visits only. Existing expeditions keep their cast.", "Leave blank to restore " + npc.Original + "."},
		})
		if err != nil {
			return err
		}
		feedback = ""
		if !save {
			continue
		}
		saved, err := c.EditNPC(ctx, world.NPCEdit{WorldID: id, NPCRename: world.NPCRename{ID: npc.ID, Revision: npc.Revision, Name: values[0]}})
		var remote *world.RemoteError
		if errors.As(err, &remote) {
			feedback = remote.Message
			continue
		}
		if err != nil {
			return err
		}
		feedback = "New visits will use " + saved.Name + "."
	}
}

func paintNPCs(size image.Point, cast []world.OperatorNPC, selected int, pics map[string]westgateui.BestiaryArt, feedback string) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	u := p.u
	left, right := u(22), size.X-u(22)
	top, bottom := u(70), size.Y-u(46)
	split := left + (right-left)*28/100
	p.write(image.Rect(left, u(12), right, u(53)), "Administration  ·  Edit NPCs", 25, true, founderPaper, false)
	paintFounderRule(p, left, right, u(56))
	frame := founderFrame{Image: p.NRGBA, text: []string{"Edit NPCs"}}
	slot := (bottom - top) / len(cast)
	var portrait image.Image
	for i, npc := range cast {
		key := door.Key('1' + i)
		box := image.Rect(left, top+i*slot, split, top+(i+1)*slot-u(4))
		paper, edge, ink := founderPanel, founderLine, founderPaper
		pic := pics[portraitID(npc.ID)]
		if i == selected {
			paper, edge, ink = founderFocus, founderGold, founderGold
			portrait = pic.Portrait
		}
		p.panel(box, paper, edge)
		icon := box.Inset(u(4))
		icon.Max.X = icon.Min.X + min(icon.Dy(), u(45))
		if pic.Standing != nil {
			p.illustration(icon, pic.Standing, imagescale.ApproxBiLinear)
		}
		p.write(image.Rect(icon.Max.X, box.Min.Y, box.Max.X-u(4), box.Max.Y), fmt.Sprintf("%c  %s", key, npc.Name), 14, true, ink, false)
		frame.order = append(frame.order, key)
		frame.controls = append(frame.controls, founderControl{box: box, focus: key, action: key})
		frame.text = append(frame.text, npc.Name)
	}
	npc := cast[selected]
	box := image.Rect(split+u(12), top, right, bottom)
	paintFounderPanel(p, box)
	in := box.Inset(u(14))
	w := min(in.Dx()*36/100, in.Dy()*2/3)
	rect := image.Rect(in.Min.X, in.Min.Y, in.Min.X+w, in.Min.Y+w*3/2)
	if portrait != nil {
		p.illustration(rect, portrait, imagescale.CatmullRom)
	}
	paintFounderEdge(p, rect, founderBrass)
	x, y := rect.Max.X+u(14), in.Min.Y
	line := func(text string, h, pt int, title bool) {
		ink := founderPaper
		if title {
			ink = founderGold
		}
		p.write(image.Rect(x, y, in.Max.X, y+u(h)), text, pt, title, ink, false)
		frame.text = append(frame.text, text)
		y += u(h)
	}
	line(npc.Name, 31, 22, true)
	line(npc.Role+"  ·  "+npc.Faction, 22, 14, false)
	line(npc.SiteName, 28, 16, true)
	if npc.ID == "westgate-sawyer" {
		line("Travels to each ruler’s home", 22, 14, false)
	} else {
		line(fmt.Sprintf("Hex (%d, %d)  ·  Post (%d, %d)", npc.Hex.Q, npc.Hex.R, npc.Post.X, npc.Post.Y), 22, 14, false)
	}
	line("Quests", 27, 16, true)
	for _, quest := range npc.Quests {
		line(quest, 21, 14, false)
	}
	line(fmt.Sprintf("Active visits  ·  %d", len(npc.Instances)), 27, 16, true)
	for j, a := range npc.Instances {
		if y+u(21) > in.Max.Y {
			break
		}
		label := fmt.Sprintf("%s  ·  (%d, %d)", a.RulerID, a.At.X, a.At.Y)
		if j < len(npc.Instances)-1 && y+u(42) > in.Max.Y {
			label = fmt.Sprintf("%d more in operator MCP", len(npc.Instances)-j)
		}
		line(label, 21, 13, false)
	}
	if strings.TrimSpace(feedback) == "" {
		feedback = "Arrows to inspect  ·  Enter or click to rename  ·  Esc to return"
	}
	frame.text = append(frame.text, feedback)
	p.write(image.Rect(left, bottom+u(4), right, size.Y-u(9)), feedback, 14, false, founderMuted, false)
	return frame
}
