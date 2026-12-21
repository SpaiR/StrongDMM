package pmap

import (
	"sdmm/internal/app/ui/cpwsarea/wsmap/pmap/canvas"
	"sdmm/internal/app/ui/cpwsarea/wsmap/pmap/overlay"
	"sdmm/internal/app/ui/cpwsarea/wsmap/tools"
	"sdmm/internal/dmapi/dm"
	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/util"

	"github.com/SpaiR/imgui-go"
)

const flickDurationSec = .5

// processCanvasOverlay replaces the persistent content of the canvas overlay.
// The canvas skips the redraw of a layer whose content didn't change, so the content is only
// pushed when its sources have actually changed
func (p *PaneMap) processCanvasOverlay() {
	p.processCanvasOverlayTools()
	p.processCanvasOverlayFlick()
	p.processCanvasOverlayAreasZones()
}

// overlayToolKey describes the hover content of the selected tool.
// Moving the mouse inside a single tile, or holding it still, doesn't change the key,
// so such a frame costs no redraw.
type overlayToolKey struct {
	tool          string
	instance      uint64
	instanceColor util.Color
	tileValid     bool
	tileBounds    util.Bounds
	tileFill      util.Color
	tileBorder    util.Color
}

func (p *PaneMap) processCanvasOverlayTools() {
	var (
		colInstance   util.Color
		colTileFill   util.Color
		colTileBorder util.Color

		toolName = tools.Selected().Name()
	)

	// Not every tool shows an overlay, and the ones which do only show it in some states
	// (the fill and grab tools show their area while dragging, the move tool tints the instance
	// which is being moved instead of the hovered one). When the tool shows nothing the overlay
	// content is empty, which clears whatever the tool showed before.
	if tools.Selected().Stale() {
		switch toolName {
		case tools.TNAdd:
			colTileFill = overlay.ColorToolAddTileFill
			if !tools.Selected().AltBehaviour() {
				colTileBorder = overlay.ColorToolAddTileBorder
			} else {
				colTileBorder = overlay.ColorToolAddAltTileBorder
			}
		case tools.TNFill:
			if !tools.Selected().AltBehaviour() {
				colTileFill = overlay.ColorToolFillTileFill
			} else {
				colTileFill = overlay.ColorToolFillAltTileFill
			}
		case tools.TNGrab:
			colTileBorder = overlay.ColorToolSelectTileBorder
		case tools.TNPick:
			colInstance = overlay.ColorToolPickInstance
		case tools.TNMove:
			colInstance = overlay.ColorToolPickInstance
		case tools.TNDelete:
			if !tools.Selected().AltBehaviour() {
				colInstance = overlay.ColorToolDeleteInstance
			} else {
				colTileFill = overlay.ColorToolDeleteAltTileFill
				colTileBorder = overlay.ColorToolDeleteAltTileBorder
			}
		case tools.TNReplace:
			colInstance = overlay.ColorToolReplaceInstance
		}
	}

	key := overlayToolKey{tool: toolName}

	if colInstance != overlay.ColorEmpty {
		if instance := p.canvasState.HoveredInstance(); instance != nil {
			key.instance = instance.Id()
			key.instanceColor = colInstance
		}
	}

	if !p.canvasState.HoverOutOfBounds() {
		key.tileValid = true
		key.tileBounds = p.canvasState.HoveredTileBounds()
		key.tileFill = colTileFill
		key.tileBorder = colTileBorder
	}

	if key == p.lastOverlayTool {
		return
	}
	p.lastOverlayTool = key

	var (
		units = p.overlayUnits[:0]
		areas = p.overlayAreas[:0]
	)

	// Keep tints with their sprites.
	if instance := p.canvasState.HoveredInstance(); key.instance != 0 && instance != nil {
		units = append(units, canvas.HighlightUnit{
			Id_:    instance.Id(),
			Coord_: instance.Coord(),
			Color_: key.instanceColor,
		})
	}

	if key.tileValid {
		areas = append(areas, canvas.OverlayArea{
			Bounds_:      key.tileBounds,
			FillColor_:   key.tileFill,
			BorderColor_: key.tileBorder,
		})
	}

	p.overlayUnits, p.overlayAreas = units, areas
	p.canvasOverlay.SetHover(units, areas)
}

// processCanvasOverlayFlick animates the content which was changed by the last edit:
// a fading tint on the affected tiles and instances. Unlike the tool hover it is stacked above
// the whole map, since the animation is a feedback of the edit and not a part of the map.
func (p *PaneMap) processCanvasOverlayFlick() {
	var (
		units = p.overlayUnits[:0]
		areas = p.overlayAreas[:0]
	)

	flickAreas := p.editor.FlickAreas()
	aliveAreas := flickAreas[:0]
	for _, a := range flickAreas {
		delta := imgui.Time() - a.Time
		if delta >= flickDurationSec {
			continue
		}
		aliveAreas = append(aliveAreas, a)
		areas = append(areas, canvas.OverlayArea{
			Bounds_:    a.Area,
			FillColor_: flickColor(overlay.ColorFlickTileFill, delta),
		})
	}
	p.editor.SetFlickAreas(aliveAreas)

	flickInstances := p.editor.FlickInstance()
	aliveInstances := flickInstances[:0]
	for _, i := range flickInstances {
		delta := imgui.Time() - i.Time
		if delta >= flickDurationSec {
			continue
		}
		aliveInstances = append(aliveInstances, i)
		units = append(units, canvas.HighlightUnit{
			Id_:       i.Instance.Id(),
			Coord_:    i.Instance.Coord(),
			Color_:    flickColor(overlay.ColorFlickInstance, delta),
			TopLayer_: true,
		})
	}
	p.editor.SetFlickInstance(aliveInstances)

	p.overlayUnits, p.overlayAreas = units, areas

	if len(units) != 0 || len(areas) != 0 {
		// The color of a flick fades on every frame, so the content is replaced as a whole.
		p.canvasOverlay.SetFlick(units, areas)
		p.flicksActive = true
	} else if p.flicksActive {
		p.flicksActive = false
		p.canvasOverlay.SetFlick(nil, nil)
	}
}

// overlayBordersKey describes the area zone borders of the frame.
// Big maps have tens of thousands of zone borders, so they are rebuilt only when the zones or
// the level have changed. Off-screen borders are culled by the renderer when the layer is drawn.
type overlayBordersKey struct {
	enabled bool
	level   int
	zones   uint32
}

func (p *PaneMap) processCanvasOverlayAreasZones() {
	key := overlayBordersKey{enabled: AreaBordersRendering, level: p.activeLevel}
	if key.enabled {
		key.zones = p.editor.AreasZonesVersion()
	}

	if key == p.lastOverlayBorders {
		return
	}
	p.lastOverlayBorders = key

	if !key.enabled {
		p.canvasOverlay.SetBorders(nil)
		return
	}

	var (
		borders  = p.overlayBorders[:0]
		iconSize = float32(dmmap.WorldIconSize)
	)

	for _, areaZone := range p.editor.AreasZones() {
		for _, areaBorder := range areaZone.Borders {
			// Ignore area zones on other z-levels
			if areaBorder.Coord.Z != p.activeLevel {
				continue
			}

			x := float32(areaBorder.Coord.X-1) * iconSize
			y := float32(areaBorder.Coord.Y-1) * iconSize

			var segments []util.Bounds

			if areaBorder.Dirs&dm.DirNorth != 0 {
				segments = append(segments, util.Bounds{X1: x, Y1: y + iconSize, X2: x + iconSize, Y2: y + iconSize})
			}
			if areaBorder.Dirs&dm.DirEast != 0 {
				segments = append(segments, util.Bounds{X1: x + iconSize, Y1: y, X2: x + iconSize, Y2: y + iconSize})
			}
			if areaBorder.Dirs&dm.DirSouth != 0 {
				segments = append(segments, util.Bounds{X1: x, Y1: y, X2: x + iconSize, Y2: y})
			}
			if areaBorder.Dirs&dm.DirWest != 0 {
				segments = append(segments, util.Bounds{X1: x, Y1: y, X2: x, Y2: y + iconSize})
			}

			borders = append(borders, canvas.OverlayAreaBorder{
				Borders_: segments,
				Color_:   overlay.ColorAreaBorder,
			})
		}
	}

	p.overlayBorders = borders
	p.canvasOverlay.SetBorders(borders)
}

func (p *PaneMap) PushAreaHover(bounds util.Bounds, fillColor, borderColor util.Color) {
	p.canvasOverlay.PushArea(canvas.OverlayArea{
		Bounds_:      bounds,
		FillColor_:   fillColor,
		BorderColor_: borderColor,
	})
}

func flickColor(col util.Color, delta float64) util.Color {
	return util.MakeColor(
		col.R(),
		col.G(),
		col.B(),
		col.A()-float32(delta/flickDurationSec),
	)
}
