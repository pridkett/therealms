package world

import (
	"context"
	"net/http"
)

type NPCMemoryFilter struct {
	NPCID   string `json:"npc_id"`
	RulerID string `json:"ruler_id,omitempty"`
	After   int64  `json:"after_cursor,omitempty"`
}
type NPCMemoryQuery struct {
	WorldID string `json:"world_id"`
	NPCMemoryFilter
}

type NPCMemory struct {
	Cursor     int64  `json:"cursor"`
	Sender     string `json:"sender_id"`
	SenderName string `json:"sender_name"`
	Recipient  string `json:"npc_id"`
	RulerID    string `json:"ruler_id"`
	Day        string `json:"board_day"`
	Event      string `json:"event"`
	Revision   int64  `json:"orchard_revision"`
}
type NPCMemories struct {
	Entries []NPCMemory `json:"entries"`
	Next    int64       `json:"next_cursor"`
	More    bool        `json:"more"`
}

func (c *Client) NPCMemories(ctx context.Context, q NPCMemoryQuery) (NPCMemories, error) {
	var out NPCMemories
	err := c.call(ctx, http.MethodPost, "/v1/admin/npcs/memories", q, &out)
	return out, err
}
