package world

import (
	"context"
	"net/http"

	"github.com/pridkett/therealms/internal/expedition"
)

const OrchardSite = expedition.OrchardSite

type OrchardPackInstall struct {
	WorldID string `json:"world_id"`
	Source  []byte `json:"source"`
}

type OrchardPackVersion struct {
	Namespace string `json:"namespace"`
	Version   string `json:"version"`
}

func (c *Client) Orchard(ctx context.Context, scope Scope) (WestgateScene, error) {
	var scene WestgateScene
	err := c.call(ctx, http.MethodPost, "/v1/orchard/scene", scope, &scene)
	return scene, err
}

func (c *Client) StartOrchard(ctx context.Context, req WestgateStart) (WestgateReceipt, error) {
	var receipt WestgateReceipt
	err := c.call(ctx, http.MethodPost, "/v1/orchard/start", req, &receipt)
	return receipt, err
}

func (c *Client) OrderOrchard(ctx context.Context, req WestgateOrder) (WestgateReceipt, error) {
	var receipt WestgateReceipt
	err := c.call(ctx, http.MethodPost, "/v1/orchard/order", req, &receipt)
	return receipt, err
}

func (c *Client) PreviewOrchard(ctx context.Context, req WestgatePreview) (expedition.MovePreview, error) {
	var path expedition.MovePreview
	err := c.call(ctx, http.MethodPost, "/v1/orchard/preview", req, &path)
	return path, err
}

func (c *Client) PreviewOrchardSpell(ctx context.Context, req WestgatePreview) (expedition.SpellPreview, error) {
	var preview expedition.SpellPreview
	err := c.call(ctx, http.MethodPost, "/v1/orchard/preview-spell", req, &preview)
	return preview, err
}

func (c *Client) InstallOrchardPack(ctx context.Context, req OrchardPackInstall) (OrchardPackVersion, error) {
	var version OrchardPackVersion
	err := c.call(ctx, http.MethodPost, "/v1/admin/orchard-pack", req, &version)
	return version, err
}
