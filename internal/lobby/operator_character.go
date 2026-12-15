package lobby

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
	imagescale "golang.org/x/image/draw"
)

type operatorCharacterEditor struct {
	visuals   founderEditor
	view      world.OperatorCharacter
	hero      founder.Hero
	gold      int
	realmName string
	notice    operatorFeedback
}

func editOperatorCharacter(ctx context.Context, terminal menuDisplay, client *world.Client,
	player world.OperatorPlayer, heroID, realmName string,
) error {
	ref := world.OperatorCharacterRef{WorldID: player.WorldID, RulerID: player.ID, HeroID: heroID}
	view, err := client.OperatorCharacter(ctx, ref)
	if err != nil {
		return err
	}
	editor := operatorCharacterEditor{
		visuals:   founderEditor{ctx: ctx, terminal: terminal, client: client},
		realmName: realmName,
	}
	editor.load(view)
	return editor.run()
}

func (e *operatorCharacterEditor) load(view world.OperatorCharacter) {
	e.view, e.hero, e.gold = view, view.Hero, view.CompanyGold
	e.hero.Gear.Pack = slices.Clone(view.Hero.Gear.Pack)
	e.hero.Prepared = slices.Clone(view.Hero.Prepared)
}

func (e *operatorCharacterEditor) run() error {
	focus := door.Key('N')
	for e.visuals.ctx.Err() == nil {
		images, err := renderIdentityImages(e.hero.VisualIdentity())
		if err != nil {
			return err
		}
		key, _, err := founderGraphicChoice(e.visuals.terminal, focus, func(size image.Point, current door.Key) (founderFrame, error) {
			return e.paint(size, images, current), nil
		}, nil, nil)
		if errors.Is(err, screen.ErrUnavailable) {
			menu := screen.Menu{Title: "Edit character", Subtitle: e.hero.Name, Items: e.actions(), Info: e.lines()[3:], Theme: screen.Amber}
			i, chooseErr := screen.Choose(menuPort{e.visuals.terminal.Session}, e.visuals.terminal.GetKey, menu)
			err, key = chooseErr, 'B'
			if i >= 0 {
				key = door.Key(menu.Items[i].Key)
			}
		}
		if err != nil {
			return err
		}
		focus = key
		switch key {
		case 'B', 0:
			if !e.dirty() {
				return nil
			}
			discard, err := e.confirm("Discard character changes?", "Discard", []string{"Leave the saved character as it is."})
			if err != nil || discard {
				return err
			}
		case 'W':
			if err := e.save(); err != nil {
				return err
			}
		default:
			e.notice = operatorFeedback{}
			if err := e.editSection(key); err != nil {
				return err
			}
			if err := e.refreshActivity(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *operatorCharacterEditor) editSection(key door.Key) error {
	switch key {
	case 'N':
		return e.identity()
	case 'H':
		return e.health()
	case 'A':
		return e.abilities()
	case 'S':
		return e.spells()
	case 'G':
		return e.equipment()
	case 'P':
		return e.appearance()
	case 'C':
		return e.companyGold()
	}
	return nil
}

func (e *operatorCharacterEditor) confirm(title, submit string, help []string) (bool, error) {
	_, ok, err := editOperatorForm(e.visuals.terminal, e.backdrop(), operatorForm{
		Title: title, SubmitLabel: submit, DefaultCancel: true, Help: help,
	})
	return ok, err
}

func (e *operatorCharacterEditor) save() error {
	edit := e.edit()
	if !e.dirty() {
		e.notice = operatorFeedback{text: "The character sheet is up to date."}
		return nil
	}
	if err := e.refreshActivity(); err != nil {
		return err
	}
	if e.view.Active {
		confirmed, err := e.confirm("Save while player is active?", "Save changes", []string{
			e.view.RulerName + " currently has an active game session.",
			"Live play can conflict with edits and leave the character state inconsistent.",
		})
		if err != nil || !confirmed {
			return err
		}
		edit.AcknowledgeActive = true
	}
	ctx, client := e.visuals.ctx, e.visuals.client
	view, err := client.EditOperatorCharacter(ctx, edit)
	if err != nil {
		var remote *world.RemoteError
		if !errors.As(err, &remote) {
			return err
		}
		if remote.Code == "character_active" {
			e.view.Active = true
			e.notice = operatorFeedback{text: "The player entered the world. Save again to confirm.", failed: true}
			return nil
		}
		e.notice = operatorFeedback{text: remote.Message, failed: true}
		return nil
	}
	e.load(view)
	e.notice = operatorFeedback{text: "Character changes saved."}
	return nil
}

func (e *operatorCharacterEditor) refreshActivity() error {
	view, err := e.visuals.client.OperatorCharacter(e.visuals.ctx, e.view.OperatorCharacterRef)
	if err == nil {
		e.view.Active = view.Active
		e.view.EncounterLocked = view.EncounterLocked
	}
	return err
}

func (e *operatorCharacterEditor) dirty() bool {
	return e.edit().OperatorCharacterChanges != (world.OperatorCharacterChanges{})
}

func (e *operatorCharacterEditor) edit() world.OperatorCharacterEdit {
	origin, current := e.view.Hero, e.hero
	baselineGear := origin.Gear
	if current.Gear.ID != origin.Gear.ID {
		for _, kit := range founder.Kits(current.Gear.Class) {
			if kit.ID == current.Gear.ID {
				baselineGear = kit
				break
			}
		}
	}
	oldAppearance, newAppearance := origin.Appearance, current.Appearance
	oldAppearance.Seed, newAppearance.Seed = 0, 0
	changes := world.OperatorCharacterChanges{
		Name:           operatorCharacterChange(origin.Name, current.Name),
		HP:             operatorCharacterChange(origin.HP, current.HP),
		MaxHP:          operatorCharacterChange(origin.MaxHP, current.MaxHP),
		Level:          operatorCharacterChange(origin.Level, current.Level),
		Experience:     operatorCharacterChange(origin.Experience, current.Experience),
		Class:          operatorCharacterChange(origin.Class, current.Class),
		Ancestry:       operatorCharacterChange(origin.Ancestry, current.Ancestry),
		Gender:         operatorCharacterChange(origin.Gender.Effective(), current.Gender.Effective()),
		Background:     operatorCharacterChange(origin.Background, current.Background),
		Scores:         operatorCharacterChange(origin.Scores, current.Scores),
		Appearance:     operatorCharacterChange(oldAppearance, newAppearance),
		AppearanceSeed: operatorCharacterChange(origin.Appearance.Seed, current.Appearance.Seed),
		CompanyGold:    operatorCharacterChange(e.view.CompanyGold, e.gold),
		KitID:          operatorCharacterChange(origin.Gear.ID, current.Gear.ID),
		WeaponID:       operatorCharacterChange(baselineGear.Weapon.ID, current.Gear.Weapon.ID),
		ArmorID:        operatorCharacterChange(baselineGear.Armor.ID, current.Gear.Armor.ID),
		Shield:         operatorCharacterChange(baselineGear.Shield, current.Gear.Shield),
		Revive:         operatorCharacterNeedsRevival(origin) && current.HP > 0,
	}
	if changes.WeaponID == nil && origin.Readied != nil && current.Readied == nil {
		changes.WeaponID = &current.Gear.Weapon.ID
	}
	if !slices.Equal(origin.Prepared, current.Prepared) {
		changes.Prepared = &current.Prepared
	}
	if !slices.Equal(origin.Gear.Pack, current.Gear.Pack) {
		changes.Pack = &current.Gear.Pack
	}
	return world.OperatorCharacterEdit{
		OperatorCharacterRef: e.view.OperatorCharacterRef,
		Revision:             e.view.Revision, OperatorCharacterChanges: changes,
	}
}

func operatorCharacterChange[T comparable](old, current T) *T {
	if old == current {
		return nil
	}
	return &current
}

func (e *operatorCharacterEditor) actions() []screen.Item {
	return []screen.Item{
		{Key: 'N', Label: "Identity and class"},
		{Key: 'H', Label: "Health and advancement"},
		{Key: 'A', Label: "Ability scores"},
		{Key: 'S', Label: "Spells"},
		{Key: 'G', Label: "Gear and inventory"},
		{Key: 'P', Label: "Appearance and artwork"},
		{Key: 'C', Label: "Company gold"},
		{Key: 'W', Label: "Save changes"},
		{Key: 'B', Label: "Back to characters"},
	}
}

func operatorCharacterCondition(hero founder.Hero) string {
	if hero.Condition() == founder.Unconscious && hero.Stabilized {
		return "Unconscious · stable"
	}
	return titleWord(string(hero.Condition()))
}

func operatorCharacterNeedsRevival(hero founder.Hero) bool {
	return hero.Condition() == founder.Dead || hero.Condition() == founder.Gone
}

func (e *operatorCharacterEditor) lines() []string {
	h := e.hero
	lines := []string{"Edit character sheet", h.Name, e.view.RulerName + " · " + e.realmName,
		fmt.Sprintf("Level %d %s · %s", h.Level, classLabel(h.Class), h.Ancestry.Label()),
		fmt.Sprintf("%d/%d HP · %s", h.HP, h.MaxHP, operatorCharacterCondition(h)),
		fmt.Sprintf("Company gold %d", e.gold)}
	if warning := e.warning(); warning != "" {
		lines = append(lines, warning)
	}
	if e.view.Reserve {
		lines = append(lines, "Court reserve")
	}
	if e.notice.text != "" {
		lines = append(lines, e.notice.text)
	}
	return lines
}

func (e *operatorCharacterEditor) warning() string {
	if e.view.Active {
		return "Player active · Live play can conflict with character edits."
	}
	if e.view.EncounterLocked {
		return "A saved encounter is using this character."
	}
	return ""
}

func (e *operatorCharacterEditor) backdrop() func(image.Point) image.Image {
	images, _ := renderIdentityImages(e.hero.VisualIdentity())
	return func(size image.Point) image.Image { return e.paint(size, images, ' ').Image }
}

func (e *operatorCharacterEditor) paint(size image.Point, art identityImages, focus door.Key) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	lines := e.lines()
	frame := founderFrame{Image: p.NRGBA, text: lines}
	left, right := p.u(24), size.X-p.u(24)
	p.write(image.Rect(left, p.u(13), right, p.u(32)), "Edit character sheet", 14, true, founderGold, false)
	p.write(image.Rect(left, p.u(30), right, p.u(70)), e.hero.Name, 31, true, founderPaper, false)
	p.write(image.Rect(left, p.u(68), right, p.u(91)), lines[2], 14, false, founderMuted, false)
	paintFounderRule(p, left, right, p.u(94))
	top, bottom := p.u(104), size.Y-p.u(44)
	split := left + (right-left)*39/100
	actions := e.actions()
	slot := (bottom - top) / len(actions)
	for i, item := range actions {
		y := top + i*slot
		box := image.Rect(left, y, split, y+slot-p.u(4))
		key := door.Key(item.Key)
		paintAdventureMenuRow(p, box, item, focus == key)
		frame.controls = append(frame.controls, founderControl{box, key, key})
		frame.order = append(frame.order, key)
		frame.text = append(frame.text, fmt.Sprintf("[%c] %s", key, item.Label))
	}

	preview := image.Rect(split+p.u(13), top, right, bottom)
	paintFounderPanel(p, preview)
	in := preview.Inset(p.u(10))
	artBottom := max(in.Min.Y, in.Max.Y-p.u(82))
	cut := in.Min.X + in.Dx()*62/100
	if art.portrait != nil && artBottom > in.Min.Y {
		p.illustration(image.Rect(in.Min.X, in.Min.Y, cut-p.u(3), artBottom), art.portrait, imagescale.ApproxBiLinear)
	}
	if art.battle != nil && artBottom > in.Min.Y {
		p.paintStudioStage(image.Rect(cut+p.u(2), in.Min.Y, in.Max.X, artBottom), art.battle, true)
	}
	for i, line := range lines[3:6] {
		y := artBottom + p.u(3) + i*p.u(23)
		p.write(image.Rect(in.Min.X, y, in.Max.X, y+p.u(22)), line, 15, i == 0, founderPaper, false)
	}

	footer := image.Rect(left, bottom+p.u(4), right, size.Y-p.u(9))
	message, ink := e.warning(), founderGold
	if e.notice.text != "" {
		message, ink = e.notice.text, operatorJade
		if e.notice.failed {
			ink = operatorRose
		}
	} else if message == "" {
		message, ink = "Arrows to browse · Enter or click to open", founderMuted
		if e.dirty() {
			message, ink = "Unsaved edits · Save changes to apply", founderGold
		}
	}
	p.write(footer, adventureLabel(message), 13, false, ink, false)
	return frame
}
