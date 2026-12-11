package gofastooxml_test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

var speedTargets = flag.Bool("speed", false, "hold the large files to the speed targets too (needs a quiet machine)")

// allocated runs fn a few times and returns the smallest number of
// allocations and of bytes allocated that one run made. The smallest,
// because the runtime's own allocations come and go; a run is alone on
// one processor so that nothing else is counted.
func allocated(fn func()) (allocs, size uint64) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	fn() // what is set up once is not counted
	allocs, size = ^uint64(0), ^uint64(0)
	var before, after runtime.MemStats
	for range 3 {
		runtime.ReadMemStats(&before)
		fn()
		runtime.ReadMemStats(&after)
		allocs = min(allocs, after.Mallocs-before.Mallocs)
		size = min(size, after.TotalAlloc-before.TotalAlloc)
	}
	return allocs, size
}

// uncollected is allocated with the collector held off while fn runs,
// so that what is measured is what reading allocates, whatever GOGC and
// GOMEMLIMIT say. A collection empties the runtime's pools (sync.Pool),
// and what is taken from one after it has to be made again: go-fast-core's
// xmlscan keeps its windows, 4 to 64 KiB, in pools, and at GOGC=25 and
// 50 more of them were made again in a read of the 400-slide document,
// which goes through about twice as many collections, than in a read of
// the 200-slide one (at GOGC=25, about 60 KB of windows more in a read
// that allocates 3.2 MB). That is a cost of each collection, not of each
// slide, but the difference between the two sizes charged it to each
// slide: one more slide cost 7,802 to 8,014 bytes at GOGC=25 and 50,
// against 7,599 to 7,603 at 100, 200 and off (20 runs each, 2026-12-11).
// The garbage of what came before is collected first, so that only the
// runs measured are held: at most 28 MB of heap, for the Word and Excel
// documents of twice the length.
func uncollected(fn func()) (allocs, size uint64) {
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(math.MaxInt64))
	return allocated(fn)
}

// What reading costs in allocations grows with the document only as fast
// as the document does, and by little: these are budgets for one more
// paragraph, one more cell, one more slide. Each is the difference
// between a document and one twice its length, so that what a file costs
// whatever its length is left out.
//
// The budgets are about one and a half times what was measured when they
// were set; a change that goes over one has made every large file cost
// more, and has to say why.
func TestAllocationBudgets(t *testing.T) {
	if underRace {
		t.Skip("the race detector allocates too")
	}
	if blocktextCheck {
		t.Skip("blocktext checks AppendClean's text, which allocates")
	}
	sentence := "The quarterly figures for the northern region were revised after the audit. "
	word := func(n int) []byte {
		var body strings.Builder
		for i := range n {
			body.WriteString(ooxmltest.Para(fmt.Sprintf("Paragraph %d. %s%s", i, sentence, sentence)))
		}
		return ooxmltest.Docx(body.String()).Bytes()
	}
	excel := func(n int) []byte {
		var rows strings.Builder
		for r := 1; r <= n/4; r++ {
			row := strconv.Itoa(r)
			rows.WriteString(xlRow(r, xlNum("A"+row, row), xlStr("B"+row, "region "+row), xlNum("C"+row, "1234.5"), xlStr("D"+row, "revised")))
		}
		return ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: rows.String()}).Bytes()
	}
	powerpoint := func(n int) []byte {
		slides := make([]ooxmltest.Slide, n)
		for i := range slides {
			slides[i].Shapes = ooxmltest.Shape(2, ph("title", -1), "", ooxmltest.TextBody(dpara("", plain(fmt.Sprintf("Slide %d", i+1))))) +
				box(3, 10, 100, 600, 400, "", dpara("", plain(sentence)), dpara("", plain(sentence)), dpara("", plain(sentence)))
		}
		return deck(slides...).Bytes()
	}
	for _, c := range []struct {
		name, unit string
		build      func(n int) []byte
		n          int
		allocs     float64 // allocations for one more unit
		bytes      float64 // bytes allocated for one more unit
	}{
		// Word, measured: 1.0 and 763 (a block and its text) in each of 20
		// runs with go-fast-core v0.6.6, the collector held off; 780 with
		// v0.6.5 (2026-12-11).
		{"Word", "paragraph", word, 4000, 1.5, 1800},
		{"Excel", "cell", excel, 40000, 0.02, 120}, // measured: 0.000 and 59 to 75, since the cells are foreseen (before, 208)
		// PowerPoint: one more slide is a part of the archive, its
		// relationships and its blocks. go-fast-core v0.6.5 gave
		// Location a string, PageLabel, so a Block is 264 bytes where it
		// was 248; a slide copies about 8 blocks, and on 2026-12-10 one
		// more slide cost 7,600 bytes, at the default GOGC, where it cost
		// 7,472 on v0.6.4 with only v0.6.5's fix of the decompressor's
		// pool (77 allocations both). Andrew raised the budget from 7,500
		// to 7,650 for it (2026-12-10). Measured with the collector held
		// off (uncollected), 7,600 whatever GOGC is (2026-12-11).
		// go-fast-core v0.6.6 orders the fields of Block, Span and Part to
		// leave the least padding, so a Block is 256 bytes, and one more
		// slide costs 7,568 bytes, measured the same way, in each of 20
		// runs (77 allocations); the budget is lowered to 7,600, 0.4
		// percent over it (2026-12-11).
		{"PowerPoint", "slide", powerpoint, 200, 95, 7600},
	} {
		opts := &gofastcore.Options{Workers: 1}
		cost := func(n int) (float64, float64) {
			data := c.build(n)
			allocs, size := uncollected(func() {
				if _, err := gofastooxml.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts); err != nil {
					t.Fatal(err)
				}
			})
			return float64(allocs), float64(size)
		}
		a1, b1 := cost(c.n)
		a2, b2 := cost(2 * c.n)
		allocs, size := (a2-a1)/float64(c.n), (b2-b1)/float64(c.n)
		t.Logf("%s: one more %s costs %.3f allocations and %.0f bytes (budgets %.3g and %.0f); a document of %d: %.0f allocations",
			c.name, c.unit, allocs, size, c.allocs, c.bytes, c.n, a1)
		if allocs > c.allocs {
			t.Errorf("%s: %.3f allocations for one more %s, budget %.3g", c.name, allocs, c.unit, c.allocs)
		}
		if size > c.bytes {
			t.Errorf("%s: %.0f bytes allocated for one more %s, budget %.0f", c.name, size, c.unit, c.bytes)
		}
	}
}

// The large generated files, on which the targets of the plan are set:
// what reading each allocates is held under a ceiling, and with -speed
// the time is held to its target too. Time is not held otherwise: it is
// the machine's as much as the library's.
func TestLargeFileBudgets(t *testing.T) {
	if underRace || testing.Short() {
		t.Skip("reads the large files, without the race detector")
	}
	if blocktextCheck {
		t.Skip("blocktext checks AppendClean's text, which allocates")
	}
	for _, c := range []struct {
		name        string
		allocs      uint64
		megabytes   uint64
		single, all time.Duration // the speed targets: one worker, all
	}{
		// Measured on 2026-12-01: 48,496 allocations and 35 MB.
		{"large.docx", 65_000, 48, 110 * time.Millisecond, 110 * time.Millisecond},
		// Measured on 2026-12-01: 1,051 to 1,063 allocations and 145 MB,
		// since the cells of a sheet are foreseen (before, 1,150 and
		// 411 MB).
		{"large.xlsx", 2_000, 200, 800 * time.Millisecond, 300 * time.Millisecond},
		// Each of its tables has a name (about 3,200 allocations).
		// Measured on 2026-12-10 with go-fast-core v0.6.5: 211,592 to
		// 211,614 allocations and 23 MB in each of 200 runs of this test
		// alone and of 20 after the other budget tests. Up to go-fast-core
		// v0.6.4 it was up to 214,653 and 25 MB in some runs (38 of 200
		// alone, the same day): core's decompressor put back in its pool
		// a buffer too small for the part it read, the pool gave that
		// buffer out again first, and every larger part after it had a
		// buffer made for it, about 3,000 buffers and 2 MB more.
		{"large.pptx", 220_000, 24, 100 * time.Millisecond, 40 * time.Millisecond},
	} {
		data, err := os.ReadFile(filepath.Join(ooxmltest.Root(t), "testdata", "corpus", "generated", c.name))
		if err != nil {
			t.Skipf("%s is not generated: %v", c.name, err)
		}
		read := func(workers int) func() {
			opts := &gofastcore.Options{Workers: workers}
			return func() {
				if _, err := gofastooxml.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts); err != nil {
					t.Fatal(err)
				}
			}
		}
		allocs, size := allocated(read(1))
		t.Logf("%s: %d allocations, %d MB allocated (ceilings %d and %d)", c.name, allocs, size>>20, c.allocs, c.megabytes)
		if allocs > c.allocs || size>>20 > c.megabytes {
			t.Errorf("%s: %d allocations and %d MB, over the ceilings of %d and %d", c.name, allocs, size>>20, c.allocs, c.megabytes)
		}
		if !*speedTargets {
			continue
		}
		for _, mode := range []struct {
			name    string
			workers int
			target  time.Duration
		}{{"one worker", 1, c.single}, {"all workers", 0, c.all}} {
			best := time.Hour
			for range 7 {
				start := time.Now()
				read(mode.workers)()
				best = min(best, time.Since(start))
			}
			t.Logf("%s, %s: %s (target %s)", c.name, mode.name, best.Round(time.Millisecond), mode.target)
			if best > mode.target {
				t.Errorf("%s, %s: %s, over the target of %s", c.name, mode.name, best, mode.target)
			}
		}
	}
}
