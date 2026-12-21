package level

import (
	"slices"
	"sort"

	"sdmm/internal/app/render/bucket/level/chunk"
	"sdmm/internal/app/render/bucket/level/chunk/unit"
	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/util"
)

// Level stores Chunk's data for a specific Z-level of the map.
type Level struct {
	value int

	// Chunks: all chunks on this level.
	Chunks map[util.Point]*chunk.Chunk
	// Layers: all layers present.
	Layers []float32
	// ChunksByLayers: chunks per layer.
	ChunksByLayers map[float32][]*chunk.Chunk
}

func New(dmm *dmmap.Dmm, level int) *Level {
	return &Level{
		value:  level,
		Chunks: generateChunks(dmm.MaxX, dmm.MaxY, dmmap.WorldIconSize),
	}
}

// Update updates current level chunks data and returns the chunks which were updated.
// If tilesToUpdate is not nil, then only chunks with provided tiles will be updated.
func (l *Level) Update(dmm *dmmap.Dmm, tilesToUpdate []util.Point) []*chunk.Chunk {
	var updatedChunks []*chunk.Chunk

	if tilesToUpdate != nil {
		// use hint to do fast
		// a scan of the chunks collected so far costs O(tiles × chunks),
		// a set costs O(tiles)
		hint := len(tilesToUpdate)
		if len(l.Chunks) < hint {
			hint = len(l.Chunks)
		}
		seen := make(map[*chunk.Chunk]struct{}, hint)

		for _, tile := range tilesToUpdate {
			c := l.Chunks[findChunkBounds(tile.X, tile.Y)]
			if _, ok := seen[c]; ok {
				continue
			}

			seen[c] = struct{}{}
			c.Update(dmm, l.value)
			updatedChunks = append(updatedChunks, c)
		}
	} else {
		updatedChunks = make([]*chunk.Chunk, 0, len(l.Chunks))
		for _, c := range l.Chunks {
			c.Update(dmm, l.value)
			updatedChunks = append(updatedChunks, c)
		}
	}

	l.createChunksLayers()

	return updatedChunks
}

// ChunkAt returns a chunk which contains the provided tile, or nil if there is no such chunk.
func (l *Level) ChunkAt(coord util.Point) *chunk.Chunk {
	return l.Chunks[findChunkBounds(coord.X, coord.Y)]
}

// LayerNeedsLevelOrder reports whether the layer has to be drawn in the canonical order of the whole
// level, because one of its chunks which intersects the area reaches into a neighbouring chunk which
// intersects the area as well and has units on the layer
// The cost is O(chunks of the layer which intersect the area) i think
func (l *Level) LayerNeedsLevelOrder(layer float32, area util.Bounds) bool {
	for _, c := range l.ChunksByLayers[layer] {
		if !c.Crosses() {
			continue
		}

		if !c.CullBounds.ContainsV(area) {
			continue
		}

		if c.CrossesRight(layer) && l.neighbourHasLayer(c.MapBounds.X2+1, c.MapBounds.Y1, layer, area) {
			return true
		}
		if c.CrossesTop(layer) && l.neighbourHasLayer(c.MapBounds.X1, c.MapBounds.Y2+1, layer, area) {
			return true
		}
	}

	return false
}

// neighbourHasLayer reports whether the chunk with the provided origin is visible within the area
// and has units on the layer.
func (l *Level) neighbourHasLayer(x, y float32, layer float32, area util.Bounds) bool {
	c := l.Chunks[util.Point{X: int(x), Y: int(y)}]
	if c == nil || len(c.UnitsByLayers[layer]) == 0 {
		return false
	}
	return c.CullBounds.ContainsV(area)
}

// VisibleUnitsOrdered returns the units of the layer which intersect the area, in the canonical
// BYOND drawing order of the whole level: unit.Compare is applied to the units of every chunk at
// once, not to the units of a single chunk.
func (l *Level) VisibleUnitsOrdered(layer float32, area util.Bounds, dst []unit.Unit) []unit.Unit {
	dst = dst[:0]

	var chunkCount int

	for _, c := range l.ChunksByLayers[layer] {
		// A sprite can overhang its chunk, so the chunk's cull bounds are used here and not the
		// chunk's tile bounds.
		if !c.CullBounds.ContainsV(area) {
			continue
		}

		before := len(dst)
		for _, u := range c.UnitsByLayers[layer] {
			if !u.ViewBounds().ContainsV(area) {
				continue
			}
			dst = append(dst, u)
		}
		if len(dst) != before {
			chunkCount++
		}
	}

	if chunkCount < 2 {
		return dst
	}

	slices.SortStableFunc(dst, unit.Compare)

	return dst
}

func findChunkBounds(x, y int) util.Point {
	return util.Point{X: findChunkBound(x), Y: findChunkBound(y)}
}

func findChunkBound(value int) int {
	bound := 1
	for {
		if bound <= value && (bound+chunk.Size) >= value {
			return bound
		}
		bound += chunk.Size + 1
	}
}

// createChunksLayers rebuilds the layer index from scratch.
func (l *Level) createChunksLayers() {
	chunksByLayers := make(map[float32][]*chunk.Chunk, len(l.ChunksByLayers))
	for _, c := range l.Chunks {
		for chunkLayer := range c.UnitsByLayers {
			chunksByLayers[chunkLayer] = append(chunksByLayers[chunkLayer], c)
		}
	}

	// Sort each layer's chunks because map iteration order would reshuffle them every edit.
	for layer := range chunksByLayers {
		chunks := chunksByLayers[layer]
		sort.Slice(chunks, func(i, j int) bool {
			if chunks[i].MapBounds.X1 != chunks[j].MapBounds.X1 {
				return chunks[i].MapBounds.X1 < chunks[j].MapBounds.X1
			}
			return chunks[i].MapBounds.Y1 < chunks[j].MapBounds.Y1
		})
	}

	// Sort layers to do a proper rendering later.
	layers := make([]float32, 0, len(chunksByLayers))
	for layer := range chunksByLayers {
		if len(chunksByLayers[layer]) > 0 {
			layers = append(layers, layer)
		}
	}
	sort.Slice(layers, func(i, j int) bool { return layers[i] < layers[j] })

	l.Layers = layers
	l.ChunksByLayers = chunksByLayers
}
