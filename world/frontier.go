package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/frontier"
)

type FrontierSurvey struct {
	Sites       []frontier.Offer `json:"settlement_offers"`
	Known       []frontier.Tile  `json:"known_hexes"`
	Settlements []Settlement     `json:"settlements,omitempty"`
}

func (c *Client) SurveyFrontier(ctx context.Context, scope Scope) (FrontierSurvey, error) {
	var survey FrontierSurvey
	err := c.call(ctx, http.MethodPost, "/v1/frontier/survey", scope, &survey)
	return survey, err
}
