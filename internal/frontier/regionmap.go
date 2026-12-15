package frontier

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"math/bits"
	"slices"

	"github.com/pridkett/therealms/internal/travel"
)

// RegionMapSchema names the format of an authored region map.
const RegionMapSchema = "realms.region-map.v1"

// RegionMap is a hand-designed stretch of the world: its terrain, named
// areas, rivers and places. Inside its bounds the map decides the ground, so
// every world shares the same geography. Outside them the seed grows land.
type RegionMap struct {
	Schema     string             `json:"schema"`
	ID         string             `json:"id"`
	Name       string             `json:"name"`
	Revision   int                `json:"revision"`
	Layout     string             `json:"layout"`
	Origin     MapOrigin          `json:"origin"`
	TerrainKey map[string]string  `json:"terrain_key"`
	Terrain    []string           `json:"terrain"`
	AreaKey    map[string]MapArea `json:"area_key"`
	Areas      []string           `json:"areas"`
	Rivers     []MapRiver         `json:"rivers"`
	Roads      []MapRiver         `json:"roads"`
	Places     []MapPlace         `json:"places"`

	terrain map[travel.Hex]string
	area    map[travel.Hex]string
	river   map[travel.Hex]uint8
	place   map[travel.Hex]MapPlace
	road    map[travel.Hex]bool
}

// MapOrigin is the column and row of the first character of the first row.
// Rows are flat-top offset rows: row = r + floor(q/2).
type MapOrigin struct {
	Q   int `json:"q"`
	Row int `json:"row"`
}

type MapArea struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

type MapRiver struct {
	Name   string   `json:"name"`
	Course [][2]int `json:"course"`
}

type MapPlace struct {
	Name  string `json:"name"`
	At    [2]int `json:"at"`
	About string `json:"about"`
}

//go:embed maps/the-march.json
var marchMapJSON []byte

// March is the built-in map of the founding valley and its neighbors.
var March = mustRegionMap(marchMapJSON)

func mustRegionMap(raw []byte) *RegionMap {
	m, err := ParseRegionMap(raw)
	if err != nil {
		panic(err)
	}
	return m
}

// ParseRegionMap reads and checks an authored region map.
func ParseRegionMap(raw []byte) (*RegionMap, error) {
	var m RegionMap
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("region map: %w", err)
	}
	if m.Schema != RegionMapSchema {
		return nil, fmt.Errorf("region map %q: schema is %q, want %q", m.ID, m.Schema, RegionMapSchema)
	}
	if len(m.Areas) != len(m.Terrain) {
		return nil, fmt.Errorf("region map %q: %d area rows for %d terrain rows", m.ID, len(m.Areas), len(m.Terrain))
	}
	m.terrain = make(map[travel.Hex]string)
	m.area = make(map[travel.Hex]string)
	for row, line := range m.Terrain {
		if len(line) != len(m.Terrain[0]) || len(m.Areas[row]) != len(line) {
			return nil, fmt.Errorf("region map %q: row %d is not %d columns wide", m.ID, row, len(m.Terrain[0]))
		}
		for column := range len(line) {
			at := m.hexAt(column, row)
			terrain, ok := m.TerrainKey[line[column:column+1]]
			if !ok {
				return nil, fmt.Errorf("region map %q: row %d column %d has unknown terrain %q", m.ID, row, column, line[column])
			}
			m.terrain[at] = terrain
			code := m.Areas[row][column : column+1]
			if area, ok := m.AreaKey[code]; ok {
				m.area[at] = area.Name
			} else if code != "." {
				return nil, fmt.Errorf("region map %q: row %d column %d has unknown area %q", m.ID, row, column, code)
			}
		}
	}
	m.river = make(map[travel.Hex]uint8)
	for _, river := range m.Rivers {
		course := make([]travel.Hex, len(river.Course))
		for i, at := range river.Course {
			course[i] = travel.Hex{Q: at[0], R: at[1]}
		}
		edges, err := courseEdges(course)
		if err != nil {
			return nil, fmt.Errorf("region map %q: river %s: %w", m.ID, river.Name, err)
		}
		for at, bits := range edges {
			m.river[at] |= bits
		}
	}
	m.road = make(map[travel.Hex]bool)
	for _, road := range m.Roads {
		course := make([]travel.Hex, len(road.Course))
		for i, at := range road.Course {
			course[i] = travel.Hex{Q: at[0], R: at[1]}
			m.road[course[i]] = true
		}
		if _, err := courseEdges(course); err != nil {
			return nil, fmt.Errorf("region map %q: road %s: %w", m.ID, road.Name, err)
		}
	}
	m.place = make(map[travel.Hex]MapPlace)
	for _, place := range m.Places {
		m.place[travel.Hex{Q: place.At[0], R: place.At[1]}] = place
	}
	return &m, nil
}

func (m *RegionMap) hexAt(column, row int) travel.Hex {
	q := m.Origin.Q + column
	return travel.Hex{Q: q, R: m.Origin.Row + row - floorHalf(q)}
}

func floorHalf(n int) int {
	if n < 0 {
		return -((-n + 1) / 2)
	}
	return n / 2
}

// Contains reports whether the map decides this hex's ground.
func (m *RegionMap) Contains(at travel.Hex) bool {
	_, ok := m.terrain[at]
	return ok
}

// edge returns the terrain at the nearest point of the map's edge and how
// many map rows or columns away it is. Inside the map it reports false.
func (m *RegionMap) edge(at travel.Hex) (string, int, bool) {
	if len(m.Terrain) == 0 || m.Contains(at) {
		return "", 0, false
	}
	column := at.Q - m.Origin.Q
	row := at.R + floorHalf(at.Q) - m.Origin.Row
	inside := func(v, limit int) int { return min(max(v, 0), limit-1) }
	c, r := inside(column, len(m.Terrain[0])), inside(row, len(m.Terrain))
	distance := max(abs(column-c), abs(row-r))
	return m.terrain[m.hexAt(c, r)], distance, true
}

// Hexes lists every hex the map decides, row by row from the north-west.
func (m *RegionMap) Hexes() []travel.Hex {
	out := make([]travel.Hex, 0, len(m.terrain))
	for row, line := range m.Terrain {
		for column := range len(line) {
			out = append(out, m.hexAt(column, row))
		}
	}
	return out
}

// TerrainAt is the authored terrain of a hex, or "" outside the map.
func (m *RegionMap) TerrainAt(at travel.Hex) string { return m.terrain[at] }

// AreaNames lists the named areas in the order of their keys.
func (m *RegionMap) AreaNames() []string {
	keys := slices.Sorted(maps.Keys(m.AreaKey))
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, m.AreaKey[key].Name)
	}
	return out
}

// AreaHexes lists the hexes of one named area.
func (m *RegionMap) AreaHexes(name string) []travel.Hex {
	var out []travel.Hex
	for _, at := range m.Hexes() {
		if m.area[at] == name {
			out = append(out, at)
		}
	}
	return out
}

// Area names the region a hex belongs to, such as "Ashenholt".
func (m *RegionMap) Area(at travel.Hex) string { return m.area[at] }

// Road reports whether an authored road passes through a hex.
func (m *RegionMap) Road(at travel.Hex) bool { return m.road[at] }

// River returns the six channel bits for a hex in atlas order.
func (m *RegionMap) River(at travel.Hex) uint8 { return m.river[at] }

// Place returns the authored named place on a hex.
func (m *RegionMap) Place(at travel.Hex) (MapPlace, bool) {
	place, ok := m.place[at]
	return place, ok
}

// tile lays the authored ground for one hex.
func (m *RegionMap) tile(at travel.Hex) (Tile, bool) {
	terrain, ok := m.terrain[at]
	if !ok {
		return Tile{}, false
	}
	tile := Tile{At: at, Terrain: terrain, Passable: terrain != "mountain" && terrain != "water", Region: m.area[at]}
	switch terrain {
	case "woods":
		tile.Resource = "timber"
	case "hills":
		tile.Resource = "stone"
	case "farmland":
		tile.Resource = "grain"
	case "water":
		tile.Water = true
	}
	// A river or a lake shore gives fresh water.
	if m.river[at] != 0 {
		tile.Water = true
	}
	for _, near := range Neighborhood(at) {
		if m.river[near] != 0 || m.terrain[near] == "water" {
			tile.Water = tile.Water || terrain == "farmland"
		}
	}
	if place, ok := m.place[at]; ok {
		tile.Landmark, tile.Memo = place.Name, place.About
	}
	return tile, true
}

func courseEdges(course []travel.Hex) (map[travel.Hex]uint8, error) {
	edges := make(map[travel.Hex]uint8, len(course))
	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		delta := travel.Hex{Q: to.Q - from.Q, R: to.R - from.R}
		found := false
		for edge, direction := range landscapeDirections {
			if direction == delta {
				edges[from] |= 1 << edge
				edges[to] |= 1 << ((edge + 3) % 6)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%v and %v are not neighbors", from, to)
		}
	}
	for at, set := range edges {
		if bits.OnesCount8(set) > 2 {
			return nil, fmt.Errorf("course crosses itself at %v", at)
		}
	}
	return edges, nil
}
