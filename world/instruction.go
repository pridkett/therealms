package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/founder"
)

type GuildLesson struct {
	Hero            founder.Hero     `json:"hero"`
	NextLevel       int              `json:"next_level,omitempty"`
	MinimumXP       int64            `json:"minimum_experience,omitempty"`
	Tuition         int              `json:"tuition,omitempty"`
	HPGain          int              `json:"hit_points_gained,omitempty"`
	ProficiencyGain int              `json:"proficiency_gained,omitempty"`
	NextRank        int              `json:"next_school_rank,omitempty"`
	Ready           bool             `json:"ready_to_train"`
	Unavailable     string           `json:"unavailable,omitempty"`
	Inductions      []founder.School `json:"available_inductions,omitempty"`
}

type GuildInstruction struct {
	Hall     *PublicRuler     `json:"guildhall,omitempty"`
	Town     string           `json:"town,omitempty"`
	Sponsor  string           `json:"sponsor_town,omitempty"`
	Gold     int              `json:"available_town_gold"`
	Ceiling  int              `json:"generalist_ceiling"`
	Slots    int              `json:"master_school_slots"`
	Schools  []founder.School `json:"schools"`
	Lessons  []GuildLesson    `json:"lessons"`
	Revision int64            `json:"company_revision"`
}

type InstructionOrder struct {
	Scope
	CommandID  string             `json:"command_id"`
	Action     string             `json:"action"`
	HeroID     string             `json:"hero_id"`
	Revision   int64              `json:"expected_company_revision"`
	Discipline founder.Discipline `json:"discipline,omitempty"`
}

type InstructionReceipt struct {
	CommandID string           `json:"command_id"`
	Paid      int              `json:"gold_paid"`
	Guild     GuildInstruction `json:"guild"`
}

func (c *Client) GuildInstruction(ctx context.Context, scope Scope) (GuildInstruction, error) {
	var response GuildInstruction
	err := c.call(ctx, http.MethodPost, "/v1/guild/instruction", scope, &response)
	return response, err
}

func (c *Client) OrderInstruction(ctx context.Context, req InstructionOrder) (InstructionReceipt, error) {
	var receipt InstructionReceipt
	err := c.call(ctx, http.MethodPost, "/v1/guild/instruction/order", req, &receipt)
	return receipt, err
}
