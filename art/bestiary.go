package art

import "embed"

// BestiaryAssets holds the painted bestiary: portraits scaled from the
// references, creature battle sheets, the people kit and the site sheets,
// with the older creature portraits they replace. The full-size references
// stay in the repository for repainting but are not built in. Paths start
// "bestiary/" or "references/".
//
//go:embed bestiary/manifest.json bestiary/creatures/*/portrait.png bestiary/people/*/portrait.png
//go:embed bestiary/creatures/*/sheet*.png bestiary/people/kit/*.png bestiary/people/kit/kit.json bestiary/sites/*/*.png bestiary/sites/*/tiles.json
//go:embed bestiary/backdrops/*/backdrop.png bestiary/backdrops/*/front.png bestiary/backdrops/*/light.png bestiary/backdrops/*/guide.txt
//go:embed references/mooring-drake-v1.png references/reed-slinger-v1.png references/silt-runner-v1.png
var BestiaryAssets embed.FS
