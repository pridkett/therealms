package world

import (
	"context"
	"net/http"
	"net/url"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultWorldCover = "valley"
	RiverWorldCover   = "river"
	UplandWorldCover  = "uplands"
)

type RealmProfile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Cover string `json:"cover"`
}

type CreateRealm struct {
	ParentID    string         `json:"parent_id"`
	RequestID   string         `json:"request_id"`
	Name        string         `json:"name"`
	PlayerLimit *int64         `json:"player_limit"`
	Movement    *MovementRules `json:"movement,omitempty"`
}

type RealmConfiguration struct {
	RealmProfile
	PlayerLimit *int64        `json:"player_limit"`
	PlayerCount int64         `json:"player_count"`
	ArtRevision string        `json:"art_revision"`
	ArtPacks    []ArtSkinInfo `json:"art_packs,omitempty"`
}

type RealmSettings struct {
	Name        string `json:"name"`
	PlayerLimit *int64 `json:"player_limit"`
}

type UpdateRealm struct {
	ID          string         `json:"id"`
	Settings    *RealmSettings `json:"settings,omitempty"`
	Cover       string         `json:"cover,omitempty"`
	ArtRevision string         `json:"art_revision,omitempty"`
}

func ValidRealmName(name string) bool {
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 48 {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// ForRealm addresses a managed world on this installation's private socket.
func (c *Client) ForRealm(id string) *Client {
	return &Client{http: c.http, prefix: "/realms/" + url.PathEscape(id)}
}

func (c *Client) RealmCatalog(ctx context.Context, root string) ([]RealmProfile, error) {
	var realms []RealmProfile
	query := url.Values{"world_id": {root}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/realms?"+query, nil, &realms)
	return realms, err
}

func (c *Client) CreateRealm(ctx context.Context, request CreateRealm) (RealmProfile, error) {
	var profile RealmProfile
	err := c.call(ctx, http.MethodPost, "/v1/admin/realms", request, &profile)
	return profile, err
}

func (c *Client) RealmConfiguration(ctx context.Context, id string) (RealmConfiguration, error) {
	var config RealmConfiguration
	query := url.Values{"world_id": {id}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/admin/realm?"+query, nil, &config)
	return config, err
}

func (c *Client) UpdateRealm(ctx context.Context, edit UpdateRealm) error {
	return c.call(ctx, http.MethodPatch, "/v1/admin/realm", edit, &struct{}{})
}
