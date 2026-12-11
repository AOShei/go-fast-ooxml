package gofastooxml_test

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// limitMessages returns the messages of the document's limit.exceeded
// warnings, on the document and on its parts, in order.
func limitMessages(doc *gofastcore.Document) []string {
	var out []string
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded {
			out = append(out, w.Message)
		}
	}
	return out
}

// bodyText is the text of the body's blocks, tables' cells included, one
// block after another.
func bodyText(doc *gofastcore.Document) string {
	var sb strings.Builder
	for _, b := range doc.Parts[0].Blocks {
		sb.WriteString(b.Text)
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				for _, c := range row {
					sb.WriteString(c + "\n")
				}
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// inOrder reports the first of words not found in text after the one
// before it, or "".
func inOrder(text string, words []string) string {
	at := 0
	for _, w := range words {
		i := strings.Index(text[at:], w)
		if i < 0 {
			return w
		}
		at += i + len(w)
	}
	return ""
}

// TestWordDeepTables: tables nested far deeper than the reader keeps
// tables inside one another (64) and than the scanner keeps elements on
// its stack (512). The text of every level is read: past 64 tables each
// paragraph is a line of the 64th table's cell, read as any paragraph is,
// so that w:t is text, w:delText the text of a deletion's note and
// w:instrText a field's code, and each cell's paragraphs follow one
// another; a row the file deletes is left out, one it hides is hidden.
// Before, everything nested deeper than 512 elements was lost (170
// tables).
func TestWordDeepTables(t *testing.T) {
	const n = 200
	var b strings.Builder
	var want []string
	for i := range n {
		fmt.Fprintf(&b, `<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/></w:tblPr><w:tr><w:tc><w:tcPr><w:tcW w:w="0"/></w:tcPr><w:p><w:r><w:t>Level%d</w:t></w:r></w:p>`, i)
		want = append(want, fmt.Sprintf("Level%d", i))
	}
	b.WriteString(`<w:p><w:r><w:t xml:space="preserve">Deepest </w:t></w:r>` +
		`<w:del w:id="1" w:author="A"><w:r><w:delText>Removed</w:delText></w:r></w:del>` +
		`<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> PAGE </w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>Seven</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p>`)
	want = append(want, "Deepest Seven")
	for i := n - 1; i >= 0; i-- {
		fmt.Fprintf(&b, `</w:tc><w:tc><w:p><w:r><w:t>Side%d</w:t></w:r></w:p></w:tc></w:tr>`, i)
		want = append(want, fmt.Sprintf("Side%d", i))
		switch i {
		case 120:
			b.WriteString(`<w:tr><w:trPr><w:del w:id="2" w:author="A"/></w:trPr><w:tc><w:p><w:r><w:t>GoneRow</w:t></w:r></w:p></w:tc></w:tr>`)
		case 100:
			b.WriteString(`<w:tr><w:trPr><w:ins w:id="3" w:author="A"/></w:trPr><w:tc><w:p><w:r><w:t>AddedRow</w:t></w:r></w:p></w:tc></w:tr>`)
			want = append(want, "AddedRow")
		}
		b.WriteString(`</w:tbl>`)
	}
	pkg := ooxmltest.Docx(ooxmltest.Para("Before") + b.String() + ooxmltest.Para("After"))
	doc := word(t, pkg, nil)
	got := render(doc)
	if len(got) != 5 || got[0] != `paragraph "Before"` || !strings.HasPrefix(got[1], "table") ||
		got[2] != `note "Removed" author=A type=deletion` || got[3] != `note "PAGE" stored=field_code type=field` || got[4] != `paragraph "After"` {
		short := make([]string, len(got))
		for i, l := range got {
			short[i] = l[:min(len(l), 200)]
		}
		t.Fatalf("blocks %q", short)
	}
	text := bodyText(doc)
	if w := inOrder(text, want); w != "" {
		t.Errorf("%q not found in order", w)
	}
	cell := doc.Parts[0].Blocks[1].Table.Rows[0][0]
	for _, w := range []string{"Removed", "PAGE", "GoneRow"} {
		if strings.Contains(cell, w) {
			t.Errorf("%q in the table's text", w)
		}
	}
	// The lines past the bound are lines of the 64th table's cell: the
	// first of them follows the 64th table's own paragraph, as every
	// paragraph of a cell does, with nothing between.
	if !regexp.MustCompile(`Level63\s+Level64\s+Level65\s`).MatchString(cell) {
		i := strings.Index(cell, "Level63")
		t.Errorf("the lines past the bound: %q", cell[i:min(len(cell), i+60)])
	}
	msgs := limitMessages(doc)
	tables := fmt.Sprintf("tables nested more than 64 deep in tables and text boxes were not read as tables: each paragraph in them was read as a line of the cell around them, or in a text box as a paragraph of its own (%d tables)", n-64)
	scanner := deepNamedMessage(deeperThan(t, pkg.Bytes(), "word/document.xml", 512))
	if strings.Join(msgs, "|") != scanner+"|"+tables || !doc.Parts[0].Has(gofastcore.WarnLimitExceeded) {
		t.Errorf("limit.exceeded %q, want %q", msgs, []string{scanner, tables})
	}
	if !warnedWith(doc, gofastcore.WarnTextTrackedChanges, "1 insertion, 2 deletions") {
		t.Errorf("tracked changes not counted: %+v", doc.Parts[0].Warnings)
	}

	// A row the file hides, past the bound: what it holds is hidden, and
	// so the cell that takes it as lines says so.
	hidden := strings.Repeat(`<w:tbl><w:tr><w:tc>`, 70) + `<w:tbl><w:tr><w:trPr><w:hidden/></w:trPr><w:tc><w:p><w:r><w:t>Unseen</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p/>` + strings.Repeat(`</w:tc></w:tr></w:tbl>`, 70)
	doc = word(t, ooxmltest.Docx(hidden), nil)
	if bl := doc.Parts[0].Blocks; len(bl) != 1 || bl[0].Table == nil || !strings.Contains(bl[0].Table.Rows[0][0], "Unseen") || bl[0].Display&gofastcore.DisplayHidden == 0 {
		t.Errorf("hidden row past the bound: %q", render(doc))
	}
}

// warnedWith reports whether the document or its body has a warning of
// code whose message holds what.
func warnedWith(doc *gofastcore.Document, code, what string) bool {
	for _, w := range doc.AllWarnings() {
		if w.Code == code && strings.Contains(w.Message, what) {
			return true
		}
	}
	return false
}

// TestWordDeepTextBoxes: text boxes in text boxes, which Word does not
// make, nested past the bound on tables and text boxes read inside one
// another (64): each of the deeper ones is read as plain text, a
// paragraph block for each of its paragraphs, after the paragraph it
// hangs on, as a text box's paragraphs are; deleted text, deleted rows
// and field codes are not text. Before, the reading stopped at the scanner's bound, past
// 512 elements (85 boxes).
func TestWordDeepTextBoxes(t *testing.T) {
	const n = 100
	var b strings.Builder
	var want []string
	for i := range n {
		fmt.Fprintf(&b, `<w:p><w:r><w:t>Box%d</w:t></w:r><w:r><w:pict><v:shape><v:textbox><w:txbxContent>`, i)
		want = append(want, fmt.Sprintf("Box%d", i))
	}
	b.WriteString(`<w:p><w:r><w:t xml:space="preserve">Inmost </w:t><w:tab/><w:t>text</w:t></w:r><w:del w:id="1" w:author="A"><w:r><w:delText>Removed</w:delText></w:r></w:del>` +
		`<w:r><w:instrText>PAGE</w:instrText></w:r></w:p>` +
		`<w:tbl><w:tr><w:trPr><w:del w:id="2" w:author="A"/></w:trPr><w:tc><w:p><w:r><w:t>GoneRow</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p><w:r><w:t>KeptRow</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`)
	want = append(want, "Inmost \ttext", "KeptRow")
	for i := n - 1; i >= 0; i-- {
		fmt.Fprintf(&b, `</w:txbxContent></v:textbox></v:shape></w:pict></w:r><w:r><w:t xml:space="preserve"> After%d</w:t></w:r></w:p>`, i)
		want = append(want, fmt.Sprintf("After%d", i))
	}
	pkg := ooxmltest.Docx(b.String())
	doc := word(t, pkg, nil)
	text := bodyText(doc)
	for _, w := range want {
		if !regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(w) + `(\W|$)`).MatchString(text) {
			t.Errorf("%q not read", w)
		}
	}
	for _, w := range []string{"Removed", "PAGE", "GoneRow"} {
		if strings.Contains(text, w) {
			t.Errorf("%q read as text", w)
		}
	}
	boxes := fmt.Sprintf("text boxes nested more than 64 deep in tables and text boxes were read as plain text, a paragraph for each of theirs, without their formatting, field codes, links, notes, pictures or what they declare hidden (%d text boxes)", n-64)
	scanner := deepNamedMessage(deeperThan(t, pkg.Bytes(), "word/document.xml", 512))
	if msgs := limitMessages(doc); strings.Join(msgs, "|") != scanner+"|"+boxes {
		t.Errorf("limit.exceeded %q, want %q", msgs, []string{scanner, boxes})
	}
	for _, bl := range doc.Parts[0].Blocks {
		if bl.Loc.Length <= 0 {
			t.Errorf("block %q has no place", bl.Text)
		}
	}
}

// TestWordDeepRubies: rubies in rubies, past 64, are read as the text of
// their runs in the order written, in the run around them, also past the
// scanner's bound (each ruby is four elements). Before, the text past 512
// elements was lost.
func TestWordDeepRubies(t *testing.T) {
	const n = 200
	var b strings.Builder
	b.WriteString(`<w:p>`)
	for i := range n {
		fmt.Fprintf(&b, `<w:r><w:ruby><w:rt><w:r><w:t>g%d</w:t></w:r></w:rt><w:rubyBase>`, i)
	}
	b.WriteString(`<w:r><w:t>base</w:t></w:r>`)
	for range n {
		b.WriteString(`</w:rubyBase></w:ruby></w:r>`)
	}
	b.WriteString(`</w:p>`)
	doc := word(t, ooxmltest.Docx(b.String()), nil)
	text := bodyText(doc)
	var want []string
	for i := 64; i < n; i++ {
		want = append(want, fmt.Sprintf("g%d", i))
	}
	want = append(want, "base")
	if w := inOrder(text, want); w != "" {
		t.Errorf("%q not found in order in %q", w, text)
	}
	for i := range 64 {
		if g := fmt.Sprintf("（g%d）", i); !strings.Contains(text, g) {
			t.Errorf("%q not given as a guide", g)
		}
	}
	rubies := fmt.Sprintf("rubies nested more than 64 deep in rubies were read as the text of their runs in the order written, each guide before its base (%d rubies)", n-64)
	if msgs := limitMessages(doc); len(msgs) != 2 || !strings.HasPrefix(msgs[0], "bounds of the XML scanner reached: ") || msgs[1] != rubies {
		t.Errorf("limit.exceeded %q, want the scanner's and %q", msgs, rubies)
	}
}

// TestWordDeepEquation: an equation whose elements nest past 512 in it
// (and past the scanner's bound) is read as its structure to there, and
// as the text of its runs past it.
func TestWordDeepEquation(t *testing.T) {
	const n = 700 // m:d and m:e each: 1,400 elements
	eq := `<w:p><m:oMath>` + strings.Repeat(`<m:d><m:e>`, n) + `<m:r><m:t>x</m:t></m:r><m:sSup><m:e><m:r><m:t>y</m:t></m:r></m:e><m:sup><m:r><m:t>2</m:t></m:r></m:sup></m:sSup>` +
		strings.Repeat(`</m:e></m:d>`, n) + `</m:oMath></w:p>`
	doc := word(t, ooxmltest.Docx(eq+ooxmltest.Para("After")), nil)
	got := render(doc)
	if len(got) != 2 || !strings.Contains(got[0], "xy2") || !strings.HasPrefix(got[0], `paragraph "((((`) || got[1] != `paragraph "After"` {
		t.Errorf("blocks %q", got)
	}
	msgs := limitMessages(doc)
	if len(msgs) != 2 || !strings.HasSuffix(msgs[1], "elements of an equation inside 512 or more of its elements were each read, with all they hold, as the text of their runs, without their structure (1 element)") {
		t.Errorf("limit.exceeded %q", msgs)
	}
}

// TestWordDeepHostile: a document nested about a million elements deep,
// in each of the ways the reader reads elements inside one another, is
// read in memory that does not grow with the depth and without the
// reader's recursion growing with it, which would end the process: its
// text is read, and each reading stays under a ceiling.
func TestWordDeepHostile(t *testing.T) {
	if testing.Short() {
		t.Skip("builds documents of a million elements")
	}
	const elements = 1_000_000
	cases := []struct {
		name        string
		open, close string
		per         int // elements per level
		inner       string
		bound       string // the start of the warning of the reader's own bound, if one is reached
	}{
		{"tables", `<w:tbl><w:tr><w:tc>`, `</w:tc></w:tr></w:tbl>`, 3, `<w:p><w:r><w:t>Inmost</w:t></w:r></w:p>`, "tables nested more than 64 deep"},
		{"text boxes", `<w:p><w:r><w:pict><v:shape><v:textbox><w:txbxContent>`, `</w:txbxContent></v:textbox></v:shape></w:pict></w:r></w:p>`, 6, `<w:p><w:r><w:t>Inmost</w:t></w:r></w:p>`, "text boxes nested more than 64 deep"},
		{"rubies", `<w:r><w:ruby><w:rubyBase>`, `</w:rubyBase></w:ruby></w:r>`, 3, `<w:r><w:t>Inmost</w:t></w:r>`, "rubies nested more than 64 deep"},
		{"content controls", `<w:sdt><w:sdtContent>`, `</w:sdtContent></w:sdt>`, 2, `<w:p><w:r><w:t>Inmost</w:t></w:r></w:p>`, ""},
		{"alternate content", `<mc:AlternateContent><mc:Choice Requires="w14">`, `</mc:Choice></mc:AlternateContent>`, 2, `<w:p><w:r><w:t>Inmost</w:t></w:r></w:p>`, "alternate content nested more than 64 deep"},
		{"hyperlinks", `<w:hyperlink w:anchor="a">`, `</w:hyperlink>`, 1, `<w:r><w:t>Inmost</w:t></w:r>`, ""},
		{"equation", `<m:d><m:e>`, `</m:e></m:d>`, 2, `<m:r><m:t>Inmost</m:t></m:r>`, "elements of an equation inside 512 or more"},
		{"drawing groups", `<wpg:grpSp>`, `</wpg:grpSp>`, 1, `<wps:wsp><wps:txbx><w:txbxContent><w:p><w:r><w:t>Inmost</w:t></w:r></w:p></w:txbxContent></wps:txbx></wps:wsp>`, ""},
		{"hidden VML groups", `<v:group style="visibility:hidden">`, `</v:group>`, 1, `<v:shape><v:textbox><w:txbxContent><w:p><w:r><w:t>Inmost</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape>`, ""},
		{"text box tables", `<w:tbl><w:tr><w:tc><w:p><w:r><w:pict><v:shape><v:textbox><w:txbxContent>`, `</w:txbxContent></v:textbox></v:shape></w:pict></w:r></w:p></w:tc></w:tr></w:tbl>`, 9, `<w:p><w:r><w:t>Inmost</w:t></w:r></w:p>`, "tables nested more than 64 deep"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			levels := elements / c.per
			body := strings.Repeat(c.open, levels) + c.inner + strings.Repeat(c.close, levels)
			switch c.name {
			case "rubies", "hyperlinks":
				body = `<w:p>` + body + `</w:p>`
			case "equation":
				body = `<w:p><m:oMath>` + body + `</m:oMath></w:p>`
			case "drawing groups":
				body = `<w:p><w:r><w:drawing><wp:anchor><a:graphic><a:graphicData><wpg:wgp>` + body + `</wpg:wgp></a:graphicData></a:graphic></wp:anchor></w:drawing></w:r></w:p>`
			case "hidden VML groups":
				body = `<w:p><w:r><w:pict>` + body + `</w:pict></w:r></w:p>`
			}
			data := ooxmltest.Docx(ooxmltest.Para("Before") + body + ooxmltest.Para("After")).Bytes()
			body = ""
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			var doc *gofastcore.Document
			var err error
			within(t, 2*time.Minute, c.name, func() { doc, err = extract(t, data, nil) })
			runtime.ReadMemStats(&after)
			if err != nil {
				t.Fatal(err)
			}
			// All that the reading allocated, garbage too, bounds what
			// it held at once. 16 MiB is over five times what the case
			// that allocates most takes (3 MB), and under what keeping
			// some 24 bytes for each level open takes at these depths:
			// the alternate content open, kept for every level before it
			// was bounded, took 68 MB here, and each hidden VML group's
			// style, split into strings, 39 MB.
			// The race detector allocates too (its allocator does not
			// pack small objects together), so the ceiling holds
			// without it.
			const ceiling = 16 << 20
			alloc := after.TotalAlloc - before.TotalAlloc
			if alloc > ceiling && !underRace {
				t.Errorf("reading it allocated %d MB", alloc>>20)
			}
			t.Logf("%d levels, %d KB compressed: %d MB allocated", levels, len(data)>>10, alloc>>20)
			text := doc.Text()
			if w := inOrder(text, []string{"Before", "Inmost", "After"}); w != "" {
				t.Errorf("%q not read: %.200q", w, text)
			}
			msgs := strings.Join(limitMessages(doc), "|")
			if !strings.Contains(msgs, "elements nested too deep read without their end tags matched") || !strings.Contains(msgs, c.bound) {
				t.Errorf("limit.exceeded %q, want the scanner's and %q", msgs, c.bound)
			}
			if c.name == "hidden VML groups" {
				for _, b := range doc.Parts[0].Blocks {
					if b.Text == "Inmost" && b.Display&gofastcore.DisplayHidden == 0 {
						t.Errorf("the text box in the hidden groups is not hidden")
					}
				}
			}
		})
	}
}
