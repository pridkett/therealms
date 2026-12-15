package lobby

import (
	"context"
	"errors"
	"image"
	"slices"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/pointer"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

type overlandScale uint8

const (
	overlandLocal overlandScale = iota
	overlandSurveyed
	overlandOverview
)

type overlandCursor struct {
	hex, center travel.Hex
	scale       overlandScale
	key         door.Key
	focused     bool
	homeward    bool
	drag        *overlandDrag
}

type overlandDrag struct {
	start  image.Point
	center travel.Hex
	moved  bool
}

type overlandMap struct {
	view      world.TravelView
	base      screen.Menu
	terrain   map[travel.Hex]frontier.Tile
	sites     map[travel.Hex]world.Settlement
	neighbors map[travel.Hex]int
	weighted  bool
	notice    string
	ground    *overlandGroundCache
}

func newOverlandMap(view world.TravelView, base screen.Menu, tiles []frontier.Tile, notice string, sites ...world.Settlement) overlandMap {
	m := overlandMap{view: view, base: base, notice: notice,
		terrain: make(map[travel.Hex]frontier.Tile, len(tiles)), neighbors: make(map[travel.Hex]int, len(view.Neighbors)),
		sites: make(map[travel.Hex]world.Settlement, len(sites)), ground: &overlandGroundCache{}}
	if view.Settlement != nil {
		m.sites[view.Settlement.At] = *view.Settlement
	}
	for _, site := range sites {
		m.sites[site.At] = site
	}
	if view.Home != nil {
		m.sites[view.Home.At] = *view.Home
	}
	for _, tile := range tiles {
		m.terrain[tile.At] = tile
	}
	for i, near := range view.Neighbors {
		m.neighbors[near.At] = i
		m.weighted = m.weighted || near.Cost > 0
	}
	return m
}

const (
	overlandLocalRadius  = 3
	overlandSurveyRadius = 7
)

func withOverlandDisplay(terminal *door.Session, walk func(*overlandDisplay) error) error {
	return screen.WithKitty(menuPort{terminal}, func(ks *screen.KittyScreen) (err error) {
		display := &overlandDisplay{founderCanvas: newFounderCanvas(ks)}
		defer display.WatchMouseDrag()()
		defer func() { err = errors.Join(err, display.close(terminal)) }()
		return walk(display)
	})
}

func (canvas *overlandDisplay) choose(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, view world.TravelView,
	base screen.Menu, notice string, cursor *overlandCursor) (int, error) {
	survey, err := client.SurveyFrontier(ctx, scope)
	if err != nil {
		return -1, err
	}
	regional, err := loadRegionalAtlas()
	if err != nil {
		return -1, err
	}
	chart := newOverlandMap(view, base, survey.Known, notice, survey.Settlements...)
	if !cursor.focused {
		cursor.recenter(view.Location.Hex.At)
	}
	chart.updateDestination(cursor)
	for {
		viewport := canvas.Viewport()
		if viewport.Cells.X < 48 || viewport.Cells.Y < 16 {
			return -1, screen.ErrUnavailable
		}
		frame := paintOverland(viewport.Pixels, regional, chart, *cursor)
		err := canvas.paint(terminal, viewport, frame)
		if err == nil {
			err = canvas.march(viewport, frame.trail)
		}
		if errors.Is(err, screen.ErrRedraw) {
			continue
		} else if err != nil {
			return -1, err
		}
		for {
			key, err := terminal.GetKey()
			if err == nil {
				key, err = pointer.Latest(terminal, key)
			}
			if err != nil {
				return -1, err
			}
			if key == door.KeyResize || key == screen.Redraw || canvas.Viewport() != viewport {
				canvas.force = true
				cursor.drag = nil
				break
			}
			action, redraw := chart.input(viewport, frame, cursor, key)
			if action != 0 {
				selected := slices.IndexFunc(base.Items, func(item screen.Item) bool { return door.Key(item.Key) == action })
				return selected, nil
			}
			if redraw {
				break
			}
		}
	}
}

func (c *overlandCursor) radius() int {
	if c.scale != overlandLocal {
		return overlandSurveyRadius
	}
	return overlandLocalRadius
}

func (c *overlandCursor) recenter(at travel.Hex) {
	c.center = at
	c.focus(at)
}

func (c overlandCursor) chartCenter(origin travel.Hex) travel.Hex {
	if c.scale != overlandLocal && c.focused {
		return c.center
	}
	return origin
}

func (c *overlandCursor) focus(at travel.Hex) {
	c.hex, c.key, c.focused = at, 0, true
}

func (m overlandMap) input(viewport screen.CanvasViewport, frame overlandFrame, cursor *overlandCursor, key door.Key) (door.Key, bool) {
	if action, redraw, handled := m.dragInput(viewport, frame, cursor, key); handled {
		return action, redraw
	}
	x, y, hover := key.MouseHover()
	if hover {
		pt, ok := viewport.Point(x, y)
		if !ok {
			return 0, false
		}
		if control, hit := frame.hit(pt); hit {
			if index, ok := m.neighborIndex(control.focus); ok {
				at := m.view.Neighbors[index].At
				if cursor.homeward {
					return 0, false
				}
				if cursor.hex != at || cursor.key != 0 {
					cursor.focus(at)
					return 0, true
				}
				return 0, false
			}
			changed := cursor.key != control.focus
			cursor.key = control.focus
			return 0, changed
		}
		if at, hit := frame.hexAt(pt); hit && !cursor.homeward && (cursor.hex != at || cursor.key != 0) {
			cursor.focus(at)
			return 0, true
		}
		return 0, false
	}
	if x, y, wheel, click := key.Mouse(); click {
		pt, ok := viewport.Point(x, y)
		if !ok {
			return 0, false
		}
		if wheel != 0 {
			if !pt.In(frame.chart) {
				return 0, false
			}
			return 0, m.stepZoom(cursor, wheel)
		}
		if control, hit := frame.hit(pt); hit {
			return m.activate(cursor, control.action)
		}
		if at, hit := frame.hexAt(pt); hit {
			m.selectHex(cursor, at)
			if cursor.scale == overlandOverview {
				cursor.scale, cursor.center = overlandSurveyed, at
				return 0, true
			}
			if index, isNeighbor := m.neighbors[at]; isNeighbor && m.canMove(m.neighborCost(index)) {
				return m.neighborKey(index), false
			}
			return 0, true
		}
		return 0, false
	}
	switch key = key.Upper(); key {
	case door.KeyEsc, 'Q', 'B':
		return 'B', false
	case door.KeyEnter, ' ':
		if cursor.key != 0 {
			return m.activate(cursor, cursor.key)
		}
		return m.activate(cursor, 'G')
	case door.KeyHome:
		return m.activate(cursor, 'P')
	case door.KeyTab:
		m.moveTab(cursor, frame)
		return 0, true
	case door.KeyUp, door.KeyDown, door.KeyLeft, door.KeyRight:
		return 0, m.moveFocus(cursor, frame, key)
	}
	cursor.drag = nil
	return m.activate(cursor, key)
}

func (m overlandMap) moveTab(cursor *overlandCursor, frame overlandFrame) {
	if len(frame.order) == 0 {
		return
	}
	if cursor.homeward {
		index := slices.Index(frame.order, cursor.key)
		cursor.key = frame.order[(index+1)%len(frame.order)]
		return
	}
	if cursor.key != 0 {
		index := slices.Index(frame.order, cursor.key)
		if index+1 < len(frame.order) {
			cursor.key = frame.order[index+1]
			return
		}
		cursor.recenter(m.view.Location.Hex.At)
		return
	}
	if len(m.view.Neighbors) > 0 {
		cursor.center = m.view.Location.Hex.At
		index, adjacent := m.neighbors[cursor.hex]
		if !adjacent {
			cursor.focus(m.view.Neighbors[0].At)
			return
		}
		if index+1 < len(m.view.Neighbors) {
			cursor.focus(m.view.Neighbors[index+1].At)
			return
		}
	}
	cursor.key = frame.order[0]
}

func (m overlandMap) moveFocus(cursor *overlandCursor, frame overlandFrame, key door.Key) bool {
	at := cursor.hex
	var deltas []travel.Hex
	switch key {
	case door.KeyUp:
		deltas = []travel.Hex{{R: -1}}
	case door.KeyDown:
		deltas = []travel.Hex{{R: 1}}
	case door.KeyLeft:
		deltas = []travel.Hex{{Q: -1, R: 1}, {Q: -1}}
	case door.KeyRight:
		deltas = []travel.Hex{{Q: 1, R: -1}, {Q: 1}}
	}
	if m.paintedOverview(*cursor) {
		// The painted atlas is wider than the chart: arrows pan it.
		center, delta := cursor.chartCenter(m.view.Location.Hex.At), deltas[0]
		cursor.center = travel.Hex{Q: center.Q + paintedPanStep*delta.Q, R: center.R + paintedPanStep*delta.R}
		cursor.focused = true
		return true
	}
	if cursor.scale == overlandSurveyed {
		center := cursor.chartCenter(m.view.Location.Hex.At)
		delta := deltas[0]
		cursor.center = travel.Hex{Q: center.Q + delta.Q, R: center.R + delta.R}
		if cursor.homeward {
			cursor.key = 0
		} else {
			cursor.focus(travel.Hex{Q: at.Q + delta.Q, R: at.R + delta.R})
		}
		return true
	}
	for _, delta := range deltas {
		next := travel.Hex{Q: at.Q + delta.Q, R: at.R + delta.R}
		if slices.ContainsFunc(frame.cells, func(cell overlandCell) bool { return cell.at == next }) {
			m.selectHex(cursor, next)
			return true
		}
	}

	return false
}

func (m overlandMap) activate(cursor *overlandCursor, key door.Key) (door.Key, bool) {
	switch key {
	case 'V':
		if cursor.scale == overlandLocal {
			return 0, m.zoom(cursor, overlandSurveyed)
		}
		return 0, m.zoom(cursor, overlandLocal)
	case '+', '=':
		return 0, m.stepZoom(cursor, -1)
	case '-', '_':
		return 0, m.stepZoom(cursor, 1)
	case 'O':
		if cursor.scale == overlandOverview {
			return 0, m.zoom(cursor, overlandSurveyed)
		}
		return 0, m.zoom(cursor, overlandOverview)
	case 'F':
		if m.view.Home == nil {
			return 0, false
		}
		cursor.scale, cursor.homeward = overlandOverview, true
		cursor.focus(m.view.Home.At)
		cursor.center = m.view.Home.At
		return 0, true
	case 'P':
		if cursor.scale == overlandOverview {
			cursor.scale = overlandSurveyed
		}
		cursor.partyMoved(m.view.Location.Hex.At)
		return 0, true
	case 'G':
		if cursor.hex == m.view.Location.Hex.At {
			if cursor.homeward {
				return 0, false
			}
			for _, action := range []door.Key{'A', 'Y'} {
				if selected, _ := m.activate(cursor, action); selected != 0 {
					return selected, false
				}
			}
		}
		if route, _ := m.route(cursor.hex); len(route) > 0 {
			first := m.neighbors[route[0]]
			if m.canMove(m.neighborCost(first)) {
				return m.neighborKey(first), false
			}
		}
		return 0, false
	case 'A', 'I', 'M', 'Y', 'H':
		if cursor.hex != m.view.Location.Hex.At {
			return 0, false
		}
	}
	index := slices.IndexFunc(m.base.Items, func(item screen.Item) bool { return door.Key(item.Key) == key })
	if index < 0 || m.base.Items[index].Disabled {
		return 0, false
	}
	if index < len(m.view.Neighbors) {
		if !cursor.homeward {
			cursor.focus(m.view.Neighbors[index].At)
		}
		if !m.canMove(m.neighborCost(index)) {
			return 0, true
		}
	}
	return key, false
}

func (m overlandMap) stepZoom(cursor *overlandCursor, steps int) bool {
	scale := min(int(overlandOverview), max(int(overlandLocal), int(cursor.scale)+steps))
	return m.zoom(cursor, overlandScale(scale))
}

func (m overlandMap) zoom(cursor *overlandCursor, scale overlandScale) bool {
	if cursor.scale == scale {
		return false
	}
	origin := m.view.Location.Hex.At
	switch {
	case scale == overlandLocal:
		cursor.center = origin
		if !cursor.homeward && overlandDistance(cursor.hex, origin) > overlandLocalRadius {
			cursor.focus(origin)
		}
	case scale == overlandSurveyed && cursor.scale == overlandOverview:
		cursor.center = cursor.hex
	case cursor.scale == overlandLocal:
		cursor.center = origin
	}
	cursor.scale, cursor.key = scale, 0
	return true
}

func (m overlandMap) selectHex(cursor *overlandCursor, at travel.Hex) {
	if m.view.Home != nil && at != m.view.Home.At {
		cursor.homeward = false
	}
	cursor.focus(at)
}

func (m overlandMap) updateDestination(cursor *overlandCursor) {
	if !cursor.homeward {
		return
	}
	if m.view.Home == nil {
		cursor.homeward = false
		cursor.recenter(m.view.Location.Hex.At)
		return
	}
	cursor.focus(m.view.Home.At)
}

func (cursor *overlandCursor) partyMoved(at travel.Hex) {
	cursor.center, cursor.key = at, 0
	if !cursor.homeward {
		cursor.focus(at)
	}
}

func (m overlandMap) dragInput(viewport screen.CanvasViewport, frame overlandFrame, cursor *overlandCursor, key door.Key) (door.Key, bool, bool) {
	if x, y, dragging := key.MouseDrag(); dragging {
		pt, valid := viewport.Point(x, y)
		if cursor.drag == nil || !valid {
			return 0, false, true
		}
		delta := frame.projection.hexDelta(pt.Sub(cursor.drag.start))
		center := travel.Hex{Q: cursor.drag.center.Q - delta.Q, R: cursor.drag.center.R - delta.R}
		cursor.drag.moved = cursor.drag.moved || pt != cursor.drag.start
		changed := center != cursor.center
		cursor.center = center
		return 0, changed, true
	}
	if x, y, released := key.MouseRelease(); released {
		drag := cursor.drag
		cursor.drag = nil
		if drag == nil || drag.moved {
			return 0, false, true
		}
		if pt, valid := viewport.Point(x, y); valid {
			if at, hit := frame.hexAt(pt); hit {
				m.selectHex(cursor, at)
				if cursor.scale == overlandOverview {
					// A click without a drag zooms in, as on the hex overview.
					cursor.scale, cursor.center = overlandSurveyed, at
				}
				return 0, true, true
			}
		}
		return 0, false, true
	}
	if x, y, wheel, click := key.Mouse(); click && wheel == 0 && (cursor.scale == overlandSurveyed || m.paintedOverview(*cursor)) {
		if pt, valid := viewport.Point(x, y); valid && pt.In(frame.chart) {
			cursor.drag = &overlandDrag{start: pt, center: cursor.chartCenter(m.view.Location.Hex.At)}
			return 0, false, true
		}
	}
	return 0, false, false
}

// paintedPanStep is how many hexes an arrow key pans the painted overview.
const paintedPanStep = 12

// paintedOverview reports whether the chart shows the painted atlas, which
// pans like the surveyed view instead of showing everything at once.
func (m overlandMap) paintedOverview(cursor overlandCursor) bool {
	return cursor.scale == overlandOverview && loadPaintedMap() != nil && frontier.March.Contains(m.view.Location.Hex.At)
}

func (m overlandMap) canMove(cost int) bool {
	return m.view.Location.Interior == "" && cost > 0 && m.view.Remaining >= cost
}

func overlandNeighborCost(view world.TravelView, index int) int {
	if cost := view.Neighbors[index].Cost; cost > 0 {
		return cost
	}
	return view.Rules.UnitsPerHex
}

func (m overlandMap) neighborCost(index int) int {
	return overlandNeighborCost(m.view, index)
}

// route prices the cheapest known trail. The worker supplies the current
// legal neighbors and their prices. Projected steps stay on surveyed ground.
func (m overlandMap) route(goal travel.Hex) (path []travel.Hex, cost int) {
	origin := m.view.Location.Hex.At
	if goal == origin || !m.terrain[goal].Passable {
		return nil, 0
	}
	path, cost, _ = frontier.CheapestRoute(origin, goal, func(from, to travel.Hex) int {
		if !m.terrain[to].Passable {
			return 0
		}
		if from == origin {
			if index, allowed := m.neighbors[to]; allowed {
				return m.neighborCost(index)
			}
			return 0
		}
		if !m.weighted {
			return m.view.Rules.UnitsPerHex
		}
		return frontier.TravelCost(m.view.Rules.UnitsPerHex, m.terrain[from], m.terrain[to])
	})
	return path, cost
}

func overlandDistance(a, b travel.Hex) int {
	q, r := a.Q-b.Q, a.R-b.R
	return max(absHex(q), absHex(r), absHex(q+r))
}

type overlandFrame struct {
	founderFrame
	chart      image.Rectangle
	cells      []overlandCell
	projection overlandProjection
	overview   bool
	trail      marchRoute
}

type overlandCell struct {
	at      travel.Hex
	center  image.Point
	outline []image.Point
}

func (f overlandFrame) hexAt(pt image.Point) (travel.Hex, bool) {
	if !pt.In(f.chart) {
		return travel.Hex{}, false
	}
	if f.overview {
		return f.projection.at(pt), true
	}
	for _, cell := range f.cells {
		if overlandContains(cell.outline, pt) {
			return cell.at, true
		}
	}
	return travel.Hex{}, false
}

func overlandContains(polygon []image.Point, pt image.Point) bool {
	for i, point := range polygon {
		next := polygon[(i+1)%len(polygon)]
		edge, offset := next.Sub(point), pt.Sub(point)
		if edge.X*offset.Y-edge.Y*offset.X < 0 {
			return false
		}
	}
	return true
}

// overlandDirectionKey ties each hex direction to one number key, so a blocked
// side leaves a gap instead of renumbering the open ones. Keys follow the
// atlas facing order: 1 southeast, 2 northeast, 3 north, 4 northwest,
// 5 southwest, 6 south.
func overlandDirectionKey(from, to travel.Hex) byte {
	if index := slices.Index(frontier.Neighborhood(from), to); index >= 0 {
		return byte('1' + index)
	}
	return 0
}

// neighborKey is the number key for view.Neighbors[index].
func neighborKey(view world.TravelView, index int) byte {
	if key := overlandDirectionKey(view.Location.Hex.At, view.Neighbors[index].At); key != 0 {
		return key
	}
	// Not adjacent on the atlas: fall back to list order past the six sides.
	return byte('7' + index)
}

func (m overlandMap) neighborKey(index int) door.Key {
	return door.Key(neighborKey(m.view, index))
}

// neighborIndex maps a number key back to its slot in view.Neighbors.
func (m overlandMap) neighborIndex(key door.Key) (int, bool) {
	for i := range m.view.Neighbors {
		if m.neighborKey(i) == key {
			return i, true
		}
	}
	return 0, false
}
