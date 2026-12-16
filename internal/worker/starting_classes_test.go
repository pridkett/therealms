package worker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestStartingClassCatalogAndGuildRecruitsShareRules(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 52, World: config.WorldID, Grant: "starting-class-test", Play: true}
	agent := connectRulerMCP(t, ctx, config.Socket, caller)
	native, err := client.FounderCatalog(ctx)
	if err != nil || len(native.Classes) != 8 {
		t.Fatalf("native class catalog = %+v, %v", native, err)
	}
	var other rosterCatalog
	callRulerMCP(t, ctx, agent, "founder_catalog", map[string]any{}, &other, false)
	if !reflect.DeepEqual(other, visibleCatalog(native)) {
		t.Fatal("MCP and the worker returned different class catalogs")
	}
	_, scope := foundRecruitTown(t, ctx, client, mcpOwner(caller), "FirstKeeper", "westgate-ford", 1)
	view := readRecruitment(t, ctx, client, scope)
	for _, class := range []founder.Class{founder.Bard, founder.Monk, founder.Druid} {
		i := slices.IndexFunc(native.Classes, func(entry world.FounderClass) bool { return entry.ID == class })
		if i < 0 || len(native.Classes[i].Kits) == 0 || native.Classes[i].Summary == "" {
			t.Fatalf("catalog does not explain %s: %+v", class, native.Classes)
		}
		view = orderRecruitment(t, ctx, client, scope, view, "request-"+string(class), "request", class).View
		if view.Offer == nil || view.Offer.Hero.Class != class || view.Offer.Hero.Gear.ID != native.Classes[i].Kits[0].ID ||
			other.Classes[i].Kits[0].ID != view.Offer.Hero.Gear.ID {
			t.Fatalf("recruit does not match %s catalog: %+v", class, view.Offer)
		}
		view = orderRecruitment(t, ctx, client, scope, view, "hire-"+string(class), "hire", "").View
	}
	active, err := client.Founder(ctx, scope)
	if err != nil || len(active.Heroes) != 4 || active.Heroes[1].Class != founder.Bard || active.Heroes[2].Class != founder.Monk || active.Heroes[3].Class != founder.Druid {
		t.Fatalf("recruited company = %+v, %v", active.Heroes, err)
	}
}
