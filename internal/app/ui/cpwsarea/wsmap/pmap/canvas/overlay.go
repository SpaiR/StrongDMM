package canvas

import (
	"sdmm/internal/app/render"
	"sdmm/internal/util"
)

type OverlayArea struct {
	Bounds_      util.Bounds
	FillColor_   util.Color
	BorderColor_ util.Color
}

func (o OverlayArea) Bounds() util.Bounds {
	return o.Bounds_
}

func (o OverlayArea) FillColor() util.Color {
	return o.FillColor_
}

func (o OverlayArea) BorderColor() util.Color {
	return o.BorderColor_
}

type HighlightUnit struct {
	Id_    uint64
	Coord_ util.Point
	Color_ util.Color
	// Edit feedback above the map.
	TopLayer_ bool
}

func (h HighlightUnit) Id() uint64 {
	return h.Id_
}

func (h HighlightUnit) Coord() util.Point {
	return h.Coord_
}

func (h HighlightUnit) Color() util.Color {
	return h.Color_
}

func (h HighlightUnit) TopLayer() bool {
	return h.TopLayer_
}

type OverlayAreaBorder struct {
	Borders_ []util.Bounds
	Color_   util.Color
}

func (o OverlayAreaBorder) Borders() []util.Bounds {
	return o.Borders_
}

func (o OverlayAreaBorder) Color() util.Color {
	return o.Color_
}

// Overlay stores the content of the canvas overlay layer.
// Content which lives for a single frame (the tile area of a dragging fill or grab tool) is
// pushed and dropped on behalf of the renderer, which calls FlushTransient once it drew it.
type Overlay struct {
	version uint32
	// hoverVersion changes only when the hovered units which are drawn inside the map layer
	// change. The hovered tile area changes on every tile the cursor crosses, which must not
	// redraw the map layer.
	hoverVersion uint32

	// Persistent groups, in the order they are drawn in.
	borders    []OverlayAreaBorder
	hoverAreas []OverlayArea
	hoverUnits []HighlightUnit
	flickAreas []OverlayArea
	flickUnits []HighlightUnit

	transientAreas []OverlayArea
	hasTransient   bool

	// Views which are handed to the renderer. They are rebuilt on demand, and only while the
	// content is actually drawn.
	areas       []render.OverlayArea
	units       []render.HighlightUnit
	areaBorders []render.AreaBorder
}

func NewOverlay() *Overlay {
	return &Overlay{}
}

func (o *Overlay) Version() uint32 {
	return o.version
}

// HoverVersion returns a value which changes whenever the units which the map layer draws
// from the hover content are changed.
func (o *Overlay) HoverVersion() uint32 {
	return o.hoverVersion
}

func (o *Overlay) SetBorders(borders []OverlayAreaBorder) {
	o.borders = append(o.borders[:0], borders...)

	// The renderer reads the borders through an interface, and boxing a border allocates.
	// Big maps have tens of thousands of borders and the overlay is drawn on every camera
	// change, so the view is built here, when the content changes, and not on every draw.
	if cap(o.areaBorders) < len(o.borders) {
		o.areaBorders = make([]render.AreaBorder, 0, len(o.borders))
	}
	o.areaBorders = o.areaBorders[:0]
	for _, border := range o.borders {
		o.areaBorders = append(o.areaBorders, border)
	}

	o.version++
}

// SetHover replaces the hover content of the selected tool.
func (o *Overlay) SetHover(units []HighlightUnit, areas []OverlayArea) {
	if !sameInlineUnits(o.hoverUnits, units) {
		o.hoverVersion++
	}
	o.hoverUnits = append(o.hoverUnits[:0], units...)
	o.hoverAreas = append(o.hoverAreas[:0], areas...)
	o.version++
}

// sameInlineUnits reports whether both groups hold the same units which are drawn inside the
// map layer. The units of the top layer, the hovered tile area and the colors of the tile area
// don't affect that layer, so they never redraw it.
func sameInlineUnits(current, next []HighlightUnit) bool {
	i, j := 0, 0
	for {
		for i < len(current) && current[i].TopLayer_ {
			i++
		}
		for j < len(next) && next[j].TopLayer_ {
			j++
		}
		if i == len(current) || j == len(next) {
			return i == len(current) && j == len(next)
		}
		if current[i] != next[j] {
			return false
		}
		i, j = i+1, j+1
	}
}

// SetFlick replaces the flick animation content.
func (o *Overlay) SetFlick(units []HighlightUnit, areas []OverlayArea) {
	o.flickUnits = append(o.flickUnits[:0], units...)
	o.flickAreas = append(o.flickAreas[:0], areas...)
	o.version++
}

// PushArea adds an area which is drawn for a single frame only.
func (o *Overlay) PushArea(area OverlayArea) {
	o.transientAreas = append(o.transientAreas, area)
	o.hasTransient = true
	o.version++
}

func (o *Overlay) Areas() []render.OverlayArea {
	o.areas = o.areas[:0]
	o.areas = appendConcreteAreas(o.areas, o.transientAreas)
	o.areas = appendConcreteAreas(o.areas, o.hoverAreas)
	o.areas = appendConcreteAreas(o.areas, o.flickAreas)
	return o.areas
}

func (o *Overlay) Units() []render.HighlightUnit {
	o.units = o.units[:0]
	o.units = appendConcreteUnits(o.units, o.hoverUnits)
	o.units = appendConcreteUnits(o.units, o.flickUnits)
	return o.units
}

func (o *Overlay) AreasBorders() []render.AreaBorder {
	return o.areaBorders
}

func (o *Overlay) FlushTransient() {
	if !o.hasTransient {
		return
	}
	o.transientAreas = o.transientAreas[:0]
	o.hasTransient = false
	o.version++
}

func appendConcreteAreas(dst []render.OverlayArea, src []OverlayArea) []render.OverlayArea {
	for _, area := range src {
		dst = append(dst, area)
	}
	return dst
}

func appendConcreteUnits(dst []render.HighlightUnit, src []HighlightUnit) []render.HighlightUnit {
	for _, unit := range src {
		dst = append(dst, unit)
	}
	return dst
}
