package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/mapguide"
	"github.com/pridkett/therealms/internal/travel"
)

const mapUsage = `Usage:
  therealms map check [--file PATH] [--json]
  therealms map derive --painting PNG [--file PATH] [--write PATH] [--json]
  therealms map guide --out PNG [--file PATH] [--radius PIXELS | --size WxH] [--grid=false] [--bare] [--json]

The region map is the hand-designed geography every world shares: terrain,
named areas, rivers and places. The built-in map is
internal/frontier/maps/the-march.json. Inside its bounds the map decides each
hex's ground. Past its edge the world seed grows land that carries on from
the edge.

Commands:
  check   Read a map file, report what it holds and any problems. Exits 1 on
          an error. Warnings (a river that never reaches water, say) do not
          fail the check.
  derive  Read the terrain back from a painting made over the painting
          guide (the painted atlas is 5664 × 4128). Each hex takes the
          ground its paint clearly shows; the colors of each terrain are
          learned from the map's own interior hexes. Prints what changed; --write saves the map with the new
          terrain rows (use the same path as --file to update it in place).
  guide   Draw a layout guide PNG: flat terrain colors, rivers, the March
          road, towns and named places. Use it to review an edit or as the
          layout reference for a painted map. It is not game art.

Flags:
  --file PATH      Map file to read (default: the built-in map).
  --painting PNG   The painting derive reads.
  --write PATH     Where derive writes the updated map file.
  --json           Print the report (check) or the transform (guide) as JSON.
                   Indented and colored on a terminal.
  --out PNG        Where guide writes its image.
  --radius PIXELS  Hex corner radius in the guide (default 14).
  --size WxH       Fit the guide to exactly this many pixels, centred, for
                   a painting of that size (e.g. 5664x4128). guide prints
                   the hex-to-pixel transform a painting made over it uses.
  --grid           Outline each hex in the guide (default true).
  --bare           Leave out every name, keeping town squares. Use it for a
                   seed image given to an image model, which garbles text.

Examples:
  therealms map check
  therealms map check --file my-march.json --json
  therealms map guide --out march-guide.png
  therealms map derive --painting art/region-map/the-march-painted.png \
      --file internal/frontier/maps/the-march.json --write internal/frontier/maps/the-march.json
  therealms map guide --size 5664x4128 --grid=false --out painted-guide.png --json
`

type mapReport struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Revision int            `json:"revision"`
	Hexes    int            `json:"hexes"`
	Terrain  map[string]int `json:"terrain"`
	Areas    map[string]int `json:"areas"`
	Rivers   map[string]int `json:"rivers"`
	Places   []string       `json:"places"`
	Warnings []string       `json:"warnings,omitempty"`
}

func runMap(args []string) error {
	if len(args) == 0 || slices.Contains([]string{"-h", "--help", "help"}, args[0]) {
		fmt.Print(mapUsage)
		return nil
	}
	command := args[0]
	flags := flag.NewFlagSet("therealms map "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	file := flags.String("file", "", "map file to read (default: built-in)")
	asJSON := flags.Bool("json", false, "print the check report as JSON")
	out := flags.String("out", "", "guide PNG path")
	radius := flags.Float64("radius", 14, "guide hex radius in pixels")
	grid := flags.Bool("grid", true, "outline hexes in the guide")
	sizeFlag := flags.String("size", "", "fit the guide to WxH pixels")
	bare := flags.Bool("bare", false, "leave out all names")
	painting := flags.String("painting", "", "painting PNG for derive")
	write := flags.String("write", "", "write the derived map here")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Print(mapUsage)
			return nil
		}
		return fmt.Errorf("therealms map %s: %w\n\n%s", command, err, mapUsage)
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("therealms map %s: unexpected argument %q\n\n%s", command, flags.Arg(0), mapUsage)
	}
	m := frontier.March
	source := "built-in map"
	var raw []byte
	if *file != "" {
		var err error
		raw, err = os.ReadFile(*file)
		if err != nil {
			return fmt.Errorf("therealms map: cannot read the map file: %w", err)
		}
		if m, err = frontier.ParseRegionMap(raw); err != nil {
			return fmt.Errorf("therealms map: %s is not a usable region map: %w", *file, err)
		}
		source = *file
	}
	switch command {
	case "check":
		report := checkMap(m)
		if *asJSON {
			return printJSON(os.Stdout, report)
		}
		printMapReport(os.Stdout, source, report)
		return nil
	case "derive":
		if *painting == "" {
			return fmt.Errorf("therealms map derive: --painting is required, the PNG painted over the painting guide\n\n%s", mapUsage)
		}
		if *write != "" && raw == nil {
			return fmt.Errorf("therealms map derive: --write needs --file, the map file whose terrain rows it replaces")
		}
		f, err := os.Open(*painting)
		if err != nil {
			return fmt.Errorf("therealms map derive: cannot open the painting: %w", err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("therealms map derive: %s is not a PNG: %w", *painting, err)
		}
		_, transform := mapguide.Render(m, mapguide.Options{Size: image.Pt(1536, 1024)})
		derived := mapguide.Derive(m, img, transform)
		if *write != "" {
			updated, err := replaceTerrainRows(raw, derived.Terrain)
			if err != nil {
				return fmt.Errorf("therealms map derive: %w", err)
			}
			if _, err := frontier.ParseRegionMap(updated); err != nil {
				return fmt.Errorf("therealms map derive: the updated map would not load: %w", err)
			}
			if err := os.WriteFile(*write, updated, 0o644); err != nil {
				return fmt.Errorf("therealms map derive: cannot write %s: %w", *write, err)
			}
		}
		if *asJSON {
			return printJSON(os.Stdout, derived)
		}
		fmt.Printf("%d hexes kept their terrain, %d changed to match the painting.\n", derived.Kept, len(derived.Changes))
		counts := map[string]int{}
		for _, c := range derived.Changes {
			counts[c.From+" → "+c.To]++
		}
		for _, key := range slices.Sorted(maps.Keys(counts)) {
			fmt.Printf("  %-24s %d\n", key, counts[key])
		}
		if *write != "" {
			fmt.Printf("Wrote %s.\n", *write)
		}
		return nil
	case "guide":
		if *out == "" {
			return fmt.Errorf("therealms map guide: --out is required, the PNG path to write\n\n%s", mapUsage)
		}
		var size image.Point
		if *sizeFlag != "" {
			if _, err := fmt.Sscanf(*sizeFlag, "%dx%d", &size.X, &size.Y); err != nil || size.X < 64 || size.Y < 64 {
				return fmt.Errorf("therealms map guide: --size %q should be WIDTHxHEIGHT in pixels, at least 64x64, such as 1536x1024", *sizeFlag)
			}
		}
		img, transform := mapguide.Render(m, mapguide.Options{Radius: *radius, Size: size, Grid: *grid, Bare: *bare})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
			return fmt.Errorf("therealms map guide: cannot write %s: %w", *out, err)
		}
		if *asJSON {
			return printJSON(os.Stdout, struct {
				Out       string             `json:"out"`
				Source    string             `json:"source"`
				Transform mapguide.Transform `json:"transform"`
			}{*out, source, transform})
		}
		fmt.Printf("Wrote %s (%d × %d) from the %s.\n", *out, img.Bounds().Dx(), img.Bounds().Dy(), source)
		fmt.Printf("Hex centre: x = %.3f × 1.5q + %.2f, y = %.3f × √3 (r + q/2) + %.2f\n",
			transform.Radius, transform.X, transform.Radius, transform.Y)
		return nil
	default:
		return fmt.Errorf("therealms map: unknown command %q\n\n%s", command, mapUsage)
	}
}

// replaceTerrainRows swaps the "terrain" rows of a map file and leaves the
// rest of the file as it was written.
func replaceTerrainRows(raw []byte, rows []string) ([]byte, error) {
	text := string(raw)
	start := strings.Index(text, `"terrain": [`)
	if start < 0 {
		return nil, errors.New(`the map file has no "terrain": [ block`)
	}
	start += len(`"terrain": [`)
	end := strings.Index(text[start:], "]")
	if end < 0 {
		return nil, errors.New("the terrain block never closes")
	}
	var b strings.Builder
	for i, row := range rows {
		b.WriteString("\n    \"" + row + "\"")
		if i < len(rows)-1 {
			b.WriteString(",")
		}
	}
	b.WriteString("\n  ")
	return []byte(text[:start] + b.String() + text[start+end:]), nil
}

func checkMap(m *frontier.RegionMap) mapReport {
	report := mapReport{ID: m.ID, Name: m.Name, Revision: m.Revision,
		Terrain: map[string]int{}, Areas: map[string]int{}, Rivers: map[string]int{}}
	for _, at := range m.Hexes() {
		report.Hexes++
		report.Terrain[m.TerrainAt(at)]++
		if area := m.Area(at); area != "" {
			report.Areas[area]++
		}
	}
	for _, river := range m.Rivers {
		report.Rivers[river.Name] = len(river.Course)
		for i, step := range river.Course {
			at := travel.Hex{Q: step[0], R: step[1]}
			terrain := m.TerrainAt(at)
			switch {
			case terrain == "":
				report.Warnings = append(report.Warnings, fmt.Sprintf("%s leaves the map at %d,%d", river.Name, at.Q, at.R))
			case terrain == "mountain":
				report.Warnings = append(report.Warnings, fmt.Sprintf("%s runs through a mountain at %d,%d", river.Name, at.Q, at.R))
			case terrain == "water" && i > 0 && i < len(river.Course)-1:
				report.Warnings = append(report.Warnings, fmt.Sprintf("%s crosses open water at %d,%d before its end", river.Name, at.Q, at.R))
			}
		}
		end := river.Course[len(river.Course)-1]
		if m.TerrainAt(travel.Hex{Q: end[0], R: end[1]}) != "water" {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s ends on dry land at %d,%d, not in a lake or the sea", river.Name, end[0], end[1]))
		}
	}
	for _, place := range m.Places {
		at := travel.Hex{Q: place.At[0], R: place.At[1]}
		report.Places = append(report.Places, place.Name)
		if !m.Contains(at) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("place %s at %d,%d is outside the map", place.Name, at.Q, at.R))
		}
	}
	// The founding valley's fixed places must stay reachable.
	for name, at := range map[string]travel.Hex{"Westgate Ford": frontier.Westgate, "Old March Market": frontier.Market,
		"Lantern Abbey": frontier.Temple, "Stoneford Rise": frontier.Stoneford, "Westgate Pump House": travel.PumpHouse} {
		if terrain := m.TerrainAt(at); terrain == "mountain" || terrain == "water" {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s at %d,%d is drawn as %s; the game keeps it as farmland", name, at.Q, at.R, terrain))
		}
	}
	slices.Sort(report.Warnings)
	return report
}

func printMapReport(w io.Writer, source string, r mapReport) {
	bold, dim, warn, reset := "", "", "", ""
	if isTerminal(w) {
		bold, dim, warn, reset = "\x1b[1m", "\x1b[2m", "\x1b[33m", "\x1b[0m"
	}
	fmt.Fprintf(w, "%s%s%s (%s, revision %d) from the %s\n", bold, r.Name, reset, r.ID, r.Revision, source)
	fmt.Fprintf(w, "%d hexes\n\n", r.Hexes)
	section := func(title string, counts map[string]int, unit string) {
		fmt.Fprintf(w, "%s%s%s\n", bold, title, reset)
		for _, key := range slices.Sorted(func(yield func(string) bool) {
			for k := range counts {
				if !yield(k) {
					return
				}
			}
		}) {
			fmt.Fprintf(w, "  %-22s %s%d %s%s\n", key, dim, counts[key], unit, reset)
		}
		fmt.Fprintln(w)
	}
	section("Terrain", r.Terrain, "hexes")
	section("Areas", r.Areas, "hexes")
	section("Rivers", r.Rivers, "hexes long")
	fmt.Fprintf(w, "%sPlaces%s\n  %s\n\n", bold, reset, strings.Join(r.Places, ", "))
	if len(r.Warnings) == 0 {
		fmt.Fprintln(w, "No problems found.")
		return
	}
	fmt.Fprintf(w, "%s%d warnings%s\n", warn, len(r.Warnings), reset)
	for _, line := range r.Warnings {
		fmt.Fprintf(w, "  %s\n", line)
	}
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// printJSON writes indented JSON, with keys and strings colored on a terminal.
func printJSON(w io.Writer, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if !isTerminal(w) {
		_, err = fmt.Fprintln(w, string(raw))
		return err
	}
	var out strings.Builder
	inString, key := false, false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == '"' && !inString:
			inString = true
			// A string followed by a colon is a key.
			end := i + 1
			for end < len(raw) && (raw[end] != '"' || raw[end-1] == '\\') {
				end++
			}
			key = end+1 < len(raw) && raw[end+1] == ':'
			if key {
				out.WriteString("\x1b[34m")
			} else {
				out.WriteString("\x1b[32m")
			}
			out.WriteByte(c)
		case c == '"' && inString && raw[i-1] != '\\':
			inString = false
			out.WriteByte(c)
			out.WriteString("\x1b[0m")
		default:
			out.WriteByte(c)
		}
	}
	_, err = fmt.Fprintln(w, out.String())
	return err
}
