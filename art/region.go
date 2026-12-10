package art

import "embed"

// RegionalAssets holds the the painted chart and its axial geometry.
//
//go:embed tiles/regional-terrain/painted-terrain.png tiles/regional-terrain/painted-materials.png tiles/regional-terrain/ambush-terrain.png tiles/regional-terrain/manifest.json
var RegionalAssets embed.FS
