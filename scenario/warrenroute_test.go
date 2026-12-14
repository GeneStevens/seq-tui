package scenario_test

import (
	"sync"
	"testing"

	"github.com/GeneStevens/seq-tui/model"
	"github.com/GeneStevens/seq-tui/scenario"
	"github.com/GeneStevens/seq/content"
	"github.com/GeneStevens/seq/core"
)

// The Hollow Warren's floor is no longer one long gallery with shafts off it: the
// mouth has a dog-leg round two rock spurs, the shafts are in other places, and
// the rooms hold rock footprints. The scenarios that walk it therefore take their
// way from the pack's own ground (the same walkable test the server walks by)
// instead of a hand-written list of corners that the next redraw would break.

var (
	warrenNavOnce sync.Once
	warrenNav     *core.Nav
	warrenZone    *core.Zone
)

// warrenGround is the Warren's walkable ground, built once.
func warrenGround(t *testing.T) (*core.Zone, *core.Nav) {
	t.Helper()
	warrenNavOnce.Do(func() {
		z, err := content.Zone(scenario.Warren)
		if err != nil || z == nil {
			return
		}
		warrenZone, warrenNav = z, core.BuildNav(z)
	})
	if warrenNav == nil {
		t.Fatalf("the Warren's ground is not in the packs")
	}
	return warrenZone, warrenNav
}

// clear says a walker can stand at p with the margin (the ground it keeps clear of
// rock and walls, in millimetres) all round it.
func clear(n *core.Nav, p core.Pos, margin int) bool {
	for _, d := range [][2]int{{0, 0}, {margin, 0}, {-margin, 0}, {0, margin}, {0, -margin}} {
		if !n.Walkable(core.Pos{X: p.X + d[0], Y: p.Y + d[1]}) {
			return false
		}
	}
	return true
}

// routeGrid is a breadth-first search of the ground from a point, in cells of
// routeCell: the cell reached, how it was reached, and the order they were reached in.
type routeGrid struct {
	n      *core.Nav
	w, h   int
	prev   []int // the cell a cell was reached from; -1 for the start, -2 for not reached
	order  []int
	origin core.Pos
	cell   int // the grid's cell, in millimetres
	margin int // the ground a walker keeps clear of rock and walls
}

func (g *routeGrid) at(i int) core.Pos {
	return core.Pos{X: g.origin.X + (i%g.w)*g.cell, Y: g.origin.Y + (i/g.w)*g.cell}
}

// searchFrom finds the way over the ground from a point to every cell it reaches,
// on a grid of the cell's size that has the point on it (so a walker that takes
// whole cells for steps, as the keys do with 3 m, turns exactly where the path
// turns). A step to a neighbour cell is a step along the grid (four ways), taken
// when the walker can stand clear in the neighbour and the straight line to it
// is walkable.
func searchFrom(t *testing.T, from [2]int64, cell, margin int) *routeGrid {
	t.Helper()
	z, n := warrenGround(t)
	g := &routeGrid{n: n, cell: cell, margin: margin}
	// The grid has the point on it, and covers the zone's bounds.
	left := (int(from[0]) - z.Bounds.MinX) / cell
	below := (int(from[1]) - z.Bounds.MinY) / cell
	g.origin = core.Pos{X: int(from[0]) - left*cell, Y: int(from[1]) - below*cell}
	g.w = (z.Bounds.MaxX-g.origin.X)/cell + 1
	g.h = (z.Bounds.MaxY-g.origin.Y)/cell + 1
	g.prev = make([]int, g.w*g.h)
	for i := range g.prev {
		g.prev[i] = -2
	}
	start := below*g.w + left
	g.prev[start] = -1
	g.order = []int{start}
	for q := 0; q < len(g.order); q++ {
		i := g.order[q]
		x, y := i%g.w, i/g.w
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+d[0], y+d[1]
			if nx < 0 || ny < 0 || nx >= g.w || ny >= g.h || g.prev[ny*g.w+nx] != -2 {
				continue
			}
			j := ny*g.w + nx
			if !clear(n, g.at(j), margin) || !n.LineWalkable(g.at(i), g.at(j)) {
				continue
			}
			g.prev[j] = i
			g.order = append(g.order, j)
		}
	}
	return g
}

// path is the cells from the start to the cell.
func (g *routeGrid) path(to int) []int {
	var p []int
	for i := to; i >= 0; i = g.prev[i] {
		p = append(p, i)
	}
	for l, r := 0, len(p)-1; l < r; l, r = l+1, r-1 {
		p[l], p[r] = p[r], p[l]
	}
	return p
}

// corners are the points where a path turns, with its end: the legs between them
// run along x or along y, so a walker that goes x first and then y (walkVia,
// walkBoth) follows the path.
func (g *routeGrid) corners(path []int) [][2]int64 {
	var out [][2]int64
	for k := 1; k < len(path); k++ {
		last := k == len(path)-1
		if last || path[k+1]-path[k] != path[k]-path[k-1] {
			p := g.at(path[k])
			out = append(out, [2]int64{int64(p.X), int64(p.Y)})
		}
	}
	return out
}

// pulled are the points of a path a walker that goes straight between them can
// follow: each leg is the longest straight line along the ground from where the
// last one ended.
func (g *routeGrid) pulled(path []int) [][2]int64 {
	var out [][2]int64
	anchor := 0
	for anchor < len(path)-1 {
		far := anchor + 1
		for j := len(path) - 1; j > anchor+1; j-- {
			if g.straight(g.at(path[anchor]), g.at(path[j])) {
				far = j
				break
			}
		}
		p := g.at(path[far])
		out = append(out, [2]int64{int64(p.X), int64(p.Y)})
		anchor = far
	}
	return out
}

// straight says the line from a to b keeps the margin all along it.
func (g *routeGrid) straight(a, b core.Pos) bool {
	if !g.n.LineWalkable(a, b) {
		return false
	}
	steps := max(iabs(b.X-a.X), iabs(b.Y-a.Y)) / 500
	for s := 0; s <= steps; s++ {
		p := core.Pos{X: a.X + (b.X-a.X)*s/max(steps, 1), Y: a.Y + (b.Y-a.Y)*s/max(steps, 1)}
		if !clear(g.n, p, g.margin) {
			return false
		}
	}
	return true
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// cellOf is the grid cell nearest to the point.
func (g *routeGrid) cellOf(p [2]int64) int {
	cx := (int(p[0]) - g.origin.X + g.cell/2) / g.cell
	cy := (int(p[1]) - g.origin.Y + g.cell/2) / g.cell
	return cy*g.w + cx
}

// warrenCorners are the corners of the way along the Warren's ground from one
// point to another, for a walker that goes along x and then along y.
func warrenCorners(t *testing.T, from, to [2]int64) [][2]int64 {
	t.Helper()
	g := searchFrom(t, from, 3000, 500)
	end := g.cellOf(to)
	if g.prev[end] == -2 {
		t.Fatalf("there is no way along the Warren's ground from %v to %v", from, to)
	}
	return append(g.corners(g.path(end)), to)
}

// warrenStop finds where to stop six metres or so short of a mob that stands at
// the point: the nearest ground, by the way walked from a point, within 6.5 m of
// it and in sight of it, and the straight legs that take a walker there.
func warrenStop(t *testing.T, from, mob [2]int64) ([2]int64, [][2]int64) {
	t.Helper()
	z, _ := warrenGround(t)
	g := searchFrom(t, from, 2000, 1000)
	m := core.Pos{X: int(mob[0]), Y: int(mob[1])}
	for _, i := range g.order {
		p := g.at(i)
		if iabs(p.X-m.X) > 6500 || iabs(p.Y-m.Y) > 6500 || (p.X-m.X)*(p.X-m.X)+(p.Y-m.Y)*(p.Y-m.Y) > 6500*6500 || z.Blocked(p, m) {
			continue
		}
		stop := [2]int64{int64(p.X), int64(p.Y)}
		return stop, g.pulled(g.path(i))
	}
	t.Fatalf("there is no ground within 6.5 m of %v in sight of it, reached from %v", mob, from)
	return [2]int64{}, nil
}

// selfPos is where the player stands.
func selfPos(p *scenario.Player) (pos [2]int64) {
	p.Model(func(m *model.Model) { pos = [2]int64{m.Self.Pos.GetX(), m.Self.Pos.GetY()} })
	return
}

// walkWarren walks the player by the arrow keys to the point, by the way the
// Warren's ground allows. The way is found again at each corner, from where the
// player stands then: the keys' steps are not exact, and a walk that kept to a
// way found at the start would drift into the rock by the end.
func walkWarren(t *testing.T, w *scenario.World, p *scenario.Player, to [2]int64) {
	t.Helper()
	for range 200 {
		at := selfPos(p)
		if iabs(int(to[0]-at[0])) < 3000 && iabs(int(to[1]-at[1])) < 3000 {
			return
		}
		walkVia(t, w, p, warrenCorners(t, at, to)[0])
	}
	t.Fatalf("the player did not reach %v: at %v", to, selfPos(p))
}

// walkWarrenBoth is walkBoth by the way the Warren's ground allows, found again
// at each corner from where the first of them stands.
func walkWarrenBoth(t *testing.T, w *scenario.World, to [2]int64, ps ...*scenario.Player) {
	t.Helper()
	for range 200 {
		at := selfPos(ps[0])
		if iabs(int(to[0]-at[0])) < 3000 && iabs(int(to[1]-at[1])) < 3000 {
			return
		}
		walkBoth(t, w, warrenCorners(t, at, to)[0], ps...)
	}
	t.Fatalf("the players did not reach %v: at %v", to, selfPos(ps[0]))
}
