package render

import (
	"sdmm/internal/app/render/brush"
	"sdmm/internal/app/render/bucket/level"
	"sdmm/internal/app/render/bucket/level/chunk/unit"
	"sdmm/internal/util"
)

var (
	MultiZRendering = true

	multiZShadow = util.MakeColor(0, 0, 0, .35)
)

type unitProcessor interface {
	ProcessUnit(unit.Unit) (visible bool)
}

// batchBucketUnits draws every visible level. Chunk geometry is baked, so a frame is just buffer binds and draw calls
// nothing is cached between frames
func (r *Render) batchBucketUnits(width, height float32, viewBounds util.Bounds) {

	if MultiZRendering && r.Camera.Level > 1 {
		for level := 1; level < r.Camera.Level; level++ {
			r.drawLevelMeshes(level, viewBounds, false, width, height)
		}

		// Level shadow: above the lower levels, below the current; flush right after.
		brush.RectFilled(viewBounds.X1, viewBounds.Y1, viewBounds.X2, viewBounds.Y2, multiZShadow)
		r.flushBatching(width, height)
	}

	r.drawLevelMeshes(r.Camera.Level, viewBounds, true, width, height)
}

// Seam overlaps use canonical order at native zoom and closer.
func (r *Render) drawLevelMeshes(level int, viewBounds util.Bounds, withHighlights bool, width, height float32) {
	visibleLevel := r.bucket.Level(level)
	if visibleLevel == nil {
		return
	}

	for _, layer := range visibleLevel.Layers {
		switch {
		case r.layerOrdered(visibleLevel, layer, viewBounds):
			r.batchLayerUnitsOrdered(visibleLevel, layer, viewBounds, withHighlights)

			// Flush before the next layer.
			r.flushBatching(width, height)
		case withHighlights && r.layerHasHighlight(layer):
			// Keep each tint with its sprite.
			r.batchLayerUnits(visibleLevel, layer, viewBounds)
			r.flushBatching(width, height)
		default:
			r.drawLayerMeshes(visibleLevel, layer, viewBounds)
		}
	}

	// Keep the VAO clean in case the last batch is empty and Draw returns early.
	brush.UnbindMesh()
}

// drawLayerMeshes draws the baked geometry of a layer, chunk by chunk. This is the mesh path, which
// is what a layer without a cross-chunk overlap is drawn from.
func (r *Render) drawLayerMeshes(l *level.Level, layer float32, viewBounds util.Bounds) {
	// Iterate through chunks with units on the rendered layer.
	for _, chunk := range l.ChunksByLayers[layer] {
		// Out of bounds = skip.
		if !chunk.CullBounds.ContainsV(viewBounds) {
			continue
		}

		mesh := r.meshes[chunk]
		if mesh == nil || !mesh.Bind() {
			continue
		}

		for _, run := range chunk.Mesh.LayerRuns[layer] {
			mesh.DrawRun(run)
		}
	}
}

// Draw sorted only when the frame allows it and the layer crosses a seam.
func (r *Render) layerOrdered(l *level.Level, layer float32, area util.Bounds) bool {
	return r.frameSeamOrder && l.LayerNeedsLevelOrder(layer, area)
}

func (r *Render) batchLayerUnitsOrdered(l *level.Level, layer float32, viewBounds util.Bounds, withHighlights bool) {
	r.layerUnits = l.VisibleUnitsOrdered(layer, viewBounds, r.layerUnits)

	for _, u := range r.layerUnits {
		if !r.unitVisible(u) {
			continue
		}

		r.batchUnit(u)
		if withHighlights {
			r.batchUnitHighlight(u)
		}
	}
}

// Draw highlighted layers unit by unit.
func (r *Render) batchLayerUnits(l *level.Level, layer float32, viewBounds util.Bounds) {
	for _, chunk := range l.ChunksByLayers[layer] {
		if !chunk.CullBounds.ContainsV(viewBounds) {
			continue
		}

		for _, u := range chunk.UnitsByLayers[layer] {
			if !r.unitVisible(u) {
				continue
			}

			r.batchUnit(u)
			r.batchUnitHighlight(u)
		}
	}
}

func (r *Render) layerHasHighlight(layer float32) bool {
	return len(r.inlineHighlights[layer]) != 0
}

func (r *Render) batchUnit(u unit.Unit) {
	bounds := u.ViewBounds()
	sprite := u.Sprite()
	brush.RectTexturedV(
		bounds.X1, bounds.Y1, bounds.X2, bounds.Y2,
		u.R(), u.G(), u.B(), u.A(),
		sprite.Texture(),
		sprite.U1, sprite.V1, sprite.U2, sprite.V2,
	)
}

// Tint goes right after its sprite.
func (r *Render) batchUnitHighlight(u unit.Unit) {
	for _, h := range r.inlineHighlights[u.Layer()] {
		if h.unit.Instance().Id() != u.Instance().Id() {
			continue
		}

		bounds := u.ViewBounds()
		red, green, blue, alpha := h.color.RGBA()
		sprite := u.Sprite()
		brush.RectTexturedV(
			bounds.X1, bounds.Y1, bounds.X2, bounds.Y2,
			red, green, blue, alpha,
			sprite.Texture(),
			sprite.U1, sprite.V1, sprite.U2, sprite.V2,
		)
	}
}

// flushBatching draws batched immediate geometry. Used to slot immediate draws between baked ones.
func (r *Render) flushBatching(width, height float32) {
	brush.Draw(width, height, r.Camera.ShiftX, r.Camera.ShiftY, r.Camera.Scale)
}
