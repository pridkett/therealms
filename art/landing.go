package art

import _ "embed"

//go:embed landing/scene.png
var landingScene string

// LandingScene returns a copy of the title landscape prepared for Kitty transfer.
func LandingScene() []byte { return []byte(landingScene) }
