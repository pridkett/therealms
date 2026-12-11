package art

import "embed"

// BestiaryAssets holds the bestiary's painted references and battle sheets,
// and the older creature portraits they replace. Paths start "bestiary/" or
// "references/".
//
//go:embed bestiary references/mooring-drake-v1.png references/reed-slinger-v1.png references/silt-runner-v1.png
var BestiaryAssets embed.FS
