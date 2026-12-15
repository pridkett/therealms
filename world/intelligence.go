package world

import (
	"context"
	"net/http"

	"github.com/pridkett/doorgames-common/llm"
)

// The endpoint and credentials belong to the worker process. Only the
// non-secret policy below may be written to a realm or changed over MCP.
type InferencePolicy struct {
	API        llm.API `json:"api,omitempty" jsonschema:"chat-completions, responses or messages from available_apis"`
	Revision   int64   `json:"revision"`
	Enabled    bool    `json:"enabled"`
	Model      string  `json:"model"`
	Requests   int     `json:"daily_requests"`
	Input      int     `json:"daily_input_tokens"`
	Output     int     `json:"daily_output_tokens"`
	Timeout    int     `json:"timeout_seconds"`
	Background bool    `json:"background"`
}

type InferenceUsage struct {
	Day       string `json:"board_day"`
	Requests  int    `json:"requests"`
	Input     int    `json:"input_tokens"`
	Output    int    `json:"output_tokens"`
	Generated int    `json:"generated"`
	Fallback  int    `json:"fallback"`
}
type InferenceStatus struct {
	APIs       []llm.API       `json:"available_apis"`
	Provider   string          `json:"provider"`
	Endpoint   string          `json:"endpoint"`
	Configured bool            `json:"configured"`
	Policy     InferencePolicy `json:"policy"`
	Usage      InferenceUsage  `json:"usage"`
	Result     string          `json:"result,omitempty"`
}
type InferenceRequest struct {
	WorldID string           `json:"world_id"`
	Policy  *InferencePolicy `json:"policy,omitempty"`
	Test    bool             `json:"test,omitempty"`
}

func (c *Client) Inference(ctx context.Context, q InferenceRequest) (InferenceStatus, error) {
	var out InferenceStatus
	err := c.call(ctx, http.MethodPost, "/v1/admin/inference", q, &out)
	return out, err
}
