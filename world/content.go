package world

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

type ContentPackInfo struct {
	Namespace string `json:"namespace"`
	Version   string `json:"version"`
	Rules     string `json:"rules"`
}

type InstallContentRequest struct {
	WorldID string          `json:"world_id"`
	Pack    json.RawMessage `json:"pack"`
}

func (c *Client) ContentStatus(ctx context.Context, worldID string) (ContentPackInfo, error) {
	return c.contentStatus(ctx, http.MethodGet, worldID)
}

func (c *Client) UseBuiltinContent(ctx context.Context, worldID string) (ContentPackInfo, error) {
	return c.contentStatus(ctx, http.MethodDelete, worldID)
}

func (c *Client) contentStatus(ctx context.Context, method, worldID string) (ContentPackInfo, error) {
	var info ContentPackInfo
	query := url.Values{"world_id": {worldID}}.Encode()
	err := c.call(ctx, method, "/v1/admin/content?"+query, nil, &info)
	return info, err
}

func (c *Client) InstallContent(ctx context.Context, worldID string, pack json.RawMessage) (ContentPackInfo, error) {
	var info ContentPackInfo
	err := c.call(ctx, http.MethodPost, "/v1/admin/content", InstallContentRequest{WorldID: worldID, Pack: pack}, &info)
	return info, err
}
