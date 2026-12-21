package chunk

import (
	"slices"

	"sdmm/internal/app/render/bucket/level/chunk/unit"
	"sdmm/internal/app/render/geometry"
	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/util"
	"sdmm/internal/util/debuglog"

	"github.com/rs/zerolog/log"
)

// Size is a maximum number of tiles per axis for a single Chunk.
const Size = 24

// Chunk stores the actual data to render.
// Three bounds: view, map, cull. View = what's on screen; map = tile coords of the chunk.
// Cull = view expanded by the sprites' max overhang, so edge-anchored sprites
// never get culled with their chunk.
type Chunk struct {
	ViewBounds, MapBounds, CullBounds util.Bounds

	UnitsByLayers map[float32][]unit.Unit

	crossesRight, crossesTop map[float32]struct{}

	//if an instance pokes out over to another tile, and just to happens to cross as chunk, this is true
	crosses bool

	// Mesh is a baked world-space geometry of the chunk.
	Mesh geometry.ChunkMesh
}

func (c *Chunk) Crosses() bool {
	return c.crosses
}

func New(x1, y1, x2, y2, iconSize float32) *Chunk {
	viewBounds := util.Bounds{
		X1: (x1 - 1) * iconSize,
		Y1: (y1 - 1) * iconSize,
		X2: x2 * iconSize,
		Y2: y2 * iconSize,
	}

	return &Chunk{
		ViewBounds: viewBounds,
		CullBounds: viewBounds,
		MapBounds: util.Bounds{
			X1: x1,
			Y1: y1,
			X2: x2,
			Y2: y2,
		},
		Mesh: geometry.ChunkMesh{
			LayerRuns: make(map[float32][]geometry.Run),
		},
	}
}

// Update rebuilds the chunk's units from the map, one per tile.
func (c *Chunk) Update(dmm *dmmap.Dmm, level int) {
	unitsByLayers := make(map[float32][]unit.Unit, len(c.UnitsByLayers))
	for layer := range c.UnitsByLayers {
		unitsByLayers[layer] = make([]unit.Unit, 0, len(c.UnitsByLayers[layer]))
	}

	for x := c.MapBounds.X1; x <= c.MapBounds.X2; x++ {
		for y := c.MapBounds.Y1; y <= c.MapBounds.Y2; y++ {
			x, y := int(x), int(y)
			for _, i := range dmm.GetTile(util.Point{X: x, Y: y, Z: level}).Instances() {
				u := unit.Make(x, y, i, dmmap.WorldIconSize)
				unitsByLayers[u.Layer()] = append(unitsByLayers[u.Layer()], u)
			}
		}
	}

	for _, units := range unitsByLayers {
		slices.SortStableFunc(units, unit.Compare) //proper byond order here. group tex still works(by texture)
	}

	c.UnitsByLayers = unitsByLayers

	// The units are collected, so the chunk knows which of its layers can reach into a neighbour.
	c.UpdateCrossFlags(dmm.MaxX, dmm.MaxY)

	if debuglog.Enabled {
		log.Printf("chunk level [%d] updated: %v", level, c.MapBounds)
	}
}

func (c *Chunk) CrossesRight(layer float32) bool {
	_, ok := c.crossesRight[layer]
	return ok
}

func (c *Chunk) CrossesTop(layer float32) bool {
	_, ok := c.crossesTop[layer]
	return ok
}

// UpdateCrossFlags recomputes crossesRight and crossesTop from the chunk's units, in O(units).
//
// maxX and maxY are the map's last tile. A chunk at the map's right (top) edge has no neighbour to
// reach into, so it gets no flag in that direction.
func (c *Chunk) UpdateCrossFlags(maxX, maxY int) {
	if c.crossesRight != nil {
		clear(c.crossesRight)
	}
	if c.crossesTop != nil {
		clear(c.crossesTop)
	}
	c.crosses = false

	// An overhang is only interesting when there is a chunk to overhang into.
	checkRight := c.MapBounds.X2 < float32(maxX)
	checkTop := c.MapBounds.Y2 < float32(maxY)
	if !checkRight && !checkTop {
		return
	}

	right, top := c.ViewBounds.X2, c.ViewBounds.Y2
	for layer, units := range c.UnitsByLayers {
		// The answer is a yes/no per layer and direction, so the layer stops being scanned as soon
		// as both are known. A dense chunk holds many units which overhang, and without the early
		// exit every one of them would write the same map key again.
		wantRight, wantTop := checkRight, checkTop

		for i := 0; i < len(units); i++ {
			if !wantRight && !wantTop {
				break
			}

			bounds := units[i].ViewBounds()

			// The neighbour's own units start at this chunk's view edge at the earliest, so a unit
			// which does not pass the edge can't overlap one of them.
			if wantRight && bounds.X2 > right {
				if c.crossesRight == nil {
					c.crossesRight = make(map[float32]struct{}, 1)
				}
				c.crossesRight[layer] = struct{}{}
				wantRight = false
			}
			if wantTop && bounds.Y2 > top {
				if c.crossesTop == nil {
					c.crossesTop = make(map[float32]struct{}, 1)
				}
				c.crossesTop[layer] = struct{}{}
				wantTop = false
			}
		}
	}

	c.crosses = len(c.crossesRight) > 0 || len(c.crossesTop) > 0
}
