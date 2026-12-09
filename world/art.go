package world

import (
	"context"
	"net/http"
	"net/url"
)

// BuiltinArtRevision identifies the art used by encounters saved before art
// pinning and by worlds with no active replacement.
const BuiltinArtRevision = "westgate-builtin-0"

type ArtAsset struct {
	ID           string   `json:"id"`
	Origin       string   `json:"origin"`
	PermittedUse string   `json:"permitted_use"`
	DyeColors    []string `json:"dye_colors,omitempty"`
	PNG          []byte   `json:"png"`
}

type ArtSkin struct {
	Format    string     `json:"format"`
	Namespace string     `json:"namespace"`
	Version   string     `json:"version"`
	Assets    []ArtAsset `json:"assets"`
}

type ArtSkinInfo struct {
	Revision   string `json:"revision"`
	Namespace  string `json:"namespace"`
	Version    string `json:"version"`
	AssetCount int    `json:"asset_count"`
}

type ArtSkinSnapshot struct {
	ArtSkinInfo
	Assets []ArtAsset `json:"assets"`
}

type InstallArtRequest struct {
	WorldID string  `json:"world_id"`
	Skin    ArtSkin `json:"skin"`
}

// ArtSkin reads an immutable art revision through the worker's private socket.
func (c *Client) ArtSkin(ctx context.Context, worldID, revision string) (ArtSkinSnapshot, error) {
	var result ArtSkinSnapshot
	query := url.Values{"world_id": {worldID}, "revision": {revision}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/art?"+query, nil, &result)
	return result, err
}

func (c *Client) ArtStatus(ctx context.Context, worldID string) (ArtSkinInfo, error) {
	var info ArtSkinInfo
	query := url.Values{"world_id": {worldID}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/admin/art?"+query, nil, &info)
	return info, err
}

func (c *Client) InstallArt(ctx context.Context, worldID string, skin ArtSkin) (ArtSkinInfo, error) {
	var info ArtSkinInfo
	err := c.call(ctx, http.MethodPost, "/v1/admin/art", InstallArtRequest{WorldID: worldID, Skin: skin}, &info)
	return info, err
}

func (c *Client) UseBuiltinArt(ctx context.Context, worldID string) (ArtSkinInfo, error) {
	var info ArtSkinInfo
	query := url.Values{"world_id": {worldID}}.Encode()
	err := c.call(ctx, http.MethodDelete, "/v1/admin/art?"+query, nil, &info)
	return info, err
}
