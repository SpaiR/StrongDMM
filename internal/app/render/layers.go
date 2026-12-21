package render

// The canvas is composed of two layers which are drawn independently of each other:
//
//   - the map layer, which holds the map itself plus the highlights which have to stay inside
//     their own layer (the move tool needs those to tint a unit which stands between the other
//     sprites of its layer);
//   - the overlay layer, which holds everything which is stacked above the whole map: hover
//     tints of the other tools, the flick animation, tile overlays and area borders.

// layerCamera describes everything which moves the picture without changing its content.
type layerCamera struct {
	scale  float32
	shiftX float32
	shiftY float32
	width  float32
	height float32
	level  int
	multiZ bool
}

type mapLayerKey struct {
	layerCamera
	dataVersion  uint32
	hoverVersion uint32
	seamOrder    bool
}

type overlayLayerKey struct {
	layerCamera
	version uint32
}

// called when the canvas textures are (re)created, since their content is undefined then.
func (r *Render) InvalidateLayers() {
	r.layersValid = false
}

// PrepareLayers resolves the overlay content of the frame and reports which layers have to be
// redrawn. It has to be called once per frame, before the layers are drawn.
func (r *Render) PrepareLayers(width, height float32) (mapDirty, overlayDirty bool) {
	// Highlights are a part of both layers, so they are resolved no matter what.
	r.resolveUnitHighlights()

	camera := layerCamera{
		scale:  r.Camera.Scale,
		shiftX: r.Camera.ShiftX,
		shiftY: r.Camera.ShiftY,
		width:  width,
		height: height,
		level:  r.Camera.Level,
		multiZ: MultiZRendering,
	}

	// Keep drawing and picking on the same order and viewport.
	r.frameSeamOrder = r.seamLevelOrder()
	r.frameViewBounds = r.ViewportBounds(width, height)

	mapKey := mapLayerKey{
		layerCamera: camera,
		dataVersion: r.dataVersion,
		seamOrder:   r.frameSeamOrder,
	}
	overlayKey := overlayLayerKey{layerCamera: camera}
	if r.overlay != nil {
		mapKey.hoverVersion = r.overlay.HoverVersion()
		overlayKey.version = r.overlay.Version()
	}

	if !r.layersValid {
		// The content of fresh textures is undefined, so both layers have to be drawn.
		r.layersValid = true
		mapDirty, overlayDirty = true, true
	} else {
		mapDirty = mapKey != r.lastMapKey
		overlayDirty = overlayKey != r.lastOverlayKey
	}

	r.lastMapKey, r.lastOverlayKey = mapKey, overlayKey
	return mapDirty, overlayDirty
}

func (r *Render) FinishFrame() {
	if r.overlay != nil {
		r.overlay.FlushTransient()
	}
}
