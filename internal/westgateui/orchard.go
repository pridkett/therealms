package westgateui

import (
	"encoding/json"
	"fmt"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func loadOrchardArt(assets artwork) (artwork, error) {
	const directory = "tiles/drowned-orchard/"
	manifest, err := art.OrchardAssets.ReadFile(directory + "room.json")
	if err != nil {
		return artwork{}, err
	}
	var layout atlasLayout
	if err := json.Unmarshal(manifest, &layout); err != nil {
		return artwork{}, err
	}
	assets.room, err = loadAtlasFrom(art.OrchardAssets, directory+"tiles.png", layout)
	assets.room = assets.room.withPainted("drowned-orchard")
	assets.decals = nil
	return assets, err
}

func orchardActionLabel(action expedition.Action) string {
	switch action {
	case expedition.FreePin:
		return "Clear the maintenance stair"
	case expedition.TurnWinch:
		return "Open the spillway"
	case expedition.TestLever:
		return "Inspect the spillway lining"
	case expedition.AskCrossing:
		return "Ask about the two crossings"
	case expedition.AskCrew:
		return "Ask about the orchard crew"
	case expedition.OfferSafePassage:
		return "Show the keeper the high-water chalk"
	case expedition.OpenLocker:
		return "Search the salvage basket"
	}
	return ""
}

func orchardResult(scene world.WestgateScene) (string, []string) {
	outcome := scene.Result
	status := "The spillway is still closed."
	if outcome.HarvestReady {
		status = "The spillway is open and the next harvest can resume."
	} else if outcome.CrossingOpen {
		status = "The spillway is open."
	}
	info := []string{fmt.Sprintf("Pruners safe: %d of 2", outcome.CrewSaved), status}
	if scene.ReliefCrew {
		inspection := "The spillway lining still needs inspection."
		if scene.LeverTested {
			inspection = "The spillway lining is sound."
		}
		info = append(info, inspection)
	}
	return scene.Title + " report", info
}

func (b *board) refreshScene() (world.WestgateScene, error) {
	if b.duel.ID != "" {
		return b.refreshDuelScene()
	}
	if scenePalette(b.data) != "" {
		return b.client.Signature(b.ctx, world.SiteScope{Scope: b.scope, Site: b.data.Site})
	}
	if b.data.Site == world.OrchardSite {
		return b.client.Orchard(b.ctx, b.scope)
	}
	return b.client.Westgate(b.ctx, b.scope)
}

func (b *board) sendOrder(req world.WestgateOrder) (world.WestgateReceipt, error) {
	if b.duel.ID != "" {
		return b.sendDuelOrder(req)
	}
	if scenePalette(b.data) != "" {
		req.Site = b.data.Site
		return b.client.OrderSignature(b.ctx, req)
	}
	if b.data.Site == world.OrchardSite {
		return b.client.OrderOrchard(b.ctx, req)
	}
	return b.client.OrderWestgate(b.ctx, req)
}

func (b *board) previewMove(req world.WestgatePreview) (expedition.MovePreview, error) {
	if b.duel.ID != "" {
		return b.client.PreviewDuel(b.ctx, b.duelPreview(req.At))
	}
	if scenePalette(b.data) != "" {
		req.Site = b.data.Site
		return b.client.PreviewSignature(b.ctx, req)
	}
	if b.data.Site == world.OrchardSite {
		return b.client.PreviewOrchard(b.ctx, req)
	}
	return b.client.PreviewWestgate(b.ctx, req)
}

func (b *board) previewSpellArea(req world.WestgatePreview) (expedition.SpellPreview, error) {
	if b.duel.ID != "" {
		return b.client.PreviewDuelSpell(b.ctx, b.duelPreview(req.At))
	}
	if scenePalette(b.data) != "" {
		req.Site = b.data.Site
		return b.client.PreviewSignatureSpell(b.ctx, req)
	}
	if b.data.Site == world.OrchardSite {
		return b.client.PreviewOrchardSpell(b.ctx, req)
	}
	return b.client.PreviewWestgateSpell(b.ctx, req)
}
