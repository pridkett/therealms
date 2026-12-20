package worker

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// Westgate item IDs include the appearance seed. Use an opaque reference
// for one listed item revision in one session. A restart invalidates old
// selections. Resolve only after the normal receipt lookup so retries work.
var selectionKey = []byte(rand.Text())

func itemRef(session, list string, item world.EquipmentItem) string {
	return selectionRef(session, list, item.Revision, item.ID)
}

func selectionRef(session, list string, revision int64, id string) string {
	mac := hmac.New(sha256.New, selectionKey)
	fmt.Fprintf(mac, "%s\x00%s\x00%d\x00%s", session, list, revision, id)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

func listedItem(session, list, ref string, items []world.EquipmentItem) string {
	for _, item := range items {
		if itemRef(session, list, item) == ref {
			return item.ID
		}
	}
	return ""
}

type gearMember struct {
	Arrows *int       `json:"arrows,omitempty"`
	Hero   rosterName `json:"hero"`
	Weapon string     `json:"weapon"`
	Points *int       `json:"available_points,omitempty"`
}

type gearItem struct {
	ID          string                `json:"id"`
	Revision    int64                 `json:"revision"`
	Name        string                `json:"name"`
	Holder      string                `json:"holder,omitempty"`
	Readied     bool                  `json:"readied,omitempty"`
	AP          int                   `json:"ap"`
	Range       int                   `json:"range"`
	DamageSides int                   `json:"damage_sides"`
	Signature   string                `json:"signature,omitempty"`
	Choices     []founder.Enchantment `json:"choices"`
	Investor    string                `json:"investor,omitempty"`
	Enchantment string                `json:"enchantment,omitempty"`
	Rank        int                   `json:"rank,omitempty"`
}

type gearMCPView struct {
	Revision int64        `json:"company_revision"`
	Workshop string       `json:"workshop,omitempty"`
	Afield   bool         `json:"afield,omitempty"`
	Members  []gearMember `json:"members"`
	Items    []gearItem   `json:"items"`
}

type gearMCPReceipt struct {
	CommandID string      `json:"command_id"`
	View      gearMCPView `json:"equipment"`
}

func visibleGear(session string, v world.EquipmentView) gearMCPView {
	out := gearMCPView{Revision: v.Revision, Workshop: v.Workshop, Afield: v.Afield, Members: []gearMember{}, Items: []gearItem{}}
	canEnchant := map[string]bool{}
	for _, item := range v.Items {
		w := item.Spec.Weapon
		out.Items = append(out.Items, gearItem{ID: itemRef(session, "equipment", item), Revision: item.Revision, Name: w.Name,
			Holder: item.Holder, Readied: item.Readied, AP: w.AP, Range: w.Range, DamageSides: w.DamageSides,
			Signature: item.Spec.Signature, Choices: item.Spec.Choices, Investor: item.Investor, Enchantment: item.Enchantment, Rank: item.Rank})
		if !v.Afield && v.Workshop != "" && item.Holder != "" && item.Rank < 2 {
			canEnchant[item.Holder] = true
		}
	}
	names := founder.DisplayNames{}
	for _, m := range v.Members {
		h := m.Hero
		member := gearMember{Hero: rosterName{h.ID, names.Next(h.Name)}, Weapon: h.EquippedWeapon().Name}
		if h.EquippedWeapon().Ammunition == "arrow" {
			member.Arrows = new(h.Arrows())
		}
		if canEnchant[h.ID] {
			member.Points = &m.Points
		}
		out.Members = append(out.Members, member)
	}
	return out
}

type giftMCPItem struct {
	ID        string `json:"id"`
	Revision  int64  `json:"revision"`
	Name      string `json:"name"`
	Holder    string `json:"holder,omitempty"`
	Depositor string `json:"depositor,omitempty"`
	Enchanted bool   `json:"enchanted,omitempty"`
}

type giftMCPTransfer struct {
	Name        string `json:"name"`
	Depositor   string `json:"depositor"`
	Withdrawer  string `json:"withdrawer,omitempty"`
	WithdrawnOn string `json:"withdrawn_on,omitempty"`
}

func visibleTransfer(e world.ChestEntry) giftMCPTransfer {
	out := giftMCPTransfer{Name: e.Item.Spec.Weapon.Name, Depositor: e.Depositor.Name}
	if e.Withdrawer != nil {
		out.Withdrawer, out.WithdrawnOn = e.Withdrawer.Name, e.WithdrawnOn
	}
	return out
}

type chestMCPView struct {
	Town       string            `json:"town,omitempty"`
	Allowed    bool              `json:"allowed"`
	Origin     string            `json:"origin,omitempty"`
	At         *travel.Hex       `json:"at,omitempty"`
	Controller string            `json:"controller,omitempty"`
	Revision   int64             `json:"company_revision,omitempty"`
	Members    []gearMember      `json:"members,omitempty"`
	Deposit    []giftMCPItem     `json:"deposit_candidates,omitempty"`
	Stored     []giftMCPItem     `json:"stored,omitempty"`
	Recent     []giftMCPTransfer `json:"recent_withdrawals,omitempty"`
}

type chestMCPReceipt struct {
	CommandID string          `json:"command_id"`
	Transfer  giftMCPTransfer `json:"transfer"`
	Chest     chestMCPView    `json:"chest"`
}

func visibleChest(session string, v world.TownChest) chestMCPView {
	out := chestMCPView{Town: v.Town, Allowed: v.Allowed}
	if !v.Allowed {
		return out
	}
	out.Origin, out.At, out.Revision = v.Origin, &v.At, v.Revision
	if v.Controller != nil {
		out.Controller = v.Controller.Name
	}
	names := founder.DisplayNames{}
	for _, m := range v.Members {
		name := names.Next(m.Hero.Name)
		if h := m.Hero; h.Condition() == founder.Conscious && len(v.Stored) > 0 {
			out.Members = append(out.Members, gearMember{Hero: rosterName{h.ID, name}, Weapon: h.EquippedWeapon().Name})
		}
	}
	for _, item := range v.Deposit {
		out.Deposit = append(out.Deposit, giftMCPItem{ID: itemRef(session, "deposit", item), Revision: item.Revision, Name: item.Spec.Weapon.Name, Holder: item.Holder})
	}
	for _, entry := range v.Stored {
		item := entry.Item
		out.Stored = append(out.Stored, giftMCPItem{ID: itemRef(session, "withdraw", item), Revision: item.Revision, Name: item.Spec.Weapon.Name, Depositor: entry.Depositor.Name, Enchanted: item.Rank > 0})
	}
	for _, entry := range v.Recent {
		out.Recent = append(out.Recent, visibleTransfer(entry))
	}
	return out
}
