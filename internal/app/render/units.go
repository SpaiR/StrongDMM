package render

import (
	"slices"
	"sort"

	"sdmm/internal/app/render/brush"
	"sdmm/internal/app/render/bucket/level/chunk/unit"
	"sdmm/internal/dmapi/dmmap/dmminstance"
	"sdmm/internal/util"
)

// unitHighlight is a unit which has to be drawn once again with the provided tint color.
type unitHighlight struct {
	unit  unit.Unit
	color util.Color
}

// PickUnitAt: topmost visible instance under a world point (or nil).
// Skips path-filtered units; last match wins, like the old immediate renderer.
func (r *Render) PickUnitAt(level int, x, y float32) *dmminstance.Instance {
	var hovered *dmminstance.Instance
	for _, u := range r.unitsAtPoint(level, x, y) {
		if spriteAlphaAt(u, x, y) {
			hovered = u.Instance()
		}
	}
	return hovered
}

// unitsAtPoint returns the units of the drawn levels which can be seen under the provided
// world-space point, in the drawing order: bottom layer first, top layer last.
func (r *Render) unitsAtPoint(level int, x, y float32) []unit.Unit {
	r.hoverUnits = r.hoverUnits[:0]

	if MultiZRendering && r.Camera.Level > 1 {
		for drawnLevel := 1; drawnLevel < r.Camera.Level; drawnLevel++ {
			r.appendUnitsAtPoint(drawnLevel, x, y)
		}
		r.appendUnitsAtPoint(r.Camera.Level, x, y)
	} else {
		r.appendUnitsAtPoint(level, x, y)
	}

	return r.hoverUnits
}

func (r *Render) appendUnitsAtPoint(level int, x, y float32) {
	l := r.bucket.Level(level)
	if l == nil {
		return
	}

	for _, layer := range l.Layers {
		r.hoverLayerUnits = r.hoverLayerUnits[:0]

		for _, c := range l.ChunksByLayers[layer] {
			// A sprite can overhang its chunk, so the chunk's cull bounds are used here
			// and not the chunk's tile bounds. A unit under the cursor is always drawn,
			// so the cull bounds give exactly the same candidate set as a scan of the level.
			if !c.CullBounds.Contains(x, y) {
				continue
			}

			for _, u := range c.UnitsByLayers[layer] {
				if !u.ViewBounds().Contains(x, y) {
					continue
				}
				if !r.unitVisible(u) {
					continue
				}
				r.hoverLayerUnits = append(r.hoverLayerUnits, u)
			}
		}

		// Match the draw loop's order and viewport.
		if len(r.hoverLayerUnits) > 1 && r.layerOrdered(l, layer, r.frameViewBounds) {
			slices.SortStableFunc(r.hoverLayerUnits, unit.Compare)
		}

		r.hoverUnits = append(r.hoverUnits, r.hoverLayerUnits...)
	}
}

// resolveUnitHighlights maps the pushed unit highlights to the units of the active level.
// A highlight whose unit is not a part of the visible geometry is dropped, since such
// a unit is not drawn and so can't be highlighted.
func (r *Render) resolveUnitHighlights() {
	for layer := range r.inlineHighlights {
		r.inlineHighlights[layer] = r.inlineHighlights[layer][:0]
	}
	r.topHighlights = r.topHighlights[:0]

	if r.overlay == nil {
		return
	}

	for _, highlight := range r.overlay.Units() {
		u, ok := r.unitOfInstance(r.Camera.Level, highlight.Coord(), highlight.Id())
		if !ok {
			continue
		}
		target := unitHighlight{unit: u, color: highlight.Color()}
		if highlight.TopLayer() {
			r.topHighlights = append(r.topHighlights, target)
		} else {
			r.inlineHighlights[u.Layer()] = append(r.inlineHighlights[u.Layer()], target)
		}
	}

	// Highlights of a layer are sorted to keep the picture stable between the frames
	// where two of them overlap.
	sortHighlights(r.topHighlights)
	for layer := range r.inlineHighlights {
		sortHighlights(r.inlineHighlights[layer])
	}
}

func sortHighlights(highlights []unitHighlight) {
	if len(highlights) < 2 {
		return
	}
	sort.SliceStable(highlights, func(i, j int) bool {
		first, second := highlights[i].unit.ViewBounds(), highlights[j].unit.ViewBounds()
		if first.X1 != second.X1 {
			return first.X1 < second.X1
		}
		return first.Y1 < second.Y1
	})
}

// batchTopHighlights emits the tinted quads of the highlights which belong to the overlay
// layer, so they are drawn above the whole map.
func (r *Render) batchTopHighlights(viewBounds util.Bounds) {
	for _, h := range r.topHighlights {
		bounds := h.unit.ViewBounds()
		// Out of bounds = skip, the same way the map units are culled.
		if !bounds.ContainsV(viewBounds) {
			continue
		}

		red, green, blue, alpha := h.color.RGBA()
		sprite := h.unit.Sprite()
		brush.RectTexturedV(
			bounds.X1, bounds.Y1, bounds.X2, bounds.Y2,
			red, green, blue, alpha,
			sprite.Texture(),
			sprite.U1, sprite.V1, sprite.U2, sprite.V2,
		)
	}
}

// unitOfInstance returns the unit of the instance with the provided id which stands on the
// provided tile. Only the chunk of that tile is scanned, so the lookup doesn't depend on
// the size of the level.
func (r *Render) unitOfInstance(level int, coord util.Point, id uint64) (unit.Unit, bool) {
	l := r.bucket.Level(level)
	if l == nil {
		return unit.Unit{}, false
	}

	c := l.ChunkAt(coord)
	if c == nil {
		return unit.Unit{}, false
	}

	for _, units := range c.UnitsByLayers {
		for _, u := range units {
			if u.Instance().Id() != id {
				continue
			}
			if !r.unitVisible(u) {
				continue
			}
			return u, true
		}
	}

	return unit.Unit{}, false
}

// spriteAlphaAt returns true if the unit's sprite has a non-transparent pixel under the point.
func spriteAlphaAt(u unit.Unit, x, y float32) bool {
	bounds := u.ViewBounds()
	if !bounds.Contains(x, y) {
		return false
	}

	xOffset := int(x-bounds.X1) + u.Sprite().X1
	yOffset := u.Sprite().IconHeight() - 1 - int(y-bounds.Y1) + u.Sprite().Y1
	_, _, _, a := u.Sprite().Image().At(xOffset, yOffset).RGBA()

	return a != 0
}
