package tools

import (
	"sdmm/internal/app/prefs"
	"sdmm/internal/imguiext"

	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/dmapi/dmmap/dmmdata"
	"sdmm/internal/dmapi/dmmap/dmmdata/dmmprefab"
	"sdmm/internal/dmapi/dmmap/dmminstance"
	"sdmm/internal/util"

	"github.com/rs/zerolog/log"
)

const (
	TNAdd     = "Add"
	TNFill    = "Fill"
	TNGrab    = "Grab"
	TNMove    = "Move"
	TNPick    = "Pick"
	TNDelete  = "Delete"
	TNReplace = "Replace"
)

// ProcessFrame runs the tools with this frame's input.
func ProcessFrame() {
	process(imguiext.IsAltDown()) // Enable tools alt-behaviour when Alt button is down.
}

type canvasControl interface {
	Dragging() bool
}

type canvasState interface {
	HoverOutOfBounds() bool
	HoveredTile() util.Point
	LastHoveredTile() util.Point
}

type editor interface {
	Dmm() *dmmap.Dmm

	CommitChanges(commitMsg string)

	UpdateCanvasByCoords([]util.Point)
	UpdateCanvasByTiles([]dmmap.Tile)

	SelectedPrefab() (*dmmprefab.Prefab, bool)

	OverlayPushTile(coord util.Point, colFill, colBorder util.Color)
	OverlayPushArea(area util.Bounds, colFill, colBorder util.Color)

	InstanceSelect(i *dmminstance.Instance)
	InstanceDelete(i *dmminstance.Instance)

	TileReplace(coord util.Point, prefabs dmmdata.Prefabs)

	TileDeleteSelected()
	TileDelete(util.Point)
	HoveredInstance() *dmminstance.Instance
	ZoomLevel() float32
	Prefs() prefs.Prefs

	// IsVisiblePath reports whether the paths filter of the application shows the provided path.
	// The grab tool asks it to decide that a replace would be a no-op, which is what lets a move
	// skip the tiles which already hold the content of the selection. See tileAlreadyHolds in
	// grab.go.
	IsVisiblePath(path string) bool
}

var (
	cc canvasControl
	cs canvasState
	ed editor

	active   bool
	oldCoord util.Point

	tools = map[string]Tool{
		TNAdd:     newAdd(),
		TNFill:    newFill(),
		TNGrab:    newGrab(),
		TNMove:    newMove(),
		TNPick:    newPick(),
		TNDelete:  newDelete(),
		TNReplace: newReplace(),
	}

	selectedToolName = TNAdd

	startedTool Tool
)

func SetSelected(toolName string) Tool {
	if selectedToolName != toolName {
		log.Print("selecting:", toolName)
		tools[selectedToolName].OnDeselect()
		selectedToolName = toolName
	}
	return Selected()
}

func IsSelected(toolName string) bool {
	return selectedToolName == toolName
}

func SetEditor(editor editor) {
	ed = editor
}

func SetCanvasControl(canvasControl canvasControl) {
	cc = canvasControl
}

func SetCanvasState(canvasState canvasState) {
	cs = canvasState
}

func Selected() Tool {
	return tools[selectedToolName]
}

func Tools() map[string]Tool {
	return tools
}

func process(altBehaviour bool) {
	if active && startedTool != Selected() {
		startedTool.onStop(oldCoord)
	}

	Selected().process()
	Selected().setAltBehaviour(altBehaviour)
	processSelectedToolMove()
	processSelectedToolStart()
	processSelectedToolsStop()
}

// CancelActiveTool finishes the active tool and resets it, like a mouse release.
func CancelActiveTool() {
	if !active {
		return
	}

	startedTool.onStop(oldCoord)

	active = false
	startedTool = nil
	oldCoord = util.Point{}
}

func SelectedTiles() []util.Point {
	if selectTool, ok := Selected().(*ToolGrab); ok {
		if len(selectTool.initTiles) > 0 {
			tiles := make([]util.Point, 0, len(selectTool.initTiles))
			for _, tile := range selectTool.initTiles {
				tiles = append(tiles, tile.Coord)
			}
			return tiles
		}
	}
	return []util.Point{cs.LastHoveredTile()}
}

func processSelectedToolStart() {
	if cs == nil || cc == nil || cs.HoverOutOfBounds() && !Selected().IgnoreBounds() {
		return
	}
	if cc.Dragging() && !active {
		startedTool = Selected()
		Selected().onStart(cs.HoveredTile())
		active = true
	}
}

func processSelectedToolMove() {
	if cs == nil || cs.HoverOutOfBounds() && !Selected().IgnoreBounds() {
		return
	}
	coord := cs.HoveredTile()
	if coord != oldCoord && active {
		Selected().onMove(coord)
	}
	oldCoord = coord
}

func processSelectedToolsStop() {
	if cc != nil && !cc.Dragging() && active {
		Selected().onStop(oldCoord)
		active = false
	}
}
