package westgateui

import (
	"fmt"
	"strings"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// epilogue is how a rescue site tells its own ending. {who} is replaced with
// the names of the people involved.
type epilogue struct {
	slain, fled, withdrew, defeated, lost string
}

var signatureEpilogues = map[string]epilogue{
	expedition.TannerySite: {
		slain: "The vat troll sinks into the tanning sludge and does not rise again. {who} steps out through the smoke, " +
			"soot-streaked and shaking, and grips the nearest hand at the street door. The tannery is quiet. The mission is a success.",
		fled: "{who} stumbles through the street door into clean air while the vat troll bellows somewhere behind the drying racks. " +
			"Whatever lives in those vats can keep them. {who} is safe, and the mission is a success.",
		withdrew: "The company falls back into the street. Behind the smoke, {who} is still calling from the drying racks.",
		defeated: "The smoke and the troll are too much. The company is dragged clear of the tannery, and {who} is left behind.",
		lost:     "{who} never reached the street door. The tannery's smoke will carry that name for a long while.",
	},
	expedition.LibrarySite: {
		slain: "The index apparition comes apart like wet paper and the lanterns steady. {who} walks out of the archive with " +
			"ink on both sleeves and the tide ledger safe. The mission is a success.",
		fled: "{who} slips out past the copyists' aisle with the tide ledger while the apparition goes on reciting shelf numbers " +
			"to no one. The mission is a success.",
		withdrew: "The company leaves the archive. Somewhere between the shelves, {who} is still counting aloud.",
		defeated: "The lanterns gutter out one by one. The company is pulled from the archive, and {who} stays lost among the stacks.",
		lost:     "{who} did not leave the archive. The reading desk still has a cup of tea on it.",
	},
	expedition.FerrySite: {
		slain: "The old watch lies quiet at the breach. {who} step aboard, the ferry boy rings twice, and the boat pulls " +
			"out onto the Bellwater. The mission is a success.",
		fled: "The portcullis rattles behind them as {who} scramble aboard and the ferry slides away from the fort. " +
			"The mission is a success.",
		withdrew: "The company pulls back from the fort. The ferry bell rings once more for {who}, and nobody answers it.",
		defeated: "The watch holds the breach. The company is hauled away, and {who} are still in the fort.",
		lost:     "{who} never made it to the ferry.",
	},
	expedition.CastleSite: {
		slain: "The Sunbreak dragon falls across its own dais and the hall goes still. {who} limps out through the doors, " +
			"herald's tabard scorched but whole. The mission is a success.",
		fled: "Fire rolls across the hall a heartbeat too late. {who} is through the passage and out into the daylight. " +
			"The mission is a success.",
		withdrew: "The company retreats from the hall. {who} is still on the open floor, under the dragon's gaze.",
		defeated: "The dragon's fire drives the company from the hall. No one is left to reach {who}.",
		lost:     "{who}'s last message was never delivered.",
	},
}

// signatureReport tells how a rescue ended, by name.
func signatureReport(scene world.WestgateScene) []string {
	outcome := scene.Result
	tale, ok := signatureEpilogues[scene.Site]
	rescued, lost := nameList(outcome.Rescued), nameList(outcome.Lost)
	if !ok || len(outcome.Rescued)+len(outcome.Lost) == 0 && outcome.CrewSaved > 0 {
		// A report from before results carried names.
		info := []string{fmt.Sprintf("People brought to safety: %d", outcome.CrewSaved)}
		if outcome.Outcome == expedition.Departed {
			info = append(info, "The company completed its objective.")
		}
		return info
	}
	var info []string
	switch {
	case outcome.Outcome == expedition.Departed && len(outcome.Rescued) > 0:
		line := tale.fled
		if outcome.FoesSlain {
			line = tale.slain
		}
		info = append(info, strings.ReplaceAll(line, "{who}", rescued))
	case outcome.Outcome == expedition.Defeated && len(outcome.Rescued) == 0 && len(outcome.Lost) == 0:
		info = append(info, strings.ReplaceAll(tale.defeated, "{who}", waiting(scene)))
	case len(outcome.Rescued) == 0 && len(outcome.Lost) == 0:
		info = append(info, strings.ReplaceAll(tale.withdrew, "{who}", waiting(scene)))
	case len(outcome.Rescued) > 0:
		info = append(info, "Brought to safety: "+rescued+".")
	}
	if len(outcome.Lost) > 0 {
		info = append(info, strings.ReplaceAll(tale.lost, "{who}", lost))
	}
	return info
}

// waiting names whoever the company left behind.
func waiting(scene world.WestgateScene) string {
	var names []string
	for _, actor := range scene.Actors {
		if actor.Team == expedition.Crew && actor.Crew != expedition.Safe {
			names = append(names, actor.Name)
		}
	}
	if len(names) == 0 {
		return "the one you came for"
	}
	return nameList(names)
}

func nameList(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	default:
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
}
