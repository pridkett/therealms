package art

import "embed"

// RegionalAssets holds the native 49-by-43 terrain and road tiles.
//
//go:embed tiles/regional-terrain/tiles.png tiles/regional-terrain/manifest.json
var RegionalAssets embed.FS
