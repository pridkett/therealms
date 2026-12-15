package world

import (
	"context"
	"github.com/pridkett/therealms/internal/travel"
	"net/http"
)

type Persona struct {
	ID          string `json:"npc_id"`
	Voice       string `json:"voice"`
	Goal        string `json:"goal"`
	Mode        string `json:"autonomy" jsonschema:"scripted, reactive or autonomous"`
	Engine      string `json:"dialogue" jsonschema:"inherit, builtin or llm"`
	Mail        bool   `json:"mail"`
	Sociability int    `json:"sociability"`
	Discretion  int    `json:"discretion"`
	Friend      string `json:"friend,omitempty"`
	Revision    int    `json:"revision"`
}
type Feeling struct {
	Trust      int `json:"trust"`
	Respect    int `json:"respect"`
	Fear       int `json:"fear"`
	Resentment int `json:"resentment"`
}
type Memory struct {
	ID     string `json:"id"`
	Day    string `json:"day"`
	Source string `json:"source"`
	Text   string `json:"text"`
	Pinned bool   `json:"pinned"`
}
type Decision struct {
	Message string `json:"message,omitempty"`
	Day     string `json:"day"`
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Text    string `json:"text"`
}
type Relationship struct {
	NPC      string `json:"npc_id"`
	Ruler    string `json:"ruler_id"`
	Revision int    `json:"revision"`
	Feeling
	Notes      []Memory   `json:"memories,omitempty"`
	History    []Decision `json:"decisions,omitempty"`
	Promise    string     `json:"commitment,omitempty"`
	LastLetter string     `json:"last_letter,omitempty"`
	Pending    string     `json:"pending,omitempty"`
	LastVisit  string     `json:"last_visit,omitempty"`
	LastFavor  string     `json:"last_favor,omitempty"`
}
type Rumor struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	Text string `json:"text"`
	Day  string `json:"day"`
	Hops int    `json:"hops"`
}
type SocialQuery struct {
	NPC   string `json:"npc_id,omitempty"`
	Ruler string `json:"ruler_id,omitempty"`
	Rumor string `json:"rumor_id,omitempty"`
}
type MemoryChange struct {
	NPC       string   `json:"npc_id"`
	Ruler     string   `json:"ruler_id"`
	Revision  int      `json:"revision"`
	Operation string   `json:"operation" jsonschema:"add, edit, forget, pin, unpin, clear, consolidate or relationship"`
	ID        string   `json:"memory_id,omitempty"`
	Text      string   `json:"text,omitempty"`
	Feeling   *Feeling `json:"feeling,omitempty"`
}
type NewsSeed struct {
	NPC  string `json:"npc_id"`
	Text string `json:"text"`
}
type SocialRequest struct {
	WorldID string `json:"world_id"`
	SocialQuery
	Profile *Persona      `json:"profile,omitempty"`
	Change  *MemoryChange `json:"change,omitempty"`
	Seed    *NewsSeed     `json:"seed,omitempty"`
}
type SocialView struct {
	Profiles []Persona      `json:"profiles,omitempty"`
	Bonds    []Relationship `json:"relationships,omitempty"`
	News     []Rumor        `json:"rumors,omitempty"`
	Preview  *Decision      `json:"preview,omitempty"`
}
type Person struct {
	ID          string     `json:"npc_id"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`
	Site        string     `json:"site"`
	Hex         travel.Hex `json:"hex"`
	Disposition string     `json:"disposition"`
	Quests      []string   `json:"quests"`
	Nearby      bool       `json:"nearby"`
	Actions     []string   `json:"actions,omitempty"`
	History     []Decision `json:"history,omitempty"`
	Promise     string     `json:"commitment,omitempty"`
	Pending     bool       `json:"letter_pending"`
	Revision    int        `json:"revision"`
}
type People struct {
	People []Person `json:"people"`
	Rumors []Rumor  `json:"rumors,omitempty"`
}
type Conversation struct {
	NPC       string `json:"npc_id"`
	CommandID string `json:"command_id"`
	Revision  int    `json:"expected_revision"`
	Action    string `json:"action" jsonschema:"Use a returned action from get_conversation"`
	Message   string `json:"message,omitempty"`
}
type ConversationOrder struct {
	Scope
	Conversation
}

func (c *Client) People(ctx context.Context, q Scope) (People, error) {
	var out People
	err := c.call(ctx, http.MethodPost, "/v1/people", q, &out)
	return out, err
}
func (c *Client) Converse(ctx context.Context, q ConversationOrder) (Decision, error) {
	var out Decision
	err := c.call(ctx, http.MethodPost, "/v1/people/order", q, &out)
	return out, err
}
func (c *Client) Social(ctx context.Context, q SocialRequest) (SocialView, error) {
	var out SocialView
	err := c.call(ctx, http.MethodPost, "/v1/admin/people", q, &out)
	return out, err
}
