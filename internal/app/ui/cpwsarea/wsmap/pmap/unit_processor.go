package pmap

import (
	"sdmm/internal/app/render/bucket/level/chunk/unit"
)

// ProcessUnit filters map units at bake time (not per frame), so it must be side-effect free.
func (p *PaneMap) ProcessUnit(u unit.Unit) bool {
	return !p.app.PathsFilter().IsHiddenPath(u.Instance().Prefab().Path())
}
