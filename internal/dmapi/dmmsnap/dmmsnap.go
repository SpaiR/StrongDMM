package dmmsnap

import (
	"sort"
	"strings"

	"sdmm/internal/dmapi/dm"
	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/dmapi/dmmap/dmmdata"
	"sdmm/internal/util"
	"sdmm/internal/util/debuglog"

	"github.com/rs/zerolog/log"
)

// dmmPatch is a batch of tile patches created by a single commit.
type dmmPatch struct {
	tiles []tilePatch

	// areasModified reports whether any of the patches changed the /area content of a tile.
	// Area zones are built from the /area paths only, so they are valid until the paths change.
	areasModified bool
}

// DmmSnap is a structure to store map states in the different moments of time.
// It stores patches between different map states, so UNDO/REDO operations simplified to the "apply patch operation".
// TODO: Possible to implement local VCS history.
type DmmSnap struct {
	// Initial map is a state before changes. Basically, it's a copy of the current map, which is modified.
	// When we commit changes with Commit method we compare and collect differences between unmodifiable and
	// modifiable states. Those differences are collected into patches.
	initial, current *dmmap.Dmm

	stateId int

	patches []dmmPatch
}

func New(current *dmmap.Dmm) *DmmSnap {
	s := &DmmSnap{current: current}
	s.syncInitialWithCurrent()
	return s
}

func (d *DmmSnap) Sync() {
	d.syncInitialWithCurrent()
}

func (d *DmmSnap) Initial() *dmmap.Dmm {
	return d.initial
}

func (d *DmmSnap) Current() *dmmap.Dmm {
	return d.current
}

// Commit creates a patch with the map changes between two snapshot states.
// stateId is an integer value, which can be used in the future to iterate snapshot to the specific state.
// The last return value reports whether any of the created patches changed the /area content of a
// tile. Area zones are rebuilt from the /area paths only, so they have to be rebuilt only when it is true.
// Only dirty tiles are compared since the last commit.
func (d *DmmSnap) Commit() (int, []util.Point, bool) {
	if debuglog.Enabled {
		log.Print("committing snapshot state...")
	}

	var tilePatches []tilePatch
	var areasModified bool

	// Consume dirty coords in map order for identical patches.
	dirtyCoords := d.current.DirtyTiles()
	d.current.ClearDirty()

	for _, coord := range dirtyCoords {
		// Skip coords removed by a map-size change.
		if !d.current.HasTile(coord) || !d.initial.HasTile(coord) {
			continue
		}

		currentTile := d.current.GetTile(coord)
		initialTile := d.initial.GetTile(coord)

		currInstances := currentTile.Instances()
		initialInstances := initialTile.Instances()

		// If tiles contents have different length, then they are different for sure.
		tileModified := len(currInstances) != len(initialInstances)

		if !tileModified {
			tileModified = !currInstances.PrefabsEquals(initialInstances)
		}

		// No changes - no patch.
		if !tileModified {
			continue
		}

		tilePatches = append(tilePatches, tilePatch{
			coord:    currentTile.Coord,
			backward: initialInstances.Prefabs(),
			forward:  currInstances.Prefabs(),
		})

		if !areasModified && areaPathsModified(initialInstances, currInstances) {
			areasModified = true
		}
	}

	var tilesToUpdate []util.Point

	// Add new patches and sync map states.
	if len(tilePatches) != 0 {
		if debuglog.Enabled {
			log.Print("collected snapshot patches count:", len(tilePatches))
		}

		// Drop all patches, if their stateId is more than the current one.
		d.patches = append(d.patches[:d.stateId], dmmPatch{
			tiles:         tilePatches,
			areasModified: areasModified,
		})
		// Apply created patch to the initial state, so it will be synced with the current one.
		d.patchState(d.stateId, true, patchInitial)
		// Update stateId to a new value.
		d.stateId = len(d.patches)

		// Collect tiles to update from created tile patches
		tilesToUpdate = make([]util.Point, 0, len(tilePatches))
		for _, patch := range tilePatches {
			tilesToUpdate = append(tilesToUpdate, patch.coord)
		}
	}

	if debuglog.Enabled {
		log.Print("snapshot state committed")
	}

	return d.stateId, tilesToUpdate, areasModified
}

// GoTo will update DmmSnap state by applying patches.
// It reports whether any of the applied patches changed the /area content of a tile, so the
// caller knows whether the area zones have to be rebuilt.
func (d *DmmSnap) GoTo(stateId int) bool {
	if debuglog.Enabled {
		log.Print("changing snapshot state to:", stateId)
	}
	return d.goTo(stateId, patchFull)
}

func (d *DmmSnap) goTo(stateId int, patchType patchType) bool {
	if d.stateId == stateId {
		return false
	}

	isForward := d.stateId < stateId

	// A backward patch is applied from the state it leads to, so its id is one less.
	patchId := d.stateId
	if !isForward {
		patchId--
	}

	d.patchState(patchId, isForward, patchType)

	if isForward {
		d.stateId++
	} else {
		d.stateId--
	}

	return d.goTo(stateId, patchType) || d.patches[patchId].areasModified
}

type patchType int

const (
	patchInitial patchType = 1
	patchCurrent patchType = 2
	patchFull              = patchInitial | patchCurrent
)

func (p patchType) String() string {
	var results []string
	if p&patchInitial != 0 {
		results = append(results, "patchInitial")
	}
	if p&patchCurrent != 0 {
		results = append(results, "patchCurrent")
	}
	return strings.Join(results, "|")
}

func (d *DmmSnap) patchState(stateId int, isForward bool, patchType patchType) {
	if debuglog.Enabled {
		log.Printf("patching:[%d], forward:[%t], type:[%s]", stateId, isForward, patchType)
	}
	for _, patch := range d.patches[stateId].tiles {
		var prefabs dmmdata.Prefabs
		if isForward {
			prefabs = patch.forward
		} else {
			prefabs = patch.backward
		}

		// Update current map.
		if patchType&patchCurrent != 0 {
			d.current.GetTile(patch.coord).InstancesSet(prefabs)
		}

		// Update initial map.
		if patchType&patchInitial != 0 {
			d.initial.GetTile(patch.coord).InstancesSet(prefabs)
		}
	}
}

// Basically, does a full copy of the current state to the initial one.
func (d *DmmSnap) syncInitialWithCurrent() {
	log.Print("syncing initial state with the current...")

	d.initial = &dmmap.Dmm{
		Name: d.current.Name,
		Path: d.current.Path,
		MaxX: d.current.MaxX,
		MaxY: d.current.MaxY,
		MaxZ: d.current.MaxZ,
	}

	// Copy tiles without owners so the initial state stays detached.
	d.initial.Tiles = make([]*dmmap.Tile, 0, len(d.current.Tiles))
	for _, tile := range d.current.Tiles {
		tileCopy := tile.Copy()
		d.initial.Tiles = append(d.initial.Tiles, &tileCopy)
	}

	// The initial state now matches the current state.
	d.current.ClearDirty()
	d.initial.ClearDirty()

	log.Print("initial state synced with the current")
}

type tilePatch struct {
	coord util.Point

	backward dmmdata.Prefabs // State to restore.
	forward  dmmdata.Prefabs // State to reproduce.
}

// areaPathsModified reports whether the /area content of the two tile states differs.
// Area zones are keyed by the /area path only, so a change of any other content
// (or of the area variables) leaves them valid.
func areaPathsModified(before, after dmmap.Instances) bool {
	beforePaths := areaPaths(before)
	afterPaths := areaPaths(after)

	if len(beforePaths) != len(afterPaths) {
		return true
	}
	for idx := range beforePaths {
		if beforePaths[idx] != afterPaths[idx] {
			return true
		}
	}
	return false
}

// areaPaths collects the sorted paths of the /area instances of the tile state.
// Sorting makes the comparison independent of the instances order.
func areaPaths(instances dmmap.Instances) []string {
	var paths []string
	for _, instance := range instances {
		if path := instance.Prefab().Path(); dm.IsPath(path, "/area") {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths
}
