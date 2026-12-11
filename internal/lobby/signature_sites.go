package lobby

import (
	"context"
	"sync/atomic"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// activeSites holds the rescue sites from the world's installed pack. The
// map and menus read it; travel and the encounter list refresh it.
var activeSites atomic.Pointer[[]expedition.SignatureSite]

// refreshSignatureSites asks the world which sites its pack describes. A
// worker that cannot say keeps the sites shipped with the program.
func refreshSignatureSites(ctx context.Context, client *world.Client, scope world.Scope) []expedition.SignatureSite {
	if sites, err := client.SignatureSites(ctx, scope); err == nil && len(sites) > 0 {
		activeSites.Store(&sites)
	}
	return signatureSites()
}

func signatureSites() []expedition.SignatureSite {
	if sites := activeSites.Load(); sites != nil {
		return *sites
	}
	return expedition.SignatureSites()
}

func signatureSiteByID(id string) (expedition.SignatureSite, bool) {
	for _, site := range signatureSites() {
		if site.ID == id {
			return site, true
		}
	}
	return expedition.SignatureSite{}, false
}
