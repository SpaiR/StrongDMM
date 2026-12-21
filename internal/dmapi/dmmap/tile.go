package dmmap

import (
	"sdmm/internal/dmapi/dm"
	"sdmm/internal/dmapi/dmmap/dmmdata"
	"sdmm/internal/dmapi/dmmap/dmmdata/dmmprefab"
	"sdmm/internal/dmapi/dmmap/dmminstance"
	"sdmm/internal/util"
)

type Tile struct {
	Coord     util.Point
	instances Instances

	// owner is the live map this tile belongs to, if any.
	// Copies leave it nil so they cannot dirty the original map.
	owner *Dmm
}

// Copy returns a detached tile without an owner.
func (t Tile) Copy() Tile {
	return Tile{
		Coord:     t.Coord,
		instances: t.instances.DeepCopy(),
	}
}

func (t *Tile) attach(owner *Dmm) {
	t.owner = owner
	if t.owner == nil {
		return
	}
	for _, instance := range t.instances {
		instance.SetContentOwner(t.owner)
	}
}

// attachInstances attaches new instances to the tile's owner.
func (t *Tile) attachInstances() {
	if t.owner == nil {
		return
	}
	for _, instance := range t.instances {
		instance.SetContentOwner(t.owner)
	}
}

func (t *Tile) markDirty() {
	if t.owner == nil {
		return
	}
	t.owner.MarkDirty(t.Coord)
}

func (t *Tile) Set(instances Instances) {
	t.instances = instances
	t.attachInstances()
	t.markDirty()
	dmminstance.TouchContent()
}

func (t Tile) Instances() Instances {
	return t.instances
}

func (t *Tile) InstancesSet(prefabs dmmdata.Prefabs) {
	t.instances = InstancesFromPrefabs(t.Coord, prefabs)
	t.attachInstances()
	t.markDirty()
	dmminstance.TouchContent()
}

func (t *Tile) InstancesAdd(prefab *dmmprefab.Prefab) {
	t.instances = append(t.instances, dmminstance.New(t.Coord, prefab))
	t.attachInstances()
	t.markDirty()
	dmminstance.TouchContent()
}

func (t *Tile) InstancesRemoveByPath(pathToRemove string) {
	instances := make(Instances, 0, len(t.instances))
	for _, instance := range t.instances {
		if !dm.IsPath(instance.Prefab().Path(), pathToRemove) {
			instances = append(instances, instance)
		}
	}
	t.instances = instances
	t.markDirty()
	dmminstance.TouchContent()
}

func (t *Tile) InstancesRemoveByInstance(i *dmminstance.Instance) {
	for idx, instance := range t.instances {
		if instance.Id() == i.Id() {
			t.instances = append(t.instances[:idx], t.instances[idx+1:]...)
			t.markDirty()
			dmminstance.TouchContent()
			return
		}
	}
}

// InstancesRegenerate adds missing base prefabs, if there are some of them.
func (t *Tile) InstancesRegenerate() {
	var hasArea, hasTurf bool
	for _, instance := range t.instances {
		if dm.IsPath(instance.Prefab().Path(), "/area") {
			hasArea = true
		} else if dm.IsPath(instance.Prefab().Path(), "/turf") {
			hasTurf = true
		}
	}
	if !hasArea {
		t.InstancesAdd(BaseArea)
	}
	if !hasTurf {
		t.InstancesAdd(BaseTurf)
	}
}
