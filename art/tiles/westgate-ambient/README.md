# Westgate ambient life

`ambient.json` sets the idle life on the battle board. The art is drawn
in code (`internal/westgateui/ambient.go`), so this file only picks what
lives where and how it moves.

- **Water** ripples on every water square. Kitty terminals that play
  animations themselves receive it once, so it costs nothing afterwards.
  Other terminals don't show ripples, because they would cost bandwidth
  on every frame.
- **Breath:** standing figures rise a pixel or two once every `period_ms`,
  each on its own beat.
- **Sites** add their own life:
  - `banners` hang on every `every`th north wall that faces the room,
    in the listed cloth and trim colours;
  - `lights` are sconces that flicker in `tint`;
  - `bird` sends a `crow` or `gull` across the sky every `every_s`
    seconds, at a random interval within that range.

Reduced motion (`M`) turns all of it off.
