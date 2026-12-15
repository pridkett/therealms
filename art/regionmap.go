package art

import _ "embed"

// PaintedMarch is the painted map of the March region (WebP, 2048 × 1536),
// made over the painting guide in art/region-map so its hexes line up with
// the region map.
//
//go:embed region-map/the-march-painted.webp
var PaintedMarch []byte
