package bucket

import (
	"sort"

	"sdmm/internal/app/render/bucket/level"
	"sdmm/internal/app/render/bucket/level/chunk"
	"sdmm/internal/dmapi/dmmap"
	"sdmm/internal/util"
	"sdmm/internal/util/debuglog"

	"github.com/rs/zerolog/log"
)

// Bucket: the levels of chunks that make up the map.
type Bucket struct {
	Levels []int
	levels map[int]*level.Level
}

func New() *Bucket {
	return &Bucket{
		levels: make(map[int]*level.Level),
	}
}

// UpdateLevel updates (or creates) a level and returns its updated chunks.
func (b *Bucket) UpdateLevel(dmm *dmmap.Dmm, levelValue int, tilesToUpdate []util.Point) []*chunk.Chunk {
	if debuglog.Enabled {
		log.Printf("updating bucket with [%s]...", dmm.Path.Readable)
	}
	updatedChunks := b.getOrCreateLevel(dmm, levelValue).Update(dmm, tilesToUpdate)
	if debuglog.Enabled {
		log.Print("bucket updated")
	}
	return updatedChunks
}

// Level returns a level, or nil.
func (b *Bucket) Level(level int) *level.Level {
	return b.levels[level]
}

func (b *Bucket) getOrCreateLevel(dmm *dmmap.Dmm, levelValue int) *level.Level {
	if l, ok := b.levels[levelValue]; ok {
		return l
	} else {
		log.Print("created level:", levelValue)
		l = level.New(dmm, levelValue)
		b.Levels = append(b.Levels, levelValue)
		sort.Ints(b.Levels)
		b.levels[levelValue] = l
		return l
	}
}
