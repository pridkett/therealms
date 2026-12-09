package lobby

import (
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/founder"
	imagescale "golang.org/x/image/draw"
)

func (e *founderEditor) portrait(name string, identity founder.VisualIdentity, battle bool) error {
	images, err := renderIdentityImages(identity)
	if err != nil {
		return err
	}
	_, _, err = chooseFounderCanvas(e.terminal, 'B', image.Pt(32, 12), func(size image.Point, focus door.Key) (founderFrame, error) {
		return paintFounderStudio(size, name, identity, images, battle, focus), nil
	}, nil, func(action, focus door.Key) (door.Key, bool, error) {
		switch action {
		case 'P', 'I':
			battle = action == 'I'
			return 'B', true, nil
		default:
			return focus, false, nil
		}
	})
	if errors.Is(err, screen.ErrUnavailable) {
		e.message = "Enlarge the terminal to see the adventurer preview."
		return nil
	}
	return err
}

func paintFounderStudio(size image.Point, name string, look founder.VisualIdentity, images identityImages, battle bool, focus door.Key) founderFrame {
	p := newFounderPainter(size)
	defer p.close()
	paintFounderBackdrop(p)
	label, art := "Portrait", images.portrait
	if battle {
		label, art = "Battle icon", images.battle
	}
	if name == "" {
		name = "Unnamed adventurer"
	}
	lineage := look.Gender.Label() + " " + look.Ancestry.Label() + " " + classLabel(look.Class)
	f := founderFrame{Image: p.NRGBA, text: []string{
		label + " / " + name + " / " + look.Ancestry.Label() + " " + classLabel(look.Class), lineage,
	}}
	pad := p.u(24)
	content := image.Rect(pad, p.u(16), size.X-pad, size.Y-p.u(17))
	p.write(image.Rect(pad, content.Min.Y, content.Max.X, p.u(35)), label, 14, true, founderGold, false)
	p.write(image.Rect(pad, p.u(32), content.Max.X, p.u(74)), name, 36, true, founderPaper, false)
	paintFounderRule(p, content.Min.X, content.Max.X, p.u(75))

	body := image.Rect(pad, p.u(86), content.Max.X, content.Max.Y-p.u(48))
	stage := image.Rect(body.Min.X, body.Min.Y, body.Min.X+body.Dx()*62/100, body.Max.Y)
	dossier := image.Rect(stage.Max.X+p.u(12), body.Min.Y, body.Max.X, body.Max.Y)
	p.paintStudioStage(stage, art, battle)
	p.paintStudioDossier(dossier, lineage, look)

	strip := image.Rect(content.Min.X, body.Max.Y+p.u(8), content.Max.X, content.Max.Y)
	for i, item := range []struct {
		key   door.Key
		label string
	}{{'P', "Portrait"}, {'I', "Battle icon"}, {'B', "Back"}} {
		left := strip.Min.X + strip.Dx()*i/3
		right := strip.Min.X + strip.Dx()*(i+1)/3 - p.u(4)
		end := image.Rect(left, strip.Min.Y, right, strip.Max.Y)
		p.sheetButton(&f, end, item.key, focus, item.label)
		if item.label == label {
			p.fill(image.Rect(end.Min.X+p.u(3), end.Max.Y-p.u(3), end.Max.X-p.u(3), end.Max.Y-p.u(2)), founderGold)
		}
		f.text = append(f.text, fmt.Sprintf("[%c] %s", item.key, item.label))
	}
	return f
}

func (p *founderPainter) paintStudioStage(box image.Rectangle, art image.Image, battle bool) {
	paintFounderPanel(p, box)
	in := box.Inset(p.u(12))
	if !battle {
		p.illustration(in, art, imagescale.ApproxBiLinear)
		return
	}
	// Frame the miniature at its intended silhouette and let the equipment
	// extend above the small illuminated ground plate.
	span := min(in.Dx(), in.Dy())
	x := in.Min.X + (in.Dx()-span)/2
	y := in.Min.Y + (in.Dy()-span)/2
	plate := image.Rect(x, y, x+span, y+span)
	p.fill(plate, color.NRGBA{20, 32, 43, 240})
	paintFounderEdge(p, plate, founderBronze)
	p.fill(image.Rect(plate.Min.X+p.u(12), plate.Max.Y-p.u(21), plate.Max.X-p.u(12), plate.Max.Y-p.u(19)), founderBrass)
	p.illustration(plate.Inset(p.u(10)), art, imagescale.ApproxBiLinear)
}

func (p *founderPainter) paintStudioDossier(box image.Rectangle, identity string, look founder.VisualIdentity) {
	paintFounderPanel(p, box)
	in := box.Inset(p.u(15))
	p.write(image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+p.u(31)), identity, 19, true, founderPaper, false)
	paintFounderRule(p, in.Min.X, in.Max.X, in.Min.Y+p.u(35))
	kitName, weaponName := "", ""
	for _, kit := range founder.Kits(look.Class) {
		if kit.ID == look.KitID {
			kitName, weaponName = kit.Name, kit.Weapon.Name
			break
		}
	}
	if recovered, ok := founder.RecoveredEquipment(look.WeaponID); ok {
		weaponName = recovered.Weapon.Name
	}
	face := titleWord(look.Appearance.FaceShape())
	if look.Appearance.HasScar() {
		face += ", scar"
	}
	for i, entry := range [][2]string{{"KIT", kitName}, {"IN HAND", weaponName}, {"FACE", face}, {"PALETTE", titleWord(look.Appearance.Palette)}} {
		y := in.Min.Y + p.u(48+i*37)
		if y+p.u(34) > in.Max.Y || entry[1] == "" {
			continue
		}
		p.write(image.Rect(in.Min.X, y, in.Max.X, y+p.u(14)), entry[0], 11, true, founderGold, false)
		p.write(image.Rect(in.Min.X, y+p.u(13), in.Max.X, y+p.u(33)), entry[1], 16, true, founderPaper, false)
	}
}
