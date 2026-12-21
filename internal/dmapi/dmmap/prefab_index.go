package dmmap

import (
	"slices"

	"sdmm/internal/dmapi/dmmap/dmmdata/dmmprefab"
	"sdmm/internal/dmapi/dmmap/dmminstance"
	"sdmm/internal/util"
)

// prefabIndexPrefabsHint is the initial capacity for large maps.
const prefabIndexPrefabsHint = 1024

// PrefabCoords returns tiles containing prefabId, in tile order.
// The returned slice is owned by the map and invalid after the next content change.
func (d *Dmm) PrefabCoords(prefabId uint64) []util.Point {
	if d.prefabIndex == nil || d.prefabIndexVersion != dmminstance.ContentVersion() {
		d.buildPrefabIndex()
	}
	return d.prefabIndex[prefabId]
}

// buildPrefabIndex rebuilds the index in tile order.
func (d *Dmm) buildPrefabIndex() {
	version := dmminstance.ContentVersion()

	// Resolve each prefab ID once per build.
	resolved := make(map[*dmmprefab.Prefab]uint64, prefabIndexPrefabsHint)
	prefabId := func(prefab *dmmprefab.Prefab) uint64 {
		if prefabId, ok := resolved[prefab]; ok {
			return prefabId
		}
		prefabId := prefab.Id()
		resolved[prefab] = prefabId
		return prefabId
	}

	var tilePrefabs []uint64

	// Count first so each coords slice is allocated once.
	counts := make(map[uint64]int, prefabIndexPrefabsHint)
	for _, tile := range d.Tiles {
		tilePrefabs = tilePrefabs[:0]
		for _, instance := range tile.Instances() {
			prefabId := prefabId(instance.Prefab())
			if slices.Contains(tilePrefabs, prefabId) {
				continue
			}
			tilePrefabs = append(tilePrefabs, prefabId)
			counts[prefabId]++
		}
	}

	index := make(map[uint64][]util.Point, len(counts))
	for prefabId, count := range counts {
		index[prefabId] = make([]util.Point, 0, count)
	}

	for _, tile := range d.Tiles {
		tilePrefabs = tilePrefabs[:0]
		for _, instance := range tile.Instances() {
			prefabId := prefabId(instance.Prefab())
			if slices.Contains(tilePrefabs, prefabId) {
				continue
			}
			tilePrefabs = append(tilePrefabs, prefabId)
			index[prefabId] = append(index[prefabId], tile.Coord)
		}
	}

	d.prefabIndex = index
	d.prefabIndexVersion = version
}
