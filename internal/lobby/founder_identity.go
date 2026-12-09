package lobby

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/westgateui"
	imagescale "golang.org/x/image/draw"
)

type identityImages struct {
	portrait, battle image.Image
}

func renderIdentityImages(visual founder.VisualIdentity) (identityImages, error) {
	portrait, err := westgateui.DetailedFounderPortrait(visual)
	if err != nil {
		return identityImages{}, err
	}
	art, err := png.Decode(bytes.NewReader(portrait))
	if err != nil {
		return identityImages{}, err
	}
	battle, err := westgateui.FounderBattleIcon(visual)
	if err != nil {
		return identityImages{}, err
	}
	return identityImages{portrait: art, battle: battle}, nil
}

type identityChoice struct {
	value, label string
	detail       string
	look         founder.VisualIdentity
}

type identityRow struct {
	key        door.Key
	label      string
	detail     string
	isSelected bool
}

func (e *founderEditor) pickAncestry(visual founder.VisualIdentity) (founder.Ancestry, bool, error) {
	catalog, err := e.client.FounderCatalog(e.ctx)
	if err != nil {
		return "", false, err
	}
	ancestries := catalog.Ancestries
	if len(ancestries) == 0 {
		// Older workers omit the ancestry field and offer the built-in list.
		ancestries = founder.Ancestries()
	}
	options := make([]identityChoice, 0, len(ancestries))
	for _, ancestry := range ancestries {
		preview := visual
		preview.Ancestry = ancestry.ID
		options = append(options, identityChoice{string(ancestry.ID), ancestry.ID.Label(), strings.Join(ancestry.RuleTraits, ", "), preview})
	}
	choice, err := e.chooseIdentity("Ancestry", "Choose an ancestry", "Hover or use arrows to preview with the selected gender.", options, string(visual.Ancestry))
	return founder.Ancestry(choice), choice != "" && founder.Ancestry(choice) != visual.Ancestry, err
}

func (e *founderEditor) pickGender(visual founder.VisualIdentity) (founder.Gender, bool, error) {
	var options []identityChoice
	for _, gender := range []founder.Gender{founder.Female, founder.Male} {
		preview := visual
		preview.Gender = gender
		options = append(options, identityChoice{string(gender), gender.Label(), visual.Ancestry.Label(), preview})
	}
	choice, err := e.chooseIdentity("Gender", "Choose a gender", "This selection follows the adventurer into ancestry previews.", options, string(visual.Gender.Effective()))
	return founder.Gender(choice), choice != "", err
}

func (e *founderEditor) chooseIdentity(title, heading, guidance string, options []identityChoice, previous string) (string, error) {
	selected := max(0, slices.IndexFunc(options, func(choice identityChoice) bool { return choice.value == previous }))
	shown := selected
	preview := make(map[int]identityImages)
	rows := make([]identityRow, 0, len(options)+1)
	for i, choice := range options {
		rows = append(rows, identityRow{key: door.Key('1' + i), label: choice.label, isSelected: i == selected})
	}
	rows = append(rows, identityRow{key: 'B', label: "Back"})
	key, _, err := chooseFounderCanvas(e.terminal, door.Key('1'+selected), image.Pt(20, 8), func(size image.Point, focus door.Key) (founderFrame, error) {
		if focus >= '1' && focus < door.Key('1'+len(options)) {
			shown = int(focus - '1')
		}
		look, loaded := preview[shown]
		if !loaded {
			var err error
			look, err = renderIdentityImages(options[shown].look)
			if err != nil {
				return founderFrame{}, err
			}
			preview[shown] = look
		}
		item := options[shown]
		return paintIdentityPicker(size, rows, title, heading, guidance, item.detail, item.look, look, focus), nil
	}, nil, nil)
	if errors.Is(err, screen.ErrUnavailable) {
		e.message = "Enlarge the terminal to see the character preview."
		return "", nil
	}
	if err != nil || key < '1' || key >= door.Key('1'+len(options)) {
		return "", err
	}
	return options[key-'1'].value, nil
}

func (e *founderEditor) pickAppearance(visual founder.VisualIdentity) (founder.Appearance, bool, error) {
	original := visual.Appearance
	starting := original.Normalized()
	visual.Appearance = starting
	focus := door.Key('F')
	for {
		var images identityImages
		key, _, err := chooseFounderCanvas(e.terminal, focus, image.Pt(20, 8), func(size image.Point, focus door.Key) (founderFrame, error) {
			if images.portrait == nil {
				var err error
				images, err = renderIdentityImages(visual)
				if err != nil {
					return founderFrame{}, err
				}
			}
			return paintIdentityPicker(size, appearanceRows(visual.Appearance), "Appearance", "Customize appearance", "Preview face, hair, and clothing in both views.", "", visual, images, focus), nil
		}, func(key, _ door.Key) door.Key {
			if key == door.KeyEsc || key == 'Q' {
				return 'Z'
			}
			return 0
		}, func(action, focus door.Key) (door.Key, bool, error) {
			if action == 'S' {
				visual.Appearance.Scar = !visual.Appearance.Scar
				images = identityImages{}
				return 'S', true, nil
			}
			return focus, false, nil
		})
		if errors.Is(err, screen.ErrUnavailable) {
			e.message = "Enlarge the terminal to customize appearance."
			return original, false, nil
		}
		if err != nil || key == 'Z' || key == 0 {
			return original, false, err
		}
		if key == 'B' {
			if visual.Appearance == starting {
				return original, false, nil
			}
			return visual.Appearance, true, nil
		}
		focus = key
		title, choices, field := appearanceOptions(&visual.Appearance, key)
		if field == nil {
			continue
		}
		current := *field
		if current == "" {
			current = "natural"
		}
		var options []identityChoice
		for _, choice := range choices {
			look := visual
			_, _, candidate := appearanceOptions(&look.Appearance, key)
			*candidate = choice
			options = append(options, identityChoice{value: choice, label: titleWord(choice), look: look})
		}
		choice, err := e.chooseIdentity(title, "Choose "+strings.ToLower(title), "Hover or use arrows to preview before choosing.", options, current)
		if err != nil {
			return original, false, err
		}
		if choice != "" && choice != current {
			*field = choice
			if choice == "natural" {
				*field = ""
			}
		}
	}
}

func appearanceRows(appearance founder.Appearance) []identityRow {
	scar := "None"
	if appearance.HasScar() {
		scar = "Visible"
	}
	return []identityRow{
		{key: 'F', label: "Face shape", detail: titleWord(appearance.FaceShape())},
		{key: 'S', label: "Scar", detail: scar},
		{key: 'H', label: "Hair color", detail: titleWord(appearance.EffectiveHairColor())},
		{key: 'M', label: "Facial hair", detail: titleWord(appearance.EffectiveFacialHair())},
		{key: 'P', label: "Clothing palette", detail: titleWord(appearance.Palette)},
		{key: 'B', label: "Apply changes"}, {key: 'Z', label: "Cancel"},
	}
}

func appearanceOptions(appearance *founder.Appearance, key door.Key) (string, []string, *string) {
	switch key {
	case 'F':
		return "Face shape", founder.FaceShapes(), &appearance.Face
	case 'H':
		return "Hair color", founder.HairColors(), &appearance.HairColor
	case 'M':
		return "Facial hair", founder.FacialHairStyles(), &appearance.FacialHair
	case 'P':
		return "Clothing palette", founder.Palettes(), &appearance.Palette
	default:
		return "", nil, nil
	}
}

func appearanceSummary(appearance founder.Appearance) string {
	face := titleWord(appearance.FaceShape())
	if appearance.HasScar() {
		face += ", scar"
	}
	return face + " / " + titleWord(appearance.Palette)
}

func paintIdentityPicker(size image.Point, rows []identityRow, title, heading, guidance, detail string, visual founder.VisualIdentity, images identityImages, focus door.Key) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	pad := p.u(22)
	work := image.Rect(pad, p.u(69), size.X-pad, size.Y-p.u(32))
	list := image.Rect(work.Min.X, work.Min.Y, work.Min.X+work.Dx()*32/100, work.Max.Y)
	preview := image.Rect(list.Max.X+p.u(13), work.Min.Y, work.Max.X, work.Max.Y)
	p.write(image.Rect(pad, p.u(10), work.Max.X, work.Min.Y-p.u(9)), heading, 33, true, founderPaper, false)
	paintFounderRule(p, pad, work.Max.X, work.Min.Y-p.u(5))

	f := founderFrame{Image: p.NRGBA, text: []string{title, heading, guidance}}
	step := min(p.u(53), list.Dy()/len(rows))
	for i, row := range rows {
		box := image.Rect(list.Min.X, list.Min.Y+i*step, list.Max.X, list.Min.Y+(i+1)*step-p.u(4))
		bg, edge := founderPanel, founderLine
		if focus == row.key {
			bg, edge = founderFocus, founderGold
		} else if row.isSelected {
			edge = founderMuted
		}
		p.panel(box, bg, edge)
		key := image.Rect(box.Min.X+p.u(5), box.Min.Y+p.u(4), box.Min.X+p.u(30), box.Max.Y-p.u(4))
		p.panel(key, founderWell, edge)
		p.write(key, string(rune(row.key)), 15, true, founderGold, true)
		textBox := image.Rect(key.Max.X+p.u(7), box.Min.Y, box.Max.X-p.u(4), box.Max.Y)
		if row.detail == "" {
			p.write(textBox, row.label, 17, true, founderPaper, false)
		} else {
			middle := textBox.Min.Y + textBox.Dy()/2
			p.write(image.Rect(textBox.Min.X, textBox.Min.Y, textBox.Max.X, middle), row.label, 14, false, founderMuted, false)
			p.write(image.Rect(textBox.Min.X, middle-p.u(2), textBox.Max.X, textBox.Max.Y), row.detail, 17, true, founderGold, false)
		}
		f.controls = append(f.controls, founderControl{box, row.key, row.key})
		f.order = append(f.order, row.key)
		f.text = append(f.text, fmt.Sprintf("[%c] %s  %s", row.key, row.label, row.detail))
	}

	paintFounderPanel(p, preview)
	in := preview.Inset(p.u(9))
	caption := visual.Gender.Label() + " " + visual.Ancestry.Label() + " " + classLabel(visual.Class)
	p.write(image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(33)), caption, 22, true, founderGold, false)
	f.text = append(f.text, caption, "Portrait", "Battle icon")
	artBottom := in.Max.Y
	if detail != "" {
		artBottom -= p.u(24)
		p.write(image.Rect(in.Min.X, artBottom, in.Max.X, in.Max.Y), detail, 13, false, founderMuted, false)
		f.text = append(f.text, detail)
	}
	artRow := image.Rect(in.Min.X, in.Min.Y+p.u(38), in.Max.X, artBottom)
	p.paintIdentityArt(artRow, images)

	p.write(image.Rect(pad, size.Y-p.u(27), size.X-pad, size.Y-p.u(4)), guidance, 13, false, founderMuted, false)
	return f
}

func (p *founderPainter) paintIdentityArt(area image.Rectangle, images identityImages) {
	stacked := area.Dy()*5 >= area.Dx()*6
	portrait := image.Rect(area.Min.X, area.Min.Y, area.Min.X+area.Dx()*61/100, area.Max.Y)
	battle := image.Rect(portrait.Max.X+p.u(8), area.Min.Y, area.Max.X, area.Max.Y)
	if stacked {
		portrait = image.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+area.Dy()*77/100)
		battle = image.Rect(area.Min.X, portrait.Max.Y+p.u(8), area.Max.X, area.Max.Y)
	}
	paintFounderPanel(p, portrait)
	paintFounderPanel(p, battle)
	p.write(image.Rect(portrait.Min.X, portrait.Max.Y-p.u(24), portrait.Max.X, portrait.Max.Y), "PORTRAIT", 12, true, founderMuted, true)
	p.illustration(image.Rect(portrait.Min.X+p.u(8), portrait.Min.Y+p.u(5), portrait.Max.X-p.u(8), portrait.Max.Y-p.u(25)), images.portrait, imagescale.ApproxBiLinear)

	label := image.Rect(battle.Min.X, battle.Max.Y-p.u(24), battle.Max.X, battle.Max.Y)
	iconArea := image.Rect(battle.Min.X+p.u(17), battle.Min.Y+p.u(12), battle.Max.X-p.u(17), battle.Max.Y-p.u(34))
	if stacked {
		iconArea = image.Rect(battle.Min.X+p.u(12), battle.Min.Y+p.u(7), battle.Min.X+battle.Dx()/2, battle.Max.Y-p.u(7))
		label = image.Rect(iconArea.Max.X, battle.Min.Y, battle.Max.X, battle.Max.Y)
	}
	p.write(label, "BATTLE ICON", 12, true, founderMuted, true)
	if iconArea.Empty() {
		return
	}
	span := min(iconArea.Dx(), iconArea.Dy(), p.u(104))
	dimensions := image.Pt(span, span)
	tile := image.Rect(0, 0, span, span).Add(iconArea.Min.Add(iconArea.Size().Sub(dimensions).Div(2)))
	p.panel(tile, color.NRGBA{41, 57, 59, 255}, founderLine)
	p.illustration(tile.Inset(p.u(6)), images.battle, imagescale.ApproxBiLinear)
}
