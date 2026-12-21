package render

import (
	"sdmm/internal/app/render/brush"
	"sdmm/internal/util"
)

type OverlayArea interface {
	Bounds() util.Bounds
	FillColor() util.Color
	BorderColor() util.Color
}

type HighlightUnit interface {
	Id() uint64
	Coord() util.Point
	Color() util.Color
	// Edit feedback goes above the map; tool hovers stay in the layer.
	TopLayer() bool
}

type AreaBorder interface {
	Borders() []util.Bounds
	Color() util.Color
}

// overlay is the current overlay content of a canvas.
//
// Unlike the map itself, the overlay content is persistent: it stays as it was pushed
// until a setter replaces a part of it. The canvas redraws its overlay layer only when the
// content version changes, so the content must be replaced as a whole by the pane whenever
// its sources change.
type overlay interface {
	// Version changes on every content change.
	Version() uint32
	// HoverVersion changes only when the hovered units which are drawn inside the map layer
	// change, so that layer isn't redrawn when only the hovered tile is moved.
	HoverVersion() uint32

	Areas() []OverlayArea
	Units() []HighlightUnit
	AreasBorders() []AreaBorder

	// FlushTransient drops the content which was pushed for a single frame.
	FlushTransient()
}

// Draw area-border overlays.
func (r *Render) batchOverlayAreasBorders(viewBounds util.Bounds) {
	if r.overlay == nil {
		return
	}

	for _, areaBorder := range r.overlay.AreasBorders() {
		for _, bounds := range areaBorder.Borders() {
			// Out of bounds = skip (big maps have tens of thousands of zone borders).
			if !bounds.ContainsV(viewBounds) {
				continue
			}
			brush.Line(bounds.X1, bounds.Y1, bounds.X2, bounds.Y2, areaBorder.Color())
		}
	}
}

// batchOverlayAreas draws the tile overlays.
func (r *Render) batchOverlayAreas() {
	if r.overlay == nil {
		return
	}

	for _, a := range r.overlay.Areas() {
		brush.RectFilled(a.Bounds().X1, a.Bounds().Y1, a.Bounds().X2, a.Bounds().Y2, a.FillColor())
		brush.Rect(a.Bounds().X1, a.Bounds().Y1, a.Bounds().X2, a.Bounds().Y2, a.BorderColor())
	}
}
