package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/expedition"
)

type SiteScope struct {
	Scope
	Site string `json:"site"`
}

func (c *Client) Signature(ctx context.Context, req SiteScope) (WestgateScene, error) {
	var out WestgateScene
	err := c.call(ctx, http.MethodPost, "/v1/signature/scene", req, &out)
	return out, err
}

func (c *Client) StartSignature(ctx context.Context, req WestgateStart) (WestgateReceipt, error) {
	var out WestgateReceipt
	err := c.call(ctx, http.MethodPost, "/v1/signature/start", req, &out)
	return out, err
}

func (c *Client) OrderSignature(ctx context.Context, req WestgateOrder) (WestgateReceipt, error) {
	var out WestgateReceipt
	err := c.call(ctx, http.MethodPost, "/v1/signature/order", req, &out)
	return out, err
}

func (c *Client) PreviewSignature(ctx context.Context, req WestgatePreview) (expedition.MovePreview, error) {
	var out expedition.MovePreview
	err := c.call(ctx, http.MethodPost, "/v1/signature/preview", req, &out)
	return out, err
}

func (c *Client) PreviewSignatureSpell(ctx context.Context, req WestgatePreview) (expedition.SpellPreview, error) {
	var out expedition.SpellPreview
	err := c.call(ctx, http.MethodPost, "/v1/signature/preview-spell", req, &out)
	return out, err
}
