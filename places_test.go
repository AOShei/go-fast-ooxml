package gofastooxml_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// Every block of a Word document records its location: the bytes of its
// element in its member, the body's members named by Part.Path, a
// footnote's or a header's by Loc.Path; a table's rows each theirs. The
// pages of Word's last layout are given where its marks agree with the
// page count it stored, and not where they do not.
func TestWordPlaces(t *testing.T) {
	body := `<w:p><w:r><w:t>First page.</w:t></w:r><w:r><w:footnoteReference w:id="1"/></w:r></w:p>` +
		`<w:p><w:r><w:lastRenderedPageBreak/><w:t>Second page.</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p><w:r><w:t>A2</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`
	build := func(pages int) (*ooxmltest.Package, []byte) {
		p := ooxmltest.Docx(body)
		p.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
			`<w:footnote w:id="1"><w:p><w:r><w:t>A note.</w:t></w:r></w:p></w:footnote>`)
		p.WithApp("<Pages>" + string(rune('0'+pages)) + "</Pages>")
		return p, p.Bytes()
	}
	pkg, data := build(2)
	doc, err := extract(t, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	part := doc.Parts[0]
	if part.Path != "word/document.xml" {
		t.Fatalf("part path %q", part.Path)
	}
	member := func(name string) string {
		b, err := pkg.Part(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	at := func(l gofastcore.Location) string {
		name := l.Path
		if name == "" {
			name = part.Path
		}
		m := member(name)
		if l.Offset < 0 || l.Offset+l.Length > int64(len(m)) {
			return "out of range"
		}
		return m[l.Offset : l.Offset+l.Length]
	}
	want := map[string]struct {
		prefix string
		page   int
		path   string
	}{
		"First page.":  {`<w:p><w:r><w:t>First page.`, 1, ""},
		"A note.":      {`<w:footnote w:id="1">`, 0, "word/footnotes.xml"},
		"Second page.": {`<w:p><w:r><w:lastRenderedPageBreak/>`, 2, ""},
	}
	for _, b := range part.Blocks {
		if b.Kind == gofastcore.KindTable {
			if got := at(b.Loc); !strings.HasPrefix(got, "<w:tbl>") || !strings.HasSuffix(got, "</w:tbl>") || b.Loc.Page != 2 {
				t.Errorf("table at %q, page %d", got, b.Loc.Page)
			}
			for i, l := range b.Table.RowLocs {
				if got := at(l); !strings.HasPrefix(got, "<w:tr>") || !strings.HasSuffix(got, "</w:tr>") || !strings.Contains(got, []string{"A1", "A2"}[i]) || l.Page != 2 {
					t.Errorf("row %d at %q, page %d", i, got, l.Page)
				}
			}
			continue
		}
		w, ok := want[b.Text]
		if !ok {
			t.Errorf("block %q not expected", b.Text)
			continue
		}
		got := at(b.Loc)
		if !strings.HasPrefix(got, w.prefix) || b.Loc.Page != w.page || b.Loc.Path != w.path {
			t.Errorf("%q: at %q, page %d, path %q", b.Text, got, b.Loc.Page, b.Loc.Path)
		}
		if b.Kind == gofastcore.KindParagraph && !strings.HasSuffix(got, "</w:p>") {
			t.Errorf("%q does not end with its paragraph: %q", b.Text, got)
		}
	}
	// Three pages stored, two laid out by the marks: no page is given.
	_, data = build(3)
	doc, err = extract(t, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range doc.Parts[0].Blocks {
		if b.Loc.Page != 0 {
			t.Errorf("%q has page %d though the marks do not agree with the count", b.Text, b.Loc.Page)
		}
	}
}

// A Word document's places name each member as the archive writes it,
// with its own capitals, so that a reader can open it by that name: the
// body's Part.Path and a footnote's Loc.Path. Part names are matched
// without regard to case, and were given in lower case before.
func TestWordPlacesNameMembersAsWritten(t *testing.T) {
	p := ooxmltest.NewPackage()
	p.Rel("", ooxmltest.RelOfficeDoc, "Word/Document.xml")
	p.Add("Word/Document.xml", ooxmltest.CTDocument, `<w:document`+ooxmltest.WordNS+`><w:body>`+
		`<w:p><w:r><w:t>Text.</w:t></w:r><w:r><w:footnoteReference w:id="1"/></w:r></w:p><w:sectPr/></w:body></w:document>`)
	p.Rel("Word/Document.xml", ooxmltest.RelFootnotes, "FootNotes.xml")
	p.Add("Word/FootNotes.xml", ooxmltest.CTFootnotes, `<w:footnotes`+ooxmltest.WordNS+`><w:footnote w:id="1"><w:p><w:r><w:t>A note.</w:t></w:r></w:p></w:footnote></w:footnotes>`)
	doc, err := extract(t, p.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	part := doc.Parts[0]
	if part.Path != "Word/Document.xml" {
		t.Errorf("part path %q", part.Path)
	}
	var note *gofastcore.Block
	for i := range part.Blocks {
		if part.Blocks[i].Text == "A note." {
			note = &part.Blocks[i]
		}
	}
	if note == nil || note.Loc.Path != "Word/FootNotes.xml" {
		t.Fatalf("footnote %+v", note)
	}
	data, _ := p.Part("Word/FootNotes.xml")
	if at := string(data[note.Loc.Offset : note.Loc.Offset+note.Loc.Length]); !strings.HasPrefix(at, `<w:footnote w:id="1">`) {
		t.Errorf("footnote at %q", at)
	}
}
