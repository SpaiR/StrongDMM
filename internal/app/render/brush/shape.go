package brush

import (
	"sdmm/internal/app/render/geometry"
	"sdmm/internal/dmapi/dmicon"
	"sdmm/internal/util"
)

const (
	lineIndicesLen = 2
)

func RectTextured(x1, y1, x2, y2 float32, col util.Color, texture uint32, u1, v1, u2, v2 float32) {
	RectTexturedV(x1, y1, x2, y2, col.R(), col.G(), col.B(), col.A(), texture, u1, v1, u2, v2)
}

func RectTexturedV(x1, y1, x2, y2, r, g, b, a float32, texture uint32, u1, v1, u2, v2 float32) {
	if batching.mode != mtRect || batching.texture != texture {
		batching.flush()
	}

	batching.texture = texture
	batching.mode = mtRect

	batching.data, batching.indices = geometry.AppendQuad(
		batching.data, batching.indices,
		x1, y1, x2, y2, r, g, b, a, u1, v1, u2, v2,
	)
	batching.len += geometry.QuadIndices
}

func RectFilled(x1, y1, x2, y2 float32, col util.Color) {
	RectFilledV(x1, y1, x2, y2, col.R(), col.G(), col.B(), col.A())
}

func RectFilledV(x1, y1, x2, y2, r, g, b, a float32) {
	s := dmicon.WhiteRect()
	RectTexturedV(x1, y1, x2, y2, r, g, b, a, s.Texture(), s.U1, s.V1, s.U2, s.V2)
}

func Rect(x1, y1, x2, y2 float32, col util.Color) {
	RectV(x1, y1, x2, y2, col.R(), col.G(), col.B(), col.A())
}

func RectV(x1, y1, x2, y2, r, g, b, a float32) {
	LineV(x1, y1, x2, y1, r, g, b, a)
	LineV(x2, y1, x2, y2, r, g, b, a)
	LineV(x2, y2, x1, y2, r, g, b, a)
	LineV(x1, y2, x1, y1, r, g, b, a)
}

func Line(x1, y1, x2, y2 float32, col util.Color) {
	LineV(x1, y1, x2, y2, col.R(), col.G(), col.B(), col.A())
}

func LineV(x1, y1, x2, y2, r, g, b, a float32) {
	if batching.mode != mtLine {
		batching.flush()
	}

	batching.mode = mtLine

	first := uint32(len(batching.data) / geometry.VertexFloats)

	batching.data = append(batching.data,
		x1, y1, r, g, b, a, 0, 0,
		x2, y2, r, g, b, a, 0, 0,
	)

	batching.indices = append(batching.indices,
		first+0, first+1,
	)

	batching.len += lineIndicesLen
}
