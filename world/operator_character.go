package world

import (
	"context"
	"net/http"
	"net/url"

	"github.com/pridkett/therealms/internal/founder"
)

type OperatorCharacterRef struct {
	WorldID string `json:"world_id"`
	RulerID string `json:"ruler_id"`
	HeroID  string `json:"hero_id"`
}

type OperatorCharacter struct {
	OperatorCharacterRef
	RulerName       string                   `json:"ruler_name"`
	Revision        int64                    `json:"revision"`
	Active          bool                     `json:"active"`
	EncounterLocked bool                     `json:"encounter_locked"`
	Reserve         bool                     `json:"reserve,omitempty"`
	Hero            founder.Hero             `json:"hero"`
	CompanyGold     int                      `json:"company_gold"`
	Catalog         OperatorCharacterCatalog `json:"catalog"`
}

type OperatorCharacterCatalog struct {
	Classes     []FounderClass             `json:"classes"`
	Ancestries  []founder.AncestryOption   `json:"ancestries"`
	Backgrounds []founder.BackgroundOption `json:"backgrounds"`
	Weapons     []founder.Weapon           `json:"weapons"`
	Armor       []founder.Armor            `json:"armor"`
	Spells      []founder.Spell            `json:"spells"`
	Inventory   []founder.Item             `json:"inventory"`
}

// OperatorCharacterChanges is a patch to saved character data. A nil field
// preserves its previous value. An empty pack or preparation clears the list.
type OperatorCharacterChanges struct {
	Revive         bool                   `json:"revive,omitempty"`
	Name           *string                `json:"name,omitempty"`
	HP             *int                   `json:"hp,omitempty"`
	MaxHP          *int                   `json:"max_hp,omitempty"`
	Level          *int                   `json:"level,omitempty"`
	Experience     *founder.Experience    `json:"experience,omitempty"`
	Scores         *founder.Scores        `json:"scores,omitempty"`
	Class          *founder.Class         `json:"class,omitempty"`
	Ancestry       *founder.Ancestry      `json:"ancestry,omitempty"`
	Gender         *founder.Gender        `json:"gender,omitempty"`
	Background     *founder.Background    `json:"background,omitempty"`
	Appearance     *founder.Appearance    `json:"appearance,omitempty"`
	AppearanceSeed *uint64                `json:"appearance_seed,omitempty"`
	KitID          *string                `json:"kit_id,omitempty"`
	WeaponID       *string                `json:"weapon_id,omitempty"`
	ArmorID        *string                `json:"armor_id,omitempty"`
	Shield         *bool                  `json:"shield,omitempty"`
	Pack           *[]founder.Item        `json:"pack,omitempty"`
	Prepared       *[]founder.PreparedUse `json:"prepared,omitempty"`
	CompanyGold    *int                   `json:"company_gold,omitempty"`
}

type OperatorCharacterEdit struct {
	OperatorCharacterRef
	Revision          int64 `json:"revision"`
	AcknowledgeActive bool  `json:"acknowledge_active,omitempty"`
	OperatorCharacterChanges
}

// OperatorCharacter reads a character on the selected realm's private worker socket.
func (c *Client) OperatorCharacter(ctx context.Context, ref OperatorCharacterRef) (OperatorCharacter, error) {
	var view OperatorCharacter
	query := url.Values{"world_id": {ref.WorldID}, "ruler_id": {ref.RulerID}, "hero_id": {ref.HeroID}}.Encode()
	err := c.call(ctx, http.MethodGet, "/v1/admin/character?"+query, nil, &view)
	return view, err
}

func (c *Client) EditOperatorCharacter(ctx context.Context, edit OperatorCharacterEdit) (OperatorCharacter, error) {
	var view OperatorCharacter
	err := c.call(ctx, http.MethodPost, "/v1/admin/character", edit, &view)
	return view, err
}
