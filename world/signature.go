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

type SignaturePackInstall struct {
	WorldID string `json:"world_id"`
	Source  []byte `json:"source"`
}

type SignaturePackVersion struct {
	Version string `json:"version"`
}

// InstallSignaturePack makes a pack the one new signature encounters use.
func (c *Client) InstallSignaturePack(ctx context.Context, req SignaturePackInstall) (SignaturePackVersion, error) {
	var version SignaturePackVersion
	err := c.call(ctx, http.MethodPost, "/v1/admin/signature-pack", req, &version)
	return version, err
}

// SignatureSites lists the rescue sites from the world's active pack.
func (c *Client) SignatureSites(ctx context.Context, scope Scope) ([]expedition.SignatureSite, error) {
	var sites []expedition.SignatureSite
	err := c.call(ctx, http.MethodPost, "/v1/signature/sites", scope, &sites)
	return sites, err
}
