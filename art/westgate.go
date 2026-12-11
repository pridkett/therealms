package art

import "embed"

// WestgateAssets contains the built-in party art and encounter plates.
//
//go:embed tiles/westgate-pump-house/room.json tiles/westgate-pump-house/tiles.png
//go:embed tiles/westgate-ambient/ambient.json tiles/westgate-ambient/masters/loops.png tiles/westgate-ambient/masters/birds.png
//go:embed tiles/westgate-effects/masters/effects.png
//go:embed tiles/westgate-actors/pieces.json tiles/westgate-actors/pieces.png tiles/westgate-actors/portraits/*.png
var WestgateAssets embed.FS
