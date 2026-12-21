package dmmclip

import (
	"sort"

	"sdmm/internal/dmapi/dm"
	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/dmapi/dmmap/dmminstance"
	"sdmm/internal/util"

	"github.com/rs/zerolog/log"
)

type PasteData struct {
	Filter dm.PathsFilter
	Buffer []dmmap.Tile
}

// Clipboard is a global storage for tiles to provide a copy/paste experience.
type Clipboard struct {
	pasteData PasteData
}

func New() *Clipboard {
	return &Clipboard{}
}

func (c *Clipboard) Free() {
	c.pasteData = PasteData{}
	log.Print("clipboard free")
}

func (c *Clipboard) Copy(pathsFilter *dm.PathsFilter, dmm *dmmap.Dmm, tiles []util.Point) {
	if len(tiles) == 0 {
		return
	}

	log.Printf("copy tiles to the clipboard buffer: %v", tiles)

	c.pasteData.Filter = pathsFilter.Copy()
	c.pasteData.Buffer = make([]dmmap.Tile, 0, len(tiles))

	for _, pos := range tiles {
		if !dmm.HasTile(pos) {
			continue
		}

		src := dmm.GetTile(pos)

		// Build the buffer tile straight from the visible prefabs of the source tile.
		// its faster because the paste path reads only the tile coord and its prefabs (Instances().Prefabs()) so less copies

		instances := make(dmmap.Instances, 0, len(src.Instances()))
		for _, instance := range src.Instances() {
			if pathsFilter.IsVisiblePath(instance.Prefab().Path()) {
				instances = append(instances, dmminstance.New(src.Coord, instance.Prefab()))
			}
		}

		tile := dmmap.Tile{Coord: src.Coord}
		tile.Set(instances)

		c.pasteData.Buffer = append(c.pasteData.Buffer, tile)
	}

	sort.SliceStable(c.pasteData.Buffer, func(i, j int) bool {
		return c.pasteData.Buffer[i].Coord.Y < c.pasteData.Buffer[j].Coord.Y
	})
	sort.SliceStable(c.pasteData.Buffer, func(i, j int) bool {
		return c.pasteData.Buffer[i].Coord.X < c.pasteData.Buffer[j].Coord.X
	})
}

func (c *Clipboard) Buffer() PasteData {
	return c.pasteData
}

func (c *Clipboard) HasData() bool {
	return len(c.pasteData.Buffer) != 0
}
