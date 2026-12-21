package render

// Native zoom; zoomed-out frames use chunk meshes.
const seamOrderMinScale float32 = 1

// Whether seam-crossing layers need canonical order.
func levelOrderEnabled(scale float32) bool {
	return scale >= seamOrderMinScale
}

func (r *Render) seamLevelOrder() bool {
	return levelOrderEnabled(r.Camera.Scale)
}
