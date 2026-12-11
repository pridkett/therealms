package doorsound

// The door serves one caller per process, so screens that do not carry a
// Player can still reach the caller's through these helpers. Each is a no-op
// before SetCurrent, which keeps tests and tools silent.
var current *Player

// SetCurrent makes p the caller's player for the package helpers.
func SetCurrent(p *Player) { current = p }

// Cue plays an effect on the current player.
func Cue(name string) { current.Play(name) }

// Scene asks the current player for a scene's music.
func Scene(name string) { current.Scene(name) }

// Settle applies the current player's pending music change.
func Settle() { current.Settle() }

// Result answers an order: cue when it was accepted, ui-error when refused.
func Result(err error, cue string) {
	if err != nil {
		cue = "ui-error"
	}
	current.Play(cue)
}
