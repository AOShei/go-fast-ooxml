package ooxmltest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// CompareOptions selects what CompareBlocks holds a document to.
type CompareOptions struct {
	// Display compares what the file declares about display, on blocks,
	// spans, table regions and parts.
	Display bool
	// Furniture compares running headers and footers; without it they are
	// left out on both sides.
	Furniture bool
	// NoHeaderRows leaves the number of header rows of tables out, for a
	// file written by a program that does not record it.
	NoHeaderRows bool
	// NoCustomProperties leaves out the custom properties of the
	// extracted document (stored custom_property blocks), and its stored
	// part if they were all it held, for a file another program saved
	// again with properties of its own (LibreOffice's PresentationFormat).
	NoCustomProperties bool
}

// CompareBlocks checks an extracted document against the known content of
// a fixture: the same parts, and in each the same blocks in the same
// order, with the same kind, level, text and table. A list label is
// compared only where the expected content gives one.
func CompareBlocks(t testing.TB, got, want *gofastcore.Document, opts CompareOptions) {
	t.Helper()
	if opts.NoCustomProperties && len(got.Parts) > 0 && got.Parts[len(got.Parts)-1].Kind == gofastcore.PartStored {
		last := got.Parts[len(got.Parts)-1]
		var kept []gofastcore.Block
		for _, b := range last.Blocks {
			if b.Attrs[gofastcore.AttrStored] != gofastcore.StoredCustomProperty {
				kept = append(kept, b)
			}
		}
		copied := *got
		copied.Parts = append([]gofastcore.Part(nil), got.Parts...)
		if len(kept) == 0 {
			copied.Parts = copied.Parts[:len(copied.Parts)-1]
		} else {
			copied.Parts[len(copied.Parts)-1].Blocks = kept
		}
		got = &copied
	}
	if len(got.Parts) != len(want.Parts) {
		t.Errorf("document has %d parts, want %d", len(got.Parts), len(want.Parts))
		return
	}
	for i := range want.Parts {
		g, w := &got.Parts[i], &want.Parts[i]
		if g.Kind != w.Kind || g.Number != w.Number || g.Name != w.Name {
			t.Errorf("part %d is %s %d %q, want %s %d %q", i, g.Kind, g.Number, g.Name, w.Kind, w.Number, w.Name)
		}
		if opts.Display && g.Display != w.Display {
			t.Errorf("part %d: display %q, want %q", w.Number, g.Display, w.Display)
		}
		gl, wl := describeAll(g.Blocks, w.Blocks, opts, false), describeAll(w.Blocks, w.Blocks, opts, true)
		for j := 0; j < len(gl) || j < len(wl); j++ {
			var a, b string
			if j < len(gl) {
				a = gl[j]
			}
			if j < len(wl) {
				b = wl[j]
			}
			if a != b {
				t.Errorf("part %d, block %d:\n got  %s\n want %s\n(got %d blocks, want %d)", w.Number, j, orNone(a), orNone(b), len(gl), len(wl))
				return
			}
		}
	}
}

func orNone(s string) string {
	if s == "" {
		return "(no block)"
	}
	return s
}

// describeAll writes each block on one line. reference is the expected
// content: where it leaves a label out, the label is left out of both.
func describeAll(blocks, reference []gofastcore.Block, opts CompareOptions, isReference bool) []string {
	var ref []gofastcore.Block
	for _, b := range reference {
		if opts.Furniture || !b.Kind.Furniture() {
			ref = append(ref, b)
		}
	}
	var out []string
	n := 0
	for i := range blocks {
		b := &blocks[i]
		if !opts.Furniture && b.Kind.Furniture() {
			continue
		}
		withMarker := n < len(ref) && ref[n].Marker != ""
		n++
		var sb strings.Builder
		sb.WriteString(b.Kind.String())
		if b.Level > 0 {
			fmt.Fprintf(&sb, "[%d]", b.Level)
		}
		if b.Ordered {
			sb.WriteString(" ordered")
		}
		if withMarker {
			fmt.Fprintf(&sb, " marker=%q", b.Marker)
		}
		if opts.Display && b.Display != 0 {
			fmt.Fprintf(&sb, " display=%s", b.Display)
			for _, s := range b.Spans {
				if s.Display != 0 {
					fmt.Fprintf(&sb, " [%d:%d %s]", s.Start, s.End, s.Display)
				}
			}
		}
		if b.Text != "" {
			fmt.Fprintf(&sb, " %q", b.Text)
		}
		if t := b.Table; t != nil {
			if !opts.NoHeaderRows {
				fmt.Fprintf(&sb, " header_rows=%d", t.HeaderRows)
			}
			fmt.Fprintf(&sb, " rows=%q", t.Rows)
			if len(t.Merges) > 0 {
				fmt.Fprintf(&sb, " merges=%v", t.Merges)
			}
			if opts.Display && len(t.Display) > 0 {
				fmt.Fprintf(&sb, " display_cells=%v", t.Display)
			}
		}
		out = append(out, sb.String())
	}
	return out
}
