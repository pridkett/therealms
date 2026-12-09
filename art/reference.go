// Package art provides the game with its built-in reference artwork.
package art

import (
	_ "embed"
	"io"
	"strings"
)

//go:embed references/river-ward-pump-house-v1.png
var pumpHouseReference string

// PumpHouseReference opens the original Westgate pump-house illustration.
func PumpHouseReference() io.Reader { return strings.NewReader(pumpHouseReference) }
