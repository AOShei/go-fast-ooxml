package wml

import "github.com/go-fast-docs/go-fast-core"

// chunkBlocks is the number of blocks a chunk of a blockList holds.
const chunkBlocks = 1024

// blockList collects the blocks of a story as they are read. Its first
// chunk grows as a slice does, by append, and is the list itself for a
// story of fewer blocks than a chunk holds; past that, the blocks go into
// chunks of chunkBlocks each, which blocks copies once into a slice of
// the exact length. A slice grown by append to the end allocates about
// five times its size, since a large one grows a quarter at a time: a
// story of 30,000 blocks, each of a few hundred bytes, would take tens of
// megabytes to collect.
type blockList struct {
	chunks [][]gofastcore.Block // each full but the last
	n      int
}

func (l *blockList) add(b gofastcore.Block) {
	k := len(l.chunks)
	if k == 0 {
		l.chunks = append(l.chunks, nil)
		k = 1
	}
	if c := l.chunks[k-1]; len(c) == cap(c) && cap(c) >= chunkBlocks {
		l.chunks = append(l.chunks, make([]gofastcore.Block, 0, chunkBlocks))
		k++
	}
	l.chunks[k-1] = append(l.chunks[k-1], b)
	l.n++
}

// len is the number of blocks collected.
func (l *blockList) len() int { return l.n }

// last returns the block added last, nil if none was.
func (l *blockList) last() *gofastcore.Block {
	if l.n == 0 {
		return nil
	}
	c := l.chunks[len(l.chunks)-1]
	return &c[len(c)-1]
}

// blocks returns the blocks collected, in order, and empties the list.
func (l *blockList) blocks() []gofastcore.Block {
	var out []gofastcore.Block
	switch len(l.chunks) {
	case 0:
	case 1:
		out = l.chunks[0]
	default:
		out = make([]gofastcore.Block, 0, l.n)
		for _, c := range l.chunks {
			out = append(out, c...)
		}
	}
	l.chunks, l.n = nil, 0
	return out
}
