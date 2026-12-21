package dmmap

import (
	"sort"
	"sync"

	"sdmm/internal/util"
)

const dirtyTilesHint = 128

// dirtySet tracks changed tile coordinates.
// The mutex protects access from the commit goroutine.
type dirtySet struct {
	mu    sync.Mutex
	tiles map[util.Point]struct{}
}

// dirtyInitMu guards lazy dirty-set creation.
var dirtyInitMu sync.Mutex

// dirtyState returns the dirty set of the map, creating it on the first mark.
func (d *Dmm) dirtyState() *dirtySet {
	if d.dirty != nil {
		return d.dirty
	}
	dirtyInitMu.Lock()
	defer dirtyInitMu.Unlock()
	if d.dirty == nil {
		d.dirty = &dirtySet{}
	}
	return d.dirty
}

func (d *Dmm) MarkDirty(coord util.Point) {
	if d == nil {
		return
	}

	dirty := d.dirtyState()

	dirty.mu.Lock()
	if dirty.tiles == nil {
		dirty.tiles = make(map[util.Point]struct{}, dirtyTilesHint)
	}
	dirty.tiles[coord] = struct{}{}
	dirty.mu.Unlock()
}

// DirtyTiles returns dirty coordinates in map order.
// The returned slice is caller-owned.
func (d *Dmm) DirtyTiles() []util.Point {
	if d == nil {
		return nil
	}

	dirty := d.dirtyState()

	dirty.mu.Lock()
	if len(dirty.tiles) == 0 {
		dirty.mu.Unlock()
		return nil
	}
	coords := make([]util.Point, 0, len(dirty.tiles))
	for coord := range dirty.tiles {
		coords = append(coords, coord)
	}
	dirty.mu.Unlock()

	sort.Slice(coords, func(i, j int) bool {
		a, b := coords[i], coords[j]
		if a.Z != b.Z {
			return a.Z < b.Z
		}
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	return coords
}

func (d *Dmm) ClearDirty() {
	if d == nil || d.dirty == nil {
		return
	}

	dirty := d.dirty

	dirty.mu.Lock()
	// Reuse the map capacity for the next edit.
	clear(dirty.tiles)
	dirty.mu.Unlock()
}

func (d *Dmm) attachTiles() {
	for _, tile := range d.Tiles {
		if tile == nil || tile.owner == d {
			continue
		}
		tile.attach(d)
	}
}
