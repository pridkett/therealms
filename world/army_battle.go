package world

import (
	"context"
	"net/http"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/travel"
)

type FieldBattle struct {
	Siege     string           `json:"siege_id,omitempty"`
	Wagon     string           `json:"contested_wagon,omitempty"`
	Decision  time.Time        `json:"decision_due,omitempty"`
	ID        string           `json:"id"`
	Revision  int64            `json:"revision"`
	At        travel.Hex       `json:"at"`
	Attacking string           `json:"attacking_army"`
	Defending string           `json:"defending_army"`
	Scene     armybattle.State `json:"scene"`
}

type FieldTarget struct {
	OwnArmy string      `json:"your_army"`
	Ruler   PublicRuler `json:"other_ruler"`
	Army    string      `json:"other_army"`
	At      travel.Hex  `json:"at"`
}

type FieldBattles struct {
	Battles []FieldBattle `json:"battles"`
	Targets []FieldTarget `json:"targets"`
}

type FieldBattleStart struct {
	Scope
	CommandID string `json:"command_id"`
	Army      string `json:"your_army"`
	Opponent  string `json:"other_ruler_id"`
	Target    string `json:"other_army"`
	Heroes    bool   `json:"include_company"`
}

type FieldBattleOrder struct {
	Scope
	CommandID string           `json:"command_id"`
	Battle    string           `json:"battle_id"`
	Revision  int64            `json:"expected_revision"`
	Order     armybattle.Order `json:"order"`
}

type FieldBattleReceipt struct {
	CommandID string      `json:"command_id"`
	Battle    FieldBattle `json:"battle"`
}

func (c *Client) FieldBattles(ctx context.Context, scope Scope) (FieldBattles, error) {
	var view FieldBattles
	err := c.call(ctx, http.MethodPost, "/v1/army/battles", scope, &view)
	return view, err
}

func (c *Client) StartFieldBattle(ctx context.Context, in FieldBattleStart) (FieldBattleReceipt, error) {
	var out FieldBattleReceipt
	err := c.call(ctx, http.MethodPost, "/v1/army/battles/start", in, &out)
	return out, err
}

func (c *Client) OrderFieldBattle(ctx context.Context, in FieldBattleOrder) (FieldBattleReceipt, error) {
	var out FieldBattleReceipt
	err := c.call(ctx, http.MethodPost, "/v1/army/battles/order", in, &out)
	return out, err
}
