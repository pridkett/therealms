package westgateui

import (
	"fmt"
	"image"
	"strings"

	"golang.org/x/image/font"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/realmspaint"
)

// The sidebar ends with what the site asks of the party, each line ticked
// once it is done, so a player who has turned every winch in sight can see
// what is left.

const goalTextSize = 12

// goalLines wraps each goal's text to width, in the goals font.
func (b *board) goalLines(p *dashboardPainter, width int) [][]string {
	face := p.typeface(goalTextSize, true)
	var out [][]string
	for _, goal := range b.data.Goals {
		text := goal.Text
		if goal.Of > 1 && !goal.Done {
			text = fmt.Sprintf("%s (%d/%d)", text, goal.Count, goal.Of)
		}
		var lines []string
		line := ""
		for _, word := range strings.Fields(text) {
			next := strings.TrimSpace(line + " " + word)
			if line != "" && font.MeasureString(face, next).Ceil() > width {
				lines, line = append(lines, line), word
				continue
			}
			line = next
		}
		out = append(out, append(lines, line))
	}
	return out
}

func (p *dashboardPainter) goalLayout(box image.Rectangle) (pane image.Rectangle, text int, line int) {
	pane = box.Inset(p.u(9))
	return pane, pane.Dx() - p.u(18), p.u(17)
}

// splitRoster divides the sidebar between the combatants and the site's
// goals, giving the goals only the room their lines need.
func (b *board) splitRoster(p *dashboardPainter, box image.Rectangle) (roster, goals image.Rectangle) {
	b.goalsShown = nil
	if len(b.data.Goals) == 0 {
		return box, image.Rectangle{}
	}
	_, width, line := p.goalLayout(box)
	wrapped := b.goalLines(p, width)
	// The combatants keep room for two rows, or one if there is only one.
	roomFor := p.u(9)*2 + p.u(24+3) + min(2, len(b.data.Actors))*p.u(34) + p.u(15)
	need := func(shown []int) int {
		height := p.u(9)*2 + p.u(26)
		for _, i := range shown {
			height += len(wrapped[i])*line + p.u(4)
		}
		return height
	}
	all := make([]int, len(wrapped))
	for i := range all {
		all[i] = i
	}
	shown := all
	if box.Dy()-need(shown) < roomFor {
		// Short of room: only the goal to work on now.
		shown = nil
		for i, goal := range b.data.Goals {
			if !goal.Done {
				shown = []int{i}
				break
			}
		}
		if len(shown) == 0 || box.Dy()-need(shown) < roomFor {
			return box, image.Rectangle{}
		}
	}
	b.goalsShown = shown
	height := need(shown)
	split := box.Max.Y - height
	return image.Rect(box.Min.X, box.Min.Y, box.Max.X, split-p.u(4)), image.Rect(box.Min.X, split, box.Max.X, box.Max.Y)
}

func (b *board) paintGoals(p *dashboardPainter, box image.Rectangle) {
	if box.Empty() {
		return
	}
	realmspaint.Panel(p.RGBA, box, p.u)
	pane, width, line := p.goalLayout(box)
	title := image.Rect(pane.Min.X, pane.Min.Y, pane.Max.X, pane.Min.Y+p.u(24))
	p.text(title, "Objectives", 17, true, battleGold, false)
	// The first goal not yet done is the one to work on now.
	current := -1
	for i, goal := range b.data.Goals {
		if !goal.Done {
			current = i
			break
		}
	}
	y := title.Max.Y + p.u(2)
	wrapped := b.goalLines(p, width)
	for _, i := range b.goalsShown {
		lines, goal := wrapped[i], b.data.Goals[i]
		ink := battleMuted
		if i == current {
			ink = battlePaper
		}
		paintGoalMark(p, image.Rect(pane.Min.X, y, pane.Min.X+p.u(12), y+line), goal, i == current)
		for _, text := range lines {
			p.text(image.Rect(pane.Min.X+p.u(18), y, pane.Max.X, y+line), text, goalTextSize, i == current, ink, false)
			y += line
		}
		y += p.u(4)
	}
}

// paintGoalMark draws a goal's box: filled and ticked once done, gold for
// the goal to work on now, quiet for those after it.
func paintGoalMark(p *dashboardPainter, row image.Rectangle, goal expedition.Goal, current bool) {
	side := min(row.Dx(), p.u(10))
	mark := image.Rect(0, 0, side, side).Add(image.Pt(row.Min.X, row.Min.Y+(row.Dy()-side)/2))
	switch {
	case goal.Done:
		realmspaint.Fill(p.RGBA, mark, battleJade)
		// A tick in the box's own dark.
		for i := range side * 2 / 3 {
			x := mark.Min.X + side/6 + i
			y := mark.Min.Y + side/2 + min(i, side/4) - max(0, i-side/4)
			realmspaint.Fill(p.RGBA, image.Rect(x, y, x+max(1, side/6), y+max(1, side/6)), battleWell)
		}
	case current:
		realmspaint.Edge(p.RGBA, mark, battleGold)
		realmspaint.Edge(p.RGBA, mark.Inset(1), battleGold)
	default:
		realmspaint.Edge(p.RGBA, mark, battleMuted)
	}
}
