package expedition

// The relief crew occupies the same squares and uses the same combat IDs
// as the original pruners. Never use a transient actor ID as a social ID.
func OrchardNPCID(actor string, relief bool) string {
	switch actor {
	case "orchard-keeper":
		return "keeper-halwen"
	case "pruner-1", "pruner-2":
		if relief {
			return "relief-" + actor
		}
		return "orchard-" + actor
	}
	return ""
}

const (
	AskCrossing Action = "ask_crossing"
	AskCrew     Action = "ask_crew"
)

func (b *battle) askKeeper(speaker, keeper *Actor, topic Action) {
	o := b.state.Orchard
	var reply string
	if topic == AskCrossing {
		o.AskedCrossing = true
		reply = "Show me the high-water chalk for the bridge. Or clear the branches off the maintenance stair."
		if o.Complication == "toll-watch" {
			reply = "The toll watch is here. Even with the chalk, you may have to clear the maintenance stair."
			if o.KeeperInfluence < 0 {
				reply += " After those threats, the watch will need more convincing."
			}
			if o.KeeperInfluence > 0 {
				reply += " I'll put in a good word for you."
			}
		}
	} else {
		o.AskedCrew = true
		reply = "Open the spillway, then guide both pruners back to the western shelter."
		if b.state.ReliefCrew {
			reply = "The water is down. Check the spillway lining and bring both relief workers back to shelter."
			if o.RescueWitness != "" {
				reply = o.RescueWitness + " told me you brought them both home. Check the lining and guide the new crew to shelter."
			}
		}
	}
	b.events = append(b.events, Event{Kind: string(topic), Actor: keeper.ID, Target: speaker.ID, At: keeper.At, Title: keeper.Name, Text: reply, Cue: "notification"})
}
