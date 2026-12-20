// Package founder models the opening settlement and character editor shared by
// the graphical door and MCP. Its commands make no I/O or clock changes.
package founder

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	MaxHeroes     = 6
	FoundingPurse = 24
)

var (
	ErrInvalid          = errors.New("invalid founder command")
	ErrFoundingComplete = errors.New("the ruler has finished founding")
	ErrRevision         = errors.New("the founder roster has changed")
)

type Stock struct {
	Item     string `json:"item"`
	Quantity int    `json:"quantity"`
}

type Town struct {
	TownOffer
	Stores   []Stock  `json:"stores"`
	Services []string `json:"services"`
}

type State struct {
	Revision  int64  `json:"revision"`
	Town      *Town  `json:"town,omitempty"`
	Purse     int    `json:"purse"`
	Heroes    []Hero `json:"heroes"`
	Pending   *Draft `json:"pending,omitempty"`
	Confirmed bool   `json:"confirmed"`
	NextHero  uint64 `json:"next_hero"`
}

type Action string

const (
	ChooseTown       Action = "choose_town"
	BeginHero        Action = "begin_hero"
	UpdateDraft      Action = "update_draft"
	RollAttributes   Action = "roll_attributes"
	SaveHero         Action = "save_hero"
	CancelDraft      Action = "cancel_draft"
	RemoveHero       Action = "remove_hero"
	Reorder          Action = "reorder"
	ChangeAppearance Action = "change_appearance"
	Confirm          Action = "confirm"
)

var actions = []Action{
	ChooseTown, BeginHero, UpdateDraft, RollAttributes, SaveHero,
	CancelDraft, RemoveHero, Reorder, ChangeAppearance, Confirm,
}

type Command struct {
	Kind       Action      `json:"kind"`
	TownID     string      `json:"town_id,omitempty"`
	HeroID     string      `json:"hero_id,omitempty"`
	Class      Class       `json:"class,omitempty"`
	Draft      *Draft      `json:"draft,omitempty"`
	Seed       uint64      `json:"seed,omitempty"`
	Order      []string    `json:"order,omitempty"`
	Appearance *Appearance `json:"appearance,omitempty"`
	Gender     *Gender     `json:"gender,omitempty"`
}

func Apply(state State, command Command) (State, error) {
	return ApplySurveyed(state, command, TownOffers())
}

// ApplySurveyed applies a founder command using the worker's current town survey.
func ApplySurveyed(state State, command Command, offers []TownOffer) (State, error) {
	if !slices.Contains(actions, command.Kind) {
		var kinds []string
		for _, action := range actions {
			kinds = append(kinds, string(action))
		}
		return state, invalid("unknown founder action. Choose one of " + strings.Join(kinds, ", "))
	}
	if state.Confirmed && command.Kind != Reorder && command.Kind != ChangeAppearance {
		return state, ErrFoundingComplete
	}
	if state.Town == nil && command.Kind != ChooseTown {
		return state, invalid("choose a town before creating its company")
	}
	var next State
	var err error
	switch command.Kind {
	case ChooseTown:
		next, err = chooseTown(state, command.TownID, offers)
	case BeginHero:
		next, err = beginHero(state, command.Class, command.HeroID)
	case UpdateDraft:
		next, err = updateDraft(state, command.Draft)
	case RollAttributes:
		next, err = rollDraft(state, command.Seed)
	case SaveHero:
		next = state
		if command.Draft != nil {
			next, err = updateDraft(state, command.Draft)
		}
		if err == nil {
			next, err = saveHero(next)
		}
	case CancelDraft:
		state.Pending = nil
		next = state
	case RemoveHero:
		next, err = removeHero(state, command.HeroID)
	case Reorder:
		next, err = reorder(state, command.Order)
	case ChangeAppearance:
		if command.Gender != nil {
			return state, invalid("only an operator can change a saved hero's gender")
		}
		next, err = changeAppearance(state, command.HeroID, command.Appearance)
	case Confirm:
		if len(state.Heroes) == 0 || state.Pending != nil {
			return state, invalid("save at least one hero and finish editing before confirming")
		}
		state.Confirmed = true
		next = state
	}
	if err != nil {
		return state, err
	}
	return next, nil
}

func invalid(message string) error { return fmt.Errorf("%w: %s", ErrInvalid, message) }

func chooseTown(state State, id string, offers []TownOffer) (State, error) {
	if state.Town != nil {
		if state.Town.ID == id {
			return state, nil
		}
		return state, invalid("this ruler already established a town")
	}
	for _, offer := range offers {
		if offer.ID == id {
			state.Town = &Town{TownOffer: offer, Services: []string{"guild", "temple"}}
			switch offer.ID {
			case "westgate-ford":
				state.Town.Stores = []Stock{{"stone", 8}}
			case "stoneford-rise":
				state.Town.Stores = []Stock{{"grain", 10}, {"stone", 4}}
			default:
				state.Town.Stores = []Stock{{"grain", 8}}
			}
			state.Purse = FoundingPurse
			return state, nil
		}
	}
	return state, invalid("choose one of the surveyed towns")
}

// Arrows counts all stacks, including supplies carried for a readied bow.
func (h Hero) Arrows() int {
	n := 0
	for _, item := range h.Gear.Pack {
		if item.ID == "arrow" {
			n += item.Quantity
		}
	}
	return n
}

// RestockArrows tops up a bow user's issued quiver at the home inn.
func (h *Hero) RestockArrows() bool {
	if h.EquippedWeapon().Ammunition != "arrow" && h.Gear.Weapon.Ammunition != "arrow" {
		return false
	}
	missing := 20 - h.Arrows()
	if missing <= 0 {
		return false
	}
	h.Gear.Pack = slices.Clone(h.Gear.Pack)
	for i := range h.Gear.Pack {
		if h.Gear.Pack[i].ID == "arrow" {
			h.Gear.Pack[i].Quantity += missing
			return true
		}
	}
	h.Gear.Pack = append(h.Gear.Pack, Item{ID: "arrow", Name: "Arrows", Quantity: missing})
	return true
}

// DisplayNames assigns presentation-only suffixes in marching order.
type DisplayNames map[string]bool

func (used DisplayNames) Next(name string) string {
	candidate := name
	for n := 2; used[strings.ToLower(candidate)]; n++ {
		candidate = fmt.Sprintf("%s (%d)", name, n)
	}
	used[strings.ToLower(candidate)] = true
	return candidate
}

// AvailableName avoids namesakes in generated drafts and recruitment offers.
func AvailableName(preferred string, heroes []Hero) string {
	for _, name := range []string{preferred, "Brin", "Nessa", "Hale", "Aisla", "Tern", "Rowan"} {
		if !slices.ContainsFunc(heroes, func(h Hero) bool { return strings.EqualFold(h.Name, name) }) {
			return name
		}
	}
	// Only companies with fewer than six heroes can recruit.
	return preferred
}

func beginHero(state State, class Class, id string) (State, error) {
	if state.Pending != nil {
		return state, invalid("save or cancel the current hero first")
	}
	if id != "" {
		index := heroIndex(state, id)
		if index < 0 {
			return state, invalid("this hero is absent from the lineup")
		}
		draft := state.Heroes[index].draft()
		state.Pending = &draft
		return state, nil
	}
	if len(state.Heroes) >= MaxHeroes {
		return state, invalid("the company already fields six heroes")
	}
	draft, err := DefaultDraft(class)
	if err != nil {
		return state, err
	}
	draft.Name = AvailableName(draft.Name, state.Heroes)
	state.Pending = &draft
	return state, nil
}

func updateDraft(state State, draft *Draft) (State, error) {
	if state.Pending == nil || draft == nil {
		return state, invalid("open a hero editor first")
	}
	if draft.HeroID != "" && draft.HeroID != state.Pending.HeroID {
		return state, invalid("the draft belongs to another hero")
	}
	if err := draft.validate(false); err != nil {
		return state, err
	}
	updated := *draft
	updated.HeroID = state.Pending.HeroID
	if updated.HeroID != "" {
		index := heroIndex(state, updated.HeroID)
		if index < 0 {
			return state, invalid("this hero is absent from the lineup")
		}
		savedGender := state.Heroes[index].Gender.Effective()
		if updated.Gender != "" && updated.Gender != savedGender {
			return state, invalid("only an operator can change a saved hero's gender")
		}
		updated.Gender = savedGender
	} else if updated.Gender == "" {
		updated.Gender = state.Pending.Gender
	}
	updated.Prepared = slices.Clone(draft.Prepared)
	state.Pending = &updated
	return state, nil
}

func rollDraft(state State, seed uint64) (State, error) {
	if state.Pending == nil {
		return state, invalid("open a hero editor first")
	}
	updated := *state.Pending
	scores, err := RollScores(updated.Class, seed)
	if err != nil {
		return state, err
	}
	updated.Scores = scores
	state.Pending = &updated
	return state, nil
}

func saveHero(state State) (State, error) {
	if state.Pending == nil {
		return state, invalid("open a hero editor first")
	}
	draft := *state.Pending
	if err := draft.validate(true); err != nil {
		return state, err
	}
	if draft.HeroID == "" {
		if len(state.Heroes) >= MaxHeroes {
			return state, invalid("the company already fields six heroes")
		}
		state.NextHero++
		draft.HeroID = fmt.Sprintf("hero-%d", state.NextHero)
		state.Heroes = append(slices.Clone(state.Heroes), draft.hero(state.Town.ID))
	} else {
		index := heroIndex(state, draft.HeroID)
		if index < 0 {
			return state, invalid("this hero is absent from the lineup")
		}
		draft.Gender = state.Heroes[index].Gender.Effective()
		state.Heroes = slices.Clone(state.Heroes)
		state.Heroes[index] = draft.hero(state.Town.ID)
	}
	state.Pending = nil
	return state, nil
}

func removeHero(state State, id string) (State, error) {
	index := heroIndex(state, id)
	if index < 0 {
		return state, invalid("this hero is absent from the lineup")
	}
	state.Heroes = slices.Delete(slices.Clone(state.Heroes), index, index+1)
	if state.Pending != nil && state.Pending.HeroID == id {
		state.Pending = nil
	}
	return state, nil
}

func reorder(state State, order []string) (State, error) {
	if len(order) != len(state.Heroes) {
		return state, invalid("the new order must include every fielded hero once")
	}
	ordered := make([]Hero, 0, len(order))
	seen := make(map[string]bool, len(order))
	for _, id := range order {
		index := heroIndex(state, id)
		if index < 0 || seen[id] {
			return state, invalid("the new order must include every fielded hero once")
		}
		seen[id] = true
		ordered = append(ordered, state.Heroes[index])
	}
	state.Heroes = ordered
	return state, nil
}

func changeAppearance(state State, id string, appearance *Appearance) (State, error) {
	index := heroIndex(state, id)
	if index < 0 || appearance == nil {
		return state, invalid("choose a hero and appearance")
	}
	if !validAppearance(*appearance) {
		return state, invalid("choose an available face and palette")
	}
	state.Heroes = slices.Clone(state.Heroes)
	state.Heroes[index].Appearance = *appearance
	return state, nil
}

func heroIndex(state State, id string) int {
	return slices.IndexFunc(state.Heroes, func(hero Hero) bool { return hero.ID == id })
}

type FormationSlot struct {
	HeroID string `json:"hero_id"`
	Rank   int    `json:"rank"`
	File   int    `json:"file"`
}

func (s State) Formation() []FormationSlot {
	slots := make([]FormationSlot, 0, len(s.Heroes))
	for index, hero := range s.Heroes {
		slots = append(slots, FormationSlot{hero.ID, index/2 + 1, index%2 + 1})
	}
	return slots
}
