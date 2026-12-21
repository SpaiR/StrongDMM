package render

import (
	"sdmm/internal/app/render/brush"
	"sdmm/internal/app/render/bucket"
	"sdmm/internal/app/render/bucket/level/chunk"
	"sdmm/internal/app/render/bucket/level/chunk/unit"
	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/util"

	"github.com/go-gl/gl/v3.3-core/gl"
)

type Render struct {
	Camera *Camera

	bucket *bucket.Bucket

	overlay       overlay
	unitProcessor unitProcessor

	// Shared by drawing and picking for this frame.
	frameSeamOrder  bool
	frameViewBounds util.Bounds

	// meshes: baked geometry per chunk.
	meshes map[*chunk.Chunk]*brush.Mesh
	// groups: reusable storage for mesh building.
	groups *chunk.Groups
	// unitsFilterVersion: filter version the meshes were baked with.
	unitsFilterVersion uint32
	// dataVersion changes whenever the baked geometry changes, so the canvas knows that the
	// map layer has to be redrawn.
	dataVersion uint32

	// hoverUnits: last UnitsAtPoint result.
	hoverUnits []unit.Unit
	// hoverLayerUnits is a reusable storage for the candidates of a single layer the pick collects,
	// before they are put in the drawing order and appended to hoverUnits.
	hoverLayerUnits []unit.Unit
	// layerUnits is a reusable storage for the visible units of a layer which is drawn in the
	// canonical order of the whole level instead of from the baked chunk meshes.
	layerUnits []unit.Unit
	// inlineHighlights stores the highlights which are drawn inside the map's layers,
	// grouped by a unit's layer.
	inlineHighlights map[float32][]unitHighlight
	// topHighlights stores the highlights which are drawn above the whole map.
	topHighlights []unitHighlight

	// lastMapKey and lastOverlayKey describe the picture which the canvas holds.
	// A layer is redrawn only when its key changes.
	lastMapKey     mapLayerKey
	lastOverlayKey overlayLayerKey
	// layersValid shows whether the keys describe an actual picture. It is false until the
	// first frame and after the canvas textures were recreated.
	layersValid bool
}

func New() *Render {
	brush.TryInit()
	return &Render{
		Camera:           newCamera(),
		bucket:           bucket.New(),
		meshes:           make(map[*chunk.Chunk]*brush.Mesh),
		groups:           chunk.NewGroups(),
		inlineHighlights: make(map[float32][]unitHighlight),
	}
}

func (r *Render) SetUnitProcessor(processor unitProcessor) {
	r.unitProcessor = processor
}

// Order gate used by the last frame.
func (r *Render) FrameSeamOrder() bool {
	return r.frameSeamOrder
}

func (r *Render) SetOverlay(state overlay) {
	r.overlay = state
}

func (r *Render) SetActiveLevel(dmm *dmmap.Dmm, activeLevel int) {
	r.Camera.Level = activeLevel
	if r.bucket.Level(activeLevel) == nil {
		r.UpdateBucket(dmm, activeLevel)
	}
}

// SetUnitsFilterVersion rebuilds the map geometry when the paths filter changes.
// The filter is baked into the geometry
// work scales with affected chunks
func (r *Render) SetUnitsFilterVersion(version uint32) {
	if r.unitsFilterVersion == version {
		return
	}
	r.unitsFilterVersion = version

	for _, levelValue := range r.bucket.Levels {
		l := r.bucket.Level(levelValue)
		if l == nil {
			continue
		}
		for _, c := range l.Chunks {
			r.uploadChunkMesh(c)
		}
	}
}

// UpdateBucketV rebuilds affected chunks
// work scales with affected chunks
func (r *Render) UpdateBucketV(dmm *dmmap.Dmm, level int, tilesToUpdate []util.Point) {
	updatedChunks := r.bucket.UpdateLevel(dmm, level, tilesToUpdate)
	for _, c := range updatedChunks {
		r.uploadChunkMesh(c)
	}
}

// UpdateBucket will ensure that the bucket has data by the provided level.
func (r *Render) UpdateBucket(dmm *dmmap.Dmm, level int) {
	r.UpdateBucketV(dmm, level, nil)
}

// uploadChunkMesh bakes the chunk's geometry and uploads it to the GPU.
func (r *Render) uploadChunkMesh(c *chunk.Chunk) {
	c.BuildMesh(r.unitVisible, r.groups)

	mesh, ok := r.meshes[c]
	if !ok {
		mesh = brush.NewMesh()
		r.meshes[c] = mesh
	}
	mesh.Upload(c.Mesh)

	r.dataVersion++
}

// unitVisible is a visibility filter which is baked into the chunks' geometry.
func (r *Render) unitVisible(u unit.Unit) bool {
	if r.unitProcessor == nil {
		return true
	}
	return r.unitProcessor.ProcessUnit(u)
}

// Dispose frees the GPU memory owned by the renderer
func (r *Render) Dispose() {
	for c, mesh := range r.meshes {
		mesh.Dispose()
		delete(r.meshes, c)
	}
}

// DrawMap draws the map itself: every visible chunk of every drawn level, with the inline
// unit highlights which have to stay inside their own layer.
func (r *Render) DrawMap(width, height float32) {
	prepare()
	defer cleanup()

	viewBounds := r.ViewportBounds(width, height)

	brush.BeginScene(width, height, r.Camera.ShiftX, r.Camera.ShiftY, r.Camera.Scale)

	r.batchBucketUnits(width, height, viewBounds)

	brush.Draw(width, height, r.Camera.ShiftX, r.Camera.ShiftY, r.Camera.Scale)
	brush.EndScene()
}

// DrawOverlay draws everything which lives above the map: the hover tints of the tools which
// don't care about the map layering, the flick animation and the area zone borders.
//
// The overlay is drawn into its own layer and composited over the map afterwards, so it is
// blended against the map exactly once, no matter how many times a layer was redrawn.
func (r *Render) DrawOverlay(width, height float32) {
	prepareOverlay()
	defer cleanup()

	viewBounds := r.ViewportBounds(width, height)

	brush.BeginScene(width, height, r.Camera.ShiftX, r.Camera.ShiftY, r.Camera.Scale)

	r.batchTopHighlights(viewBounds)
	r.batchOverlayAreasBorders(viewBounds)
	r.batchOverlayAreas()

	brush.Draw(width, height, r.Camera.ShiftX, r.Camera.ShiftY, r.Camera.Scale)
	brush.EndScene()
}

// prepare initializes the OpenGL state which is shared by the canvas layers.
func prepare() {
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	gl.BlendEquation(gl.FUNC_ADD)
	gl.ActiveTexture(gl.TEXTURE0)
}

// prepareOverlay initializes the OpenGL state of the overlay layer.
// The layer is composited over the map with a single "over" operation, so its color is
// premultiplied by its coverage while it is drawn. That way the blending of the overlay
// content doesn't depend on the order in which the layers are drawn or composed.
func prepareOverlay() {
	gl.Enable(gl.BLEND)
	gl.BlendFuncSeparate(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ONE_MINUS_SRC_ALPHA)
	gl.BlendEquation(gl.FUNC_ADD)
	gl.ActiveTexture(gl.TEXTURE0)
}

// cleanup releases the OpenGL state which was enabled by the prepare functions.
func cleanup() {
	gl.Disable(gl.BLEND)
}

// ViewportBounds returns the world-space bounds which are visible with the provided canvas size
func (r *Render) ViewportBounds(width, height float32) util.Bounds {
	// Get transformed bounds of the map, so we can ignore out of bounds units.
	w := width / r.Camera.Scale
	h := height / r.Camera.Scale

	x1 := -r.Camera.ShiftX
	y1 := -r.Camera.ShiftY
	x2 := x1 + w
	y2 := y1 + h

	return util.Bounds{
		X1: x1,
		Y1: y1,
		X2: x2,
		Y2: y2,
	}
}
