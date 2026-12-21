package brush

import (
	"sdmm/internal/app/render/geometry"
	"sdmm/internal/platform"
	"unsafe"

	"github.com/go-gl/gl/v3.3-core/gl"
)

const uint32Size = 4

// one per chunk and upload changed chunks again
type Mesh struct {
	vao, vbo, ebo uint32

	indices int

	// Capacities of the buffers in bytes, as reserved by the last gl.BufferData.
	// Every upload which fits into them only overwrites the data with gl.BufferSubData,
	// so an edit reuses the storage the chunk already owns instead of reallocating it.
	vboCap, eboCap int
}

func NewMesh() *Mesh {
	return &Mesh{}
}

// Upload replaces the mesh's GPU data with the provided one.
// The storage of the buffers is reused: while the new data fits into the already
// allocated capacity a single gl.BufferSubData overwrites it. When it doesn't fit,
// the buffer is orphaned first, which means gl.BufferData with a nil data pointer
// reserves a fresh storage, so the driver doesn't have to wait for the draws which
// still read the previous one. The new storage is then filled with gl.BufferSubData.
func (m *Mesh) Upload(mesh geometry.ChunkMesh) {
	if len(mesh.Indices) == 0 {
		//buffers are created lazily a fully-filtered chunk owns no GPU memory.
		m.indices = 0
		return
	}

	m.createBuffers()

	verticesSize := len(mesh.Vertices) * platform.FloatSize
	indicesSize := len(mesh.Indices) * uint32Size

	gl.BindVertexArray(m.vao)

	gl.BindBuffer(gl.ARRAY_BUFFER, m.vbo)
	if verticesSize <= m.vboCap {
		gl.BufferSubData(gl.ARRAY_BUFFER, 0, verticesSize, gl.Ptr(mesh.Vertices))
	} else {
		m.vboCap = uploadOrphan(gl.ARRAY_BUFFER, verticesSize, gl.Ptr(mesh.Vertices))
	}

	// *EBO binding is part of VAO state, so bind EBO while the VAO is bound*
	gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, m.ebo)
	if indicesSize <= m.eboCap {
		gl.BufferSubData(gl.ELEMENT_ARRAY_BUFFER, 0, indicesSize, gl.Ptr(mesh.Indices))
	} else {
		m.eboCap = uploadOrphan(gl.ELEMENT_ARRAY_BUFFER, indicesSize, gl.Ptr(mesh.Indices))
	}

	gl.BindVertexArray(0)
	gl.BindBuffer(gl.ARRAY_BUFFER, 0)
	gl.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, 0)

	m.indices = len(mesh.Indices)
}

// uploadOrphan reserves a new storage of the provided size for the currently bound
// buffer, fills it with the data and returns the reserved capacity in bytes.
// The previous storage is orphaned instead of being resized, so the driver is free
// to hand out a new block while the pending draws keep using the old one.
func uploadOrphan(target uint32, size int, data unsafe.Pointer) int {
	gl.BufferData(target, size, nil, gl.STATIC_DRAW)
	gl.BufferSubData(target, 0, size, data)
	return size
}

// Bind makes the mesh ready to be drawn by the DrawRun calls.
func (m *Mesh) Bind() bool {
	if m.vao == 0 || m.indices == 0 {
		return false
	}
	gl.BindVertexArray(m.vao)
	gl.Uniform1i(uniformLocationHasTexture, 1)
	return true
}

// single texture run of the mesh.
func (m *Mesh) DrawRun(run geometry.Run) {
	if run.IndexCount == 0 {
		return
	}
	if run.Texture == 0 {
		// A run without a texture is drawn by its color only in the same way
		// the immediate batching draws it.
		gl.Uniform1i(uniformLocationHasTexture, 0)
		gl.DrawElementsWithOffset(gl.TRIANGLES, run.IndexCount, gl.UNSIGNED_INT, uintptr(run.FirstIndex)*uint32Size)
		gl.Uniform1i(uniformLocationHasTexture, 1)
		return
	}
	gl.BindTexture(gl.TEXTURE_2D, run.Texture)
	gl.DrawElementsWithOffset(gl.TRIANGLES, run.IndexCount, gl.UNSIGNED_INT, uintptr(run.FirstIndex)*uint32Size)
}

// unbinds the currently bound mesh, if any.
func UnbindMesh() {
	gl.BindVertexArray(0)
}

// Dispose frees the GPU memory owned by the mesh.
func (m *Mesh) Dispose() {
	if m.vao != 0 {
		gl.DeleteVertexArrays(1, &m.vao)
		m.vao = 0
	}
	if m.vbo != 0 {
		gl.DeleteBuffers(1, &m.vbo)
		m.vbo = 0
	}
	if m.ebo != 0 {
		gl.DeleteBuffers(1, &m.ebo)
		m.ebo = 0
	}
	m.indices = 0
	m.vboCap = 0
	m.eboCap = 0
}

func (m *Mesh) createBuffers() {
	if m.vao != 0 {
		return
	}

	gl.GenVertexArrays(1, &m.vao)
	gl.GenBuffers(1, &m.vbo)
	gl.GenBuffers(1, &m.ebo)

	gl.BindVertexArray(m.vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, m.vbo)
	bindVertexAttributes()
	gl.BindVertexArray(0)
}
