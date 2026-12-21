// Package geometry: shared vertex layout for immediate batching and baked meshes;
// both emit identical bytes, so one shader serves both.
package geometry

const (
	// VertexFloats: floats per vertex (pos 2, color 4, uv 2).
	VertexFloats = 8
	QuadVertices = 4
	QuadIndices  = 6
)

// AppendQuad: append one textured quad; indices derive from len(vertices), so they can't desync.
func AppendQuad(
	vertices []float32,
	indices []uint32,
	x1, y1, x2, y2, r, g, b, a float32,
	u1, v1, u2, v2 float32,
) ([]float32, []uint32) {
	first := uint32(len(vertices) / VertexFloats)

	vertices = append(vertices,
		x1, y1, r, g, b, a, u1, v2, // bottom-left
		x2, y1, r, g, b, a, u2, v2, // bottom-right
		x1, y2, r, g, b, a, u1, v1, // top-left
		x2, y2, r, g, b, a, u2, v1, // top-right
	)
	indices = append(indices,
		first+0, first+1, first+2, // bottom-left triangle
		first+1, first+3, first+2, // top-right triangle
	)

	return vertices, indices
}

// Run is a contiguous range of indices which share the same texture.
type Run struct {
	Texture    uint32
	FirstIndex int
	IndexCount int32
}

// ChunkMesh: static world-space geometry of one chunk. Pan/zoom happen in the shader,
// so the mesh only changes when the chunk's data changes.
type ChunkMesh struct {
	Vertices []float32
	Indices  []uint32

	// Layer order, then emission order.
	Runs []Run
	// LayerRuns: layer -> its runs.
	LayerRuns map[float32][]Run
}

// Reset: clear the data, keep the allocated memory for the next build.
func (m *ChunkMesh) Reset() {
	m.Vertices = m.Vertices[:0]
	m.Indices = m.Indices[:0]
	m.Runs = m.Runs[:0]

	if m.LayerRuns == nil {
		m.LayerRuns = make(map[float32][]Run)
		return
	}
	for layer := range m.LayerRuns {
		m.LayerRuns[layer] = m.LayerRuns[layer][:0]
	}
}
