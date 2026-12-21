package dmminstance

import (
	"sync/atomic"

	"sdmm/internal/dmapi/dmmap/dmmdata/dmmprefab"
	"sdmm/internal/util"
)

var id uint64

// ContentOwner receives changed tile coordinates.
type ContentOwner interface {
	MarkDirty(coord util.Point)
}

type Instance struct {
	id     uint64
	coord  util.Point
	prefab *dmmprefab.Prefab

	// owner is the live map this instance belongs to, if any.
	// Copies leave it nil so they cannot dirty the original map.
	owner ContentOwner
}

// SetContentOwner attaches the instance to a map.
func (i *Instance) SetContentOwner(owner ContentOwner) {
	i.owner = owner
}

// contentVersion changes whenever the prefab content of any instance of any map changes like a prefab
// swap (SetPrefab) or a change of the instance list of a tile (dmmap bumps it there too).
// It is what makes the derived data of a map - the prefab ID -> coords index of dmmap - know that it is stale.
// see dmmap/prefab_index.go for the complete list of the mutation paths and why it is complete.
var contentVersion atomic.Uint64

func ContentVersion() uint64 {
	return contentVersion.Load()
}

func TouchContent() {
	contentVersion.Add(1)
}

func (i *Instance) SetPrefab(prefab *dmmprefab.Prefab) {
	i.prefab = prefab
	TouchContent()
	if i.owner != nil {
		i.owner.MarkDirty(i.coord)
	}
}

// Copy returns a detached instance without an owner.
func (i Instance) Copy() Instance {
	return Instance{
		id:     i.id,
		coord:  i.coord,
		prefab: i.prefab,
	}
}

func (i Instance) Id() uint64 {
	return i.id
}

func (i Instance) Coord() util.Point {
	return i.coord
}

func (i Instance) Prefab() *dmmprefab.Prefab {
	return i.prefab
}

func New(coord util.Point, prefab *dmmprefab.Prefab) *Instance {
	id++
	return &Instance{
		id:     id,
		coord:  coord,
		prefab: prefab,
	}
}
