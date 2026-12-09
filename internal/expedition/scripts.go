package expedition

import (
	"fmt"

	"github.com/pridkett/therealms/internal/content"
)

func (b *battle) scriptScene(actor Actor) content.HookScene {
	_, atExit := reachableExit(b.state, actor)
	return content.HookScene{
		"actor_id": actor.ID, "hp": actor.HP, "max_hp": actor.MaxHP, "ap": actor.AP,
		"at_exit": atExit, "round": b.state.Round, "parley_closed": b.state.ParleyClosed,
		"pin_freed": b.state.PinFreed, "crossing_open": b.state.CrossingOpen, "locker_opened": b.state.LockerOpened,
	}
}

func (b *battle) checkInteractionScript(actor Actor, action Action) (string, error) {
	id := orchardFeature(action)
	if b.state.Orchard == nil {
		id = westgateScriptFeature(action)
	}
	if id == "" {
		return "", nil
	}
	pack, err := b.state.contentPack()
	if err != nil {
		return "", err
	}
	feature := pack.Features[id]
	if feature.Script == "" {
		return "", nil
	}
	scene := b.scriptScene(actor)
	scene["action"], scene["target_id"] = string(action), id
	proposal, err := pack.Propose(feature.Script, content.InteractionAttempt, scene)
	if err != nil {
		return "", illegal(fmt.Sprintf("interaction %q: %v", id, err))
	}
	if proposal.Effect == content.Deny {
		if proposal.Message == "" {
			proposal.Message = "The fixture cannot be operated under these conditions."
		}
		return "", illegal(proposal.Message)
	}
	return proposal.Message, nil
}

func westgateScriptFeature(action Action) string {
	switch action {
	case WedgeChain:
		return ChainID
	case FreePin:
		return PinID
	case TurnWinch, TestLever:
		return WinchID
	case OpenLocker:
		return LockerID
	default:
		return ""
	}
}

func (b *battle) scriptedEscape(actor *Actor) bool {
	if actor.Team != Foes || actor.Control != nil || actor.Definition == "" {
		return false
	}
	pack, err := b.state.contentPack()
	if err != nil {
		b.err = err
		return true
	}
	def := pack.Creatures[actor.Definition]
	if def.Script == "" {
		return false
	}
	proposal, err := pack.Propose(def.Script, content.CreatureTurn, b.scriptScene(*actor))
	if err != nil {
		b.err = illegal(fmt.Sprintf("creature %q: %v", actor.Definition, err))
		return true
	}
	if proposal.Effect != content.Escape {
		return false
	}
	exit, atExit := reachableExit(b.state, *actor)
	if !atExit {
		if actor.Still {
			return false
		}
		path, possible := b.scriptedExitPath(*actor)
		if !possible {
			return false
		}
		b.moveAlong(actor, path)
		exit, atExit = reachableExit(b.state, *actor)
	}
	if atExit && actor.Condition() == Conscious && (actor.At == exit || actor.AP > 0 && !actor.Still) {
		if actor.At != exit {
			actor.AP--
		}
		actor.Escaped, actor.At = true, exit
		message := proposal.Message
		if message == "" {
			message = actor.Name + " flees."
		}
		b.emit("enemy_fled", actor.ID, "", exit, 0, message, "")
	}
	return true
}

func (b *battle) scriptedExitPath(actor Actor) (MovePreview, bool) {
	if b.state.Orchard != nil {
		return bestExitPath(b.state, actor, []Point{point(b.state.Orchard.Pack.Layout.Exit)})
	}
	gallery, north := bestExitPath(b.state, actor, galleryExits)
	loading, west := bestExitPath(b.state, actor, loadingExits)
	if north && (!west || gallery.Cost <= loading.Cost) {
		return gallery, true
	}
	return loading, west
}
