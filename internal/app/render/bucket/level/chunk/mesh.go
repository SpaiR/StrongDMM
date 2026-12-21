package chunk

import (
	"sort"

	"sdmm/internal/app/render/bucket/level/chunk/unit"
	"sdmm/internal/app/render/geometry"
	"sdmm/internal/util"
)

// Reused between mesh builds.
type Groups struct {
	layers   []float32
	units    []unit.Unit
	bounds   []util.Bounds
	textures []uint32
	emission emissionScratch
}

func NewGroups() *Groups {
	return &Groups{}
}

type emissionScratch struct {
	order []int
	taken []bool
}

// Keep overlapping sprites in canonical order, then merge texture runs where possible.
func (c *Chunk) BuildMesh(keep func(u unit.Unit) bool, scratch *Groups) {
	c.Mesh.Reset()

	scratch.layers = scratch.layers[:0]
	for layer := range c.UnitsByLayers {
		scratch.layers = append(scratch.layers, layer)
	}
	sort.Slice(scratch.layers, func(i, j int) bool { return scratch.layers[i] < scratch.layers[j] })

	// Cull bounds are the chunk's own bounds expanded by every emitted quad,
	// since sprites can overhang their chunk.
	cullBounds := c.ViewBounds

	for _, layer := range scratch.layers {
		scratch.units = scratch.units[:0]
		scratch.bounds = scratch.bounds[:0]
		scratch.textures = scratch.textures[:0]

		for _, u := range c.UnitsByLayers[layer] {
			if keep != nil && !keep(u) {
				continue
			}
			scratch.units = append(scratch.units, u)
			scratch.bounds = append(scratch.bounds, u.ViewBounds())
			scratch.textures = append(scratch.textures, u.Sprite().Texture())
		}

		if len(scratch.units) == 0 {
			continue
		}

		order := emissionOrder(scratch.bounds, scratch.textures, &scratch.emission)

		runs := c.Mesh.LayerRuns[layer]
		var run geometry.Run
		for i, index := range order {
			bounds := scratch.bounds[index]

			// Start a new run when the texture changes.
			if i == 0 || scratch.textures[index] != run.Texture {
				if i > 0 {
					run.IndexCount = int32(len(c.Mesh.Indices) - run.FirstIndex)
					c.Mesh.Runs = append(c.Mesh.Runs, run)
					runs = append(runs, run)
				}
				run = geometry.Run{Texture: scratch.textures[index], FirstIndex: len(c.Mesh.Indices)}
			}

			u := scratch.units[index]
			sprite := u.Sprite()

			c.Mesh.Vertices, c.Mesh.Indices = geometry.AppendQuad(
				c.Mesh.Vertices, c.Mesh.Indices,
				bounds.X1, bounds.Y1, bounds.X2, bounds.Y2,
				u.R(), u.G(), u.B(), u.A(),
				sprite.U1, sprite.V1, sprite.U2, sprite.V2,
			)

			cullBounds = union(cullBounds, bounds)
		}

		run.IndexCount = int32(len(c.Mesh.Indices) - run.FirstIndex)
		c.Mesh.Runs = append(c.Mesh.Runs, run)
		runs = append(runs, run)

		c.Mesh.LayerRuns[layer] = runs
	}

	c.CullBounds = cullBounds
}

// Keep overlaps in canonical order while merging texture runs.
func emissionOrder(bounds []util.Bounds, textures []uint32, scratch *emissionScratch) []int {
	scratch.order = scratch.order[:0]
	scratch.taken = scratch.taken[:0]
	for range bounds {
		scratch.taken = append(scratch.taken, false)
	}

	for i := range bounds {
		if scratch.taken[i] {
			continue
		}

		texture := textures[i]
		for j := i; j < len(bounds); j++ {
			if scratch.taken[j] || textures[j] != texture {
				continue
			}
			if !passable(bounds, scratch.taken, i, j) {
				continue
			}
			scratch.taken[j] = true
			scratch.order = append(scratch.order, j)
		}
	}

	return scratch.order
}

// Can this unit move ahead without crossing an overlap?
func passable(bounds []util.Bounds, taken []bool, from, to int) bool {
	if to <= from {
		return true
	}

	target := bounds[to]
	for k := from + 1; k < to; k++ {
		if taken[k] {
			continue
		}

		passed := bounds[k]
		if passed.X1 < target.X2 && target.X1 < passed.X2 &&
			passed.Y1 < target.Y2 && target.Y1 < passed.Y2 {
			return false
		}
	}

	return true
}

func union(bounds, with util.Bounds) util.Bounds {
	return util.Bounds{
		X1: min(bounds.X1, with.X1),
		Y1: min(bounds.Y1, with.Y1),
		X2: max(bounds.X2, with.X2),
		Y2: max(bounds.Y2, with.Y2),
	}
}
