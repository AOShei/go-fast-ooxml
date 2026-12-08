package wml

import (
	"strconv"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// A blockList gives back the blocks in order, whatever their number,
// and its last block is the one added last, across a chunk's end.
func TestBlockList(t *testing.T) {
	for _, n := range []int{0, 1, chunkBlocks - 1, chunkBlocks, chunkBlocks + 1, 3*chunkBlocks + 7} {
		var l blockList
		for i := range n {
			l.add(gofastcore.Block{Text: strconv.Itoa(i)})
			if last := l.last(); last == nil || last.Text != strconv.Itoa(i) || l.len() != i+1 {
				t.Fatalf("%d: last after %d: %+v", n, i, last)
			}
		}
		got := l.blocks()
		if len(got) != n || n > 2*chunkBlocks && cap(got) != n { // copied once, exactly, past the first chunk
			t.Fatalf("%d: %d blocks, cap %d", n, len(got), cap(got))
		}
		for i, b := range got {
			if b.Text != strconv.Itoa(i) {
				t.Fatalf("%d: block %d is %q", n, i, b.Text)
			}
		}
		if l.len() != 0 || l.last() != nil {
			t.Fatalf("%d: not emptied", n)
		}
	}
}
