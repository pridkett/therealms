package westgateui

import (
	"image"
	"image/draw"
	"strings"
	"sync"

	"github.com/pridkett/therealms/internal/expedition"
)

// The painted creature sheets: eight poses in a row of 128-pixel cells, the
// body above and its gear below, in register. A figure is its body with its
// gear laid over it.
const (
	poseIdle = iota
	poseBreath
	poseStride
	poseTell
	poseStrike
	poseHurt
	poseFallen
	poseSpecial
	sheetCell = 128
)

var creatureSheets = sync.OnceValue(func() map[string]image.Image {
	sheets := make(map[string]image.Image)
	for _, id := range []string{"reed-boar", "vat-troll", "index-apparition", "sunbreak-dragon", "brush-runner",
		"ridge-runner", "silt-runner", "reed-slinger", "mooring-drake"} {
		for _, name := range []string{"sheet", "sheet-alt"} {
			if img, ok := bestiaryImage("bestiary/creatures/" + id + "/" + name + ".png"); ok {
				sheets[id+"/"+name] = img
			}
		}
	}
	return sheets
})

// creatureSheetID names the painted sheet a creature is drawn from, or "".
func creatureSheetID(actor expedition.Actor) string {
	switch {
	case actor.Figure != nil:
		return ""
	case actor.Definition == "reed-boar", actor.Kind == "boar":
		return "reed-boar"
	case actor.Definition == "silt-runner":
		return "silt-runner"
	case actor.Definition == "mooring-drake", actor.Kind == "drake":
		return "mooring-drake"
	case actor.Definition == "reed-slinger", actor.Kind == "slinger":
		return "reed-slinger"
	}
	switch actor.Kind {
	case "vat-troll", "sunbreak-dragon":
		return actor.Kind
	case "apparition":
		return "index-apparition"
	}
	return ""
}

// creaturePose picks the pose a creature shows: fallen when beaten, the
// frame an animation asks for, its tell when it threatens a square.
func creaturePose(actor expedition.Actor, threat *expedition.Threat, frame string) int {
	switch {
	case actor.Condition() == expedition.Dead:
		return poseFallen
	case strings.Contains(frame, "rising"), strings.Contains(frame, "rise-1"), strings.Contains(frame, "rise-2"):
		return poseSpecial
	case strings.Contains(frame, "windup-1"), strings.Contains(frame, "tell"):
		return poseTell
	case strings.Contains(frame, "windup-2"), strings.Contains(frame, "strike"), strings.Contains(frame, "shove"):
		return poseStrike
	case threat != nil && threat.Actor == actor.ID:
		return poseTell
	}
	return poseIdle
}

// paintedCreature is a creature's painted figure in a pose, or nil when it
// has no sheet.
func paintedCreature(actor expedition.Actor, pose int) *image.RGBA {
	id := creatureSheetID(actor)
	if id == "" {
		return nil
	}
	// Slingers come in two coats, chosen by the seed they were given.
	return sheetPose(id, actor.Appearance&1 == 1, pose)
}

// sheetPose is one pose of a painted sheet, its gear laid over its body.
func sheetPose(id string, alt bool, pose int) *image.RGBA {
	sheets := creatureSheets()
	sheet := sheets[id+"/sheet"]
	if other := sheets[id+"/sheet-alt"]; other != nil && alt {
		sheet = other
	}
	if sheet == nil {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, sheetCell, sheetCell))
	b := sheet.Bounds()
	for row := range 2 {
		at := image.Pt(b.Min.X+pose*sheetCell, b.Min.Y+row*sheetCell)
		draw.Draw(out, out.Bounds(), sheet, at, draw.Over)
	}
	return out
}
