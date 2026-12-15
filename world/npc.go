package world

import (
	"context"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"net/http"
)

type NPCPost struct {
	RulerID     string           `json:"ruler_id"`
	Name        string           `json:"name"`
	At          expedition.Point `json:"at"`
	PackVersion string           `json:"pack_version"`
}

type OperatorNPC struct {
	ID        string           `json:"npc_id"`
	Name      string           `json:"name"`
	Original  string           `json:"pack_name"`
	Revision  string           `json:"revision"`
	Role      string           `json:"role"`
	Faction   string           `json:"faction"`
	Motive    string           `json:"motive"`
	Site      string           `json:"site"`
	SiteName  string           `json:"site_name"`
	Hex       travel.Hex       `json:"hex"`
	Post      expedition.Point `json:"post"`
	Quests    []string         `json:"quests"`
	Instances []NPCPost        `json:"instances,omitempty"`
}
type NPCQuery struct {
	WorldID string `json:"world_id"`
	ID      string `json:"npc_id,omitempty"`
}
type NPCList struct {
	NPCs []OperatorNPC `json:"npcs"`
}
type NPCEdit struct {
	WorldID string `json:"world_id"`
	NPCRename
}
type NPCRename struct {
	ID       string `json:"npc_id"`
	Revision string `json:"revision"`
	Name     string `json:"name" jsonschema:"Display name for new encounters. Empty restores the current pack name."`
}

func (c *Client) OperatorNPCs(ctx context.Context, q NPCQuery) (NPCList, error) {
	var out NPCList
	err := c.call(ctx, http.MethodPost, "/v1/admin/npcs", q, &out)
	return out, err
}
func (c *Client) EditNPC(ctx context.Context, q NPCEdit) (OperatorNPC, error) {
	var out OperatorNPC
	err := c.call(ctx, http.MethodPost, "/v1/admin/npcs/edit", q, &out)
	return out, err
}
