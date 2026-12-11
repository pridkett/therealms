package westgateui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func (b *board) releaseAt(point expedition.Point) bool {
	for _, action := range b.data.Actions {
		if action.Kind == expedition.ReleaseSpell && action.At == point {
			return true
		}
	}
	return false
}

func (b *board) previewSpell(point expedition.Point) (bool, error) {
	if !b.releaseAt(point) {
		return false, nil
	}
	preview, err := b.previewSpellArea(world.WestgatePreview{
		Scope: b.scope, Revision: b.data.Revision, At: point,
	})
	if err != nil {
		var remote *world.RemoteError
		if !errors.As(err, &remote) {
			return true, err
		}
		b.status = remote.Message
		return true, nil
	}
	b.spell = preview
	return true, nil
}

func (b *board) aimText() string {
	rule, _ := expedition.SpellInfo(b.spell.Spell)
	var occupants []string
	friendly := 0
	for _, id := range b.spell.Actors {
		for _, actor := range b.data.Actors {
			if actor.ID != id {
				continue
			}
			label := actor.Name
			if b.friendlyInSpell(actor) {
				friendly++
				label += " (friendly)"
			}
			occupants = append(occupants, label)
			break
		}
	}
	if len(occupants) == 0 {
		return fmt.Sprintf("%s covers %d squares", rule.Name, len(b.spell.Cells))
	}
	return fmt.Sprintf("%s reaches %d friendly, %d hostile / %s", rule.Name, friendly, len(occupants)-friendly, strings.Join(occupants, ", "))
}

func castStatus(actors []expedition.Actor, active string) string {
	var progress string
	for _, actor := range actors {
		if actor.Casting == nil {
			continue
		}
		rule, _ := expedition.SpellInfo(actor.Casting.Spell)
		if actor.ID == active && actor.Casting.Ready {
			return rule.Name + " is ready. Aim at a square and press Enter or click to release."
		}
		if progress == "" {
			progress = fmt.Sprintf("%s concentrates on %s (%d/%d).",
				actor.Name, rule.Name, actor.Casting.Turn, rule.Turns)
		}
	}
	return progress
}

func drawSpellCells(dst draw.Image, camera image.Rectangle, cells []expedition.Point, tint color.NRGBA) {
	drawSpellCellsAt(dst, camera, cells, tint, tileSize)
}

// drawSpellCellsAt tints cells on ground painted at res pixels a square.
func drawSpellCellsAt(dst draw.Image, camera image.Rectangle, cells []expedition.Point, tint color.NRGBA, res int) {
	ink := image.NewUniform(tint)
	inset := res / tileSize
	for _, cell := range cells {
		if !image.Pt(cell.X, cell.Y).In(camera) {
			continue
		}
		at := image.Pt((cell.X-camera.Min.X)*res, (cell.Y-camera.Min.Y)*res)
		draw.Draw(dst, image.Rect(inset, inset, res-inset, res-inset).Add(at), ink, image.Point{}, draw.Over)
	}
}

// outlineAim marks the same affected cells as the worker preview, including
// occupied allied cells. A border stays distinct from both terrain and clouds.
func outlineAim(dst draw.Image, camera image.Rectangle, cells []expedition.Point) {
	tint := color.NRGBA{R: 248, G: 157, B: 60, A: 95}
	drawSpellCells(dst, camera, cells, tint)
	rim := image.NewUniform(color.NRGBA{R: 255, G: 209, B: 130, A: 245})
	for _, cell := range cells {
		if !image.Pt(cell.X, cell.Y).In(camera) {
			continue
		}
		at := tileOffset(camera, cell)
		for _, edge := range [...]image.Rectangle{
			image.Rect(1, 1, tileSize-1, 3),
			image.Rect(1, tileSize-3, tileSize-1, tileSize-1),
			image.Rect(1, 3, 3, tileSize-3),
			image.Rect(tileSize-3, 3, tileSize-1, tileSize-3),
		} {
			draw.Draw(dst, edge.Add(at), rim, image.Point{}, draw.Over)
		}
	}
}
