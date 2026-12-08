package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The part writer (from go-fast-msbin, whose command shares it) writes the
// bytes json.Encoder writes for a part, for cells that need escaping, for
// text that holds what the writer looks for, for empty and nil rows and
// tables, indented and not, at several depths.
func TestPartIsWrittenAsTheEncoderWritesIt(t *testing.T) {
	rows := [][]string{
		{"plain", "with \"quotes\"", `a\b`, "two\nlines", "a\ttab"},
		{"café", "日本語", "line\u2028separator", "paragraph\u2029separator", "<b>&amp;</b>"},
		{"not \xff UTF-8", "\x01control", "", "\"rows\": []", `"blocks":[]`},
		// Longer than the output's buffer: encoded apart, then written.
		{strings.Repeat("long \"cell\" \xff ", 600), "after"},
		nil,
		{},
		{"one"},
	}
	parts := []gofastcore.Part{
		{Kind: gofastcore.PartSheet, Number: 1, Name: `"blocks": []`, Blocks: []gofastcore.Block{
			{Kind: gofastcore.KindParagraph, Text: "before\n      \"rows\": []\n    \"blocks\": []", Attrs: map[string]string{"rows": "[]"}},
			{Kind: gofastcore.KindTable, Table: &gofastcore.Table{Rows: rows, HeaderRows: 1, Merges: []gofastcore.Merge{{Row: 0, Col: 0, RowSpan: 1, ColSpan: 2}},
				Cells: []gofastcore.CellDetail{{Row: 0, Col: 1, Formula: "=A1"}}}, Loc: gofastcore.Location{Range: "A1:E6"}},
			{Kind: gofastcore.KindTable, Table: &gofastcore.Table{Rows: [][]string{}}},
			{Kind: gofastcore.KindTable, Table: &gofastcore.Table{}},
			{Kind: gofastcore.KindTable, Table: &gofastcore.Table{Rows: [][]string{{"x"}}}, Display: gofastcore.DisplayHidden},
		}, Warnings: []gofastcore.Warning{{Code: "part.no_text", Severity: gofastcore.SeverityInfo, Message: `"blocks": []`}}},
		{Kind: gofastcore.PartBody, Number: 2, Blocks: []gofastcore.Block{}},
		{Kind: gofastcore.PartBody, Number: 3},
		{Kind: gofastcore.PartSlide, Number: 4, Width: 720, Height: 540, Blocks: []gofastcore.Block{{Kind: gofastcore.KindHeading, Level: 1, Text: "A title"}}},
	}
	for _, indent := range []bool{false, true} {
		var got bytes.Buffer
		w := bufio.NewWriter(&got)
		p := newPartWriter(w, indent)
		const held = "held"
		for depth := 0; depth < 4; depth++ {
			for i := range parts {
				var want bytes.Buffer
				enc := json.NewEncoder(&want)
				enc.SetEscapeHTML(false)
				if indent {
					enc.SetIndent(strings.Repeat("  ", depth), "  ")
				}
				if err := enc.Encode(&parts[i]); err != nil {
					t.Fatal(err)
				}
				got.Reset()
				p.buf = append(p.buf[:0], held...)
				if err := p.part(&parts[i], depth, len(held)); err != nil {
					t.Fatal(err)
				}
				w.Flush()
				if !bytes.Equal(got.Bytes(), v2Form(bytes.TrimSuffix(want.Bytes(), []byte("\n")))) {
					t.Errorf("part %d, indent %v, depth %d:\n got %s\nwant %s", parts[i].Number, indent, depth, got.Bytes(), want.Bytes())
				}
				if string(p.buf[:len(held)]) != held {
					t.Errorf("part %d, indent %v, depth %d: the bytes held at the start of the buffer are now %q", parts[i].Number, indent, depth, p.buf[:len(held)])
				}
			}
		}
	}
}

// v2Form gives what encoding/json wrote in the form core's AppendJSON
// and AppendJSONString write on every toolchain: built by Go 1.26 (or
// with GOEXPERIMENT=nojsonv2), encoding/json writes a byte that is not
// UTF-8 as the escape \ufffd, which here becomes U+FFFD itself. The
// strings of the test hold no backslash before "ufffd".
func v2Form(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte(`\ufffd`), []byte("\xef\xbf\xbd"))
}

// The writer keeps its buffers from one document to the next, unless a
// document grew one past maxKeptBuffer.
func TestPartWriterBuffers(t *testing.T) {
	p := newPartWriter(bufio.NewWriter(&bytes.Buffer{}), false)
	p.buf = make([]byte, 0, 1<<10)
	p.cell = make([]byte, 0, 1<<10)
	p.done()
	if cap(p.buf) != 1<<10 || cap(p.cell) != 1<<10 {
		t.Errorf("small buffers dropped: capacities %d and %d", cap(p.buf), cap(p.cell))
	}
	p.buf = make([]byte, 0, maxKeptBuffer+1)
	p.cell = make([]byte, 0, maxKeptBuffer+1)
	p.done()
	if p.buf != nil || p.cell != nil {
		t.Errorf("large buffers kept: capacities %d and %d", cap(p.buf), cap(p.cell))
	}
}
