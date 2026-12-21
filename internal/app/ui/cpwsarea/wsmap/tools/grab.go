package tools

import (
	"math"

	"sdmm/internal/app/ui/cpwsarea/wsmap/pmap/overlay"
	"sdmm/internal/dmapi/dm"
	"sdmm/internal/dmapi/dmmap/dmmdata"

	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/util"

	"github.com/rs/zerolog/log"
)

type tSelectMode int

const (
	tSelectModeSelectArea tSelectMode = iota
	tSelectModeMoveArea
)

// ToolGrab can be used to select a specific tiles area and to manipulate the selected area state.
// Tool works in two modes:
//  1. Select the area
//  2. Move the area
//
// The first one is available when no area selected or user selects the area outside the currently selected.
// The second mode is activated automatically when dragging mouse on the currently selected area.
//
// Copy/Paste operations will automatically use selected area for them.
type ToolGrab struct {
	tool

	fillStart    util.Point
	fillAreaInit util.Bounds
	fillArea     util.Bounds

	// initTiles is the selection content; prevTiles backs up covered tiles.
	initTiles []dmmap.Tile
	prevTiles map[util.Point]dmmdata.Prefabs

	startMovePoint util.Point

	// appliedShift is the selection's current offset from fillAreaInit.
	appliedShift util.Point

	dragging bool

	mode tSelectMode
}

func (ToolGrab) Name() string {
	return TNGrab
}

func (t *ToolGrab) Bounds() util.Bounds {
	return t.fillArea
}

func (t *ToolGrab) HasSelectedArea() bool {
	return t.fillStart != util.Point{}
}

func (t *ToolGrab) Reset() {
	t.fillStart = util.Point{}
	t.fillAreaInit = util.Bounds{}
	t.fillArea = util.Bounds{X1: math.MaxFloat32, Y1: math.MaxFloat32}

	t.initTiles = nil
	t.prevTiles = nil

	t.appliedShift = util.Point{}

	log.Print("grab tools reset")
}

func newGrab() *ToolGrab {
	return &ToolGrab{
		fillArea: util.Bounds{X1: math.MaxFloat32, Y1: math.MaxFloat32},
	}
}

func (t *ToolGrab) Stale() bool {
	return !t.dragging
}

func (ToolGrab) AltBehaviour() bool {
	return false
}

func (t *ToolGrab) SelectArea(tiles []util.Point) {
	if len(tiles) == 0 {
		return
	}

	t.fillStart = tiles[0]
	for _, tile := range tiles {
		t.selectArea(float64(t.fillArea.X1), float64(t.fillArea.Y1), float64(t.fillArea.X2), float64(t.fillArea.Y2), tile)
	}
	t.stopMoveArea()
}

func (t *ToolGrab) PreSelectArea(tiles []util.Point) {
	t.prevTiles = make(map[util.Point]dmmdata.Prefabs, len(tiles))
	for _, tile := range tiles {
		if ed.Dmm().HasTile(tile) {
			t.prevTiles[tile] = ed.Dmm().GetTile(tile).Instances().Prefabs().Copy()
		}
	}
}

func (t *ToolGrab) process() {
	if t.active() {
		ed.OverlayPushArea(t.fillArea, overlay.ColorToolSelectTileFill, overlay.ColorToolSelectTileBorder)
	}
}

func (t *ToolGrab) onStart(coord util.Point) {
	t.dragging = true

	switch t.mode {
	case tSelectModeSelectArea:
		t.startSelectArea(coord)
	case tSelectModeMoveArea:
		t.startMoveArea(coord)
	}
}

func (t *ToolGrab) startSelectArea(coord util.Point) {
	t.Reset()
	t.fillStart = coord
	t.onMove(coord)
}

func (t *ToolGrab) startMoveArea(coord util.Point) {
	if t.fillArea.Contains(float32(coord.X), float32(coord.Y)) {
		t.startMovePoint = coord
		// Start with no offset.
		t.appliedShift = util.Point{}
	} else {
		t.mode = tSelectModeSelectArea
		t.onStart(coord)
	}
}

func (t *ToolGrab) onMove(coord util.Point) {
	if !t.active() {
		return
	}

	switch t.mode {
	case tSelectModeSelectArea:
		x, y := float64(t.fillStart.X), float64(t.fillStart.Y)
		t.selectArea(x, y, x, y, coord)
	case tSelectModeMoveArea:
		t.moveArea(coord)
	}
}

func (t *ToolGrab) selectArea(minX, minY, maxX, maxY float64, coord util.Point) {
	t.fillArea.X1 = float32(math.Min(minX, float64(coord.X)))
	t.fillArea.Y1 = float32(math.Min(minY, float64(coord.Y)))
	t.fillArea.X2 = float32(math.Max(maxX, float64(coord.X)))
	t.fillArea.Y2 = float32(math.Max(maxY, float64(coord.Y)))
	t.fillAreaInit = t.fillArea
}

// moveArea updates only tiles entering or leaving the selection.
func (t *ToolGrab) moveArea(coord util.Point) {
	dmm := ed.Dmm()

	shift := coord.Minus(t.startMovePoint)

	// Ignore level changes during a drag.
	if shift.Z != 0 {
		return
	}

	nextArea := t.fillAreaInit.Plus(float32(shift.X), float32(shift.Y))

	if nextArea.X1 <= 0 || nextArea.Y1 <= 0 || int(nextArea.X2) > dmm.MaxX || int(nextArea.Y2) > dmm.MaxY {
		return
	}

	// Current selection area before this move.
	prevArea := t.fillAreaInit.Plus(float32(t.appliedShift.X), float32(t.appliedShift.Y))

	t.fillArea = nextArea

	if len(t.initTiles) == 0 {
		// Empty selections only update the frame.
		t.appliedShift = shift
		return
	}

	if t.prevTiles == nil {
		t.prevTiles = make(map[util.Point]dmmdata.Prefabs)
	}

	zLevel := t.initTiles[0].Coord.Z
	prevRect, nextRect := boundsRect(prevArea), boundsRect(nextArea)
	initRect := boundsRect(t.fillAreaInit)

	// Tiles leaving the selection are restored.
	leaving := rectDifference(prevRect, nextRect)

	updateCoords := make([]util.Point, 0, rectsSize(leaving)+(nextRect.x2-nextRect.x1+1)*(nextRect.y2-nextRect.y1+1))

	for _, rect := range leaving {
		for x := rect.x1; x <= rect.x2; x++ {
			for y := rect.y1; y <= rect.y2; y++ {
				point := util.Point{X: x, Y: y, Z: zLevel}
				updateCoords = append(updateCoords, point)

				if prev, ok := t.prevTiles[point]; ok {
					ed.TileReplace(point, prev)
					continue
				}
				ed.TileDelete(point)
			}
		}
	}

	// Place the selection content.
	for x := nextRect.x1; x <= nextRect.x2; x++ {
		for y := nextRect.y1; y <= nextRect.y2; y++ {
			point := util.Point{X: x, Y: y, Z: zLevel}

			cleared := false
			if _, ok := t.prevTiles[point]; !ok {
				// Back up newly covered tiles before overwriting them.
				// Selection tiles are backed up cleared.
				if initRect.contains(x, y) {
					ed.TileDelete(point)
					cleared = true
				}
				t.prevTiles[point] = dmm.GetTile(point).Instances().Prefabs().Copy()
			}

			initTile := t.initTileAt(x-shift.X, y-shift.Y)
			if initTile == nil {
				continue
			}
			if !cleared && tileAlreadyHolds(dmm.GetTile(point), initTile.Instances()) {
				// Skip tiles already holding the selection content.
				continue
			}

			updateCoords = append(updateCoords, point)
			ed.TileReplace(point, initTile.Instances().Prefabs())
		}
	}

	t.appliedShift = shift

	ed.UpdateCanvasByCoords(updateCoords)
}

func (t *ToolGrab) onStop(util.Point) {
	if !t.active() {
		return
	}

	switch t.mode {
	case tSelectModeSelectArea:
		t.stopSelectArea()
	case tSelectModeMoveArea:
		t.stopMoveArea()
		go ed.CommitChanges("Move Grabbed Area")
	}

	t.dragging = false
}

func (t *ToolGrab) stopSelectArea() {
	t.mode = tSelectModeMoveArea
	t.initTiles = collectTiles(ed.Dmm(), t.fillArea, t.fillStart.Z)
	t.prevTiles = make(map[util.Point]dmmdata.Prefabs)
	t.appliedShift = util.Point{}
}

func (t *ToolGrab) stopMoveArea() {
	t.initTiles = collectTiles(ed.Dmm(), t.fillArea, t.fillStart.Z)
	t.fillAreaInit = t.fillArea
	// Recapture the selection at its current position.
	t.appliedShift = util.Point{}
}

func (t *ToolGrab) OnDeselect() {
	t.Reset()
}

func (t *ToolGrab) active() bool {
	return !t.fillStart.Equals(0, 0, 0)
}

func collectTiles(dmm *dmmap.Dmm, area util.Bounds, zLevel int) (tiles []dmmap.Tile) {
	for x := area.X1; x <= area.X2; x++ {
		for y := area.Y1; y <= area.Y2; y++ {
			coord := util.Point{X: int(x), Y: int(y), Z: zLevel}
			tiles = append(tiles, dmm.GetTile(coord).Copy())
		}
	}
	return tiles
}

// initTileAt returns the selection tile at x, y, or nil.
func (t *ToolGrab) initTileAt(x, y int) *dmmap.Tile {
	x1, y1 := int(t.fillAreaInit.X1), int(t.fillAreaInit.Y1)
	width, height := int(t.fillAreaInit.X2)-x1+1, int(t.fillAreaInit.Y2)-y1+1

	if x < x1 || y < y1 || x >= x1+width || y >= y1+height {
		return nil
	}

	idx := (x-x1)*height + (y - y1)
	if idx < 0 || idx >= len(t.initTiles) {
		return nil
	}

	tile := &t.initTiles[idx]
	if tile.Coord.X != x || tile.Coord.Y != y {
		return nil
	}
	return tile
}

// grabRect is an inclusive rectangle of tile coordinates on one level of the map.
type grabRect struct {
	x1, y1, x2, y2 int
}

func (r grabRect) contains(x, y int) bool {
	return x >= r.x1 && x <= r.x2 && y >= r.y1 && y <= r.y2
}

// grabRects is the maximum number of disjoint rectangles a difference of two rectangles produces.
type grabRects [4]grabRect

func (r grabRect) empty() bool {
	return r.x1 > r.x2 || r.y1 > r.y2
}

func boundsRect(bounds util.Bounds) grabRect {
	return grabRect{
		x1: int(bounds.X1),
		y1: int(bounds.Y1),
		x2: int(bounds.X2),
		y2: int(bounds.Y2),
	}
}

// rectDifference returns the bands in from not covered by to.
func rectDifference(from, to grabRect) grabRects {
	return grabRects{
		{x1: from.x1, y1: from.y1, x2: min(from.x2, to.x1-1), y2: from.y2},
		{x1: max(from.x1, to.x2+1), y1: from.y1, x2: from.x2, y2: from.y2},
		{x1: max(from.x1, to.x1), y1: from.y1, x2: min(from.x2, to.x2), y2: min(from.y2, to.y1-1)},
		{x1: max(from.x1, to.x1), y1: max(from.y1, to.y2+1), x2: min(from.x2, to.x2), y2: from.y2},
	}
}

// rectsSize returns how many tiles the non-empty rectangles of the list cover.
func rectsSize(rects grabRects) int {
	size := 0
	for _, rect := range rects {
		if rect.empty() {
			continue
		}
		size += (rect.x2 - rect.x1 + 1) * (rect.y2 - rect.y1 + 1)
	}
	return size
}

// tileAlreadyHolds reports whether replacing the tile would change nothing.
// Filtering and base area/turf restoration must be accounted for.
func tileAlreadyHolds(tile *dmmap.Tile, instances dmmap.Instances) bool {
	current := tile.Instances()
	if len(current) != len(instances) {
		return false
	}

	var hasArea, hasTurf bool
	for idx, instance := range current {
		path := instance.Prefab().Path()
		if !ed.IsVisiblePath(path) {
			return false
		}
		if instance.Prefab().Id() != instances[idx].Prefab().Id() {
			return false
		}
		if dm.IsPath(path, "/area") {
			hasArea = true
		} else if dm.IsPath(path, "/turf") {
			hasTurf = true
		}
	}

	if !hasArea || !hasTurf {
		return false
	}

	for _, instance := range instances {
		if !ed.IsVisiblePath(instance.Prefab().Path()) {
			return false
		}
	}

	return true
}
