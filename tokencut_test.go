package gofastooxml_test

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// longValue stands in a part for an attribute value of longValueBytes,
// which withLongValue streams into the archive.
const (
	longValue      = "@LONG-VALUE@"
	longValueBytes = 20 << 20
)

// cutMessage is the warning of one tag longer than the scanner's token
// limit (16 MiB), cut there.
const cutMessage = "bounds of the XML scanner reached: 1 tag longer than the token limit cut"

// withLongValue returns p as a zip archive in which the part that holds
// longValue has, in its place, longValueBytes of "A", deflated as it is
// written: the 20 MiB value is never held.
func withLongValue(t *testing.T, p *ooxmltest.Package) []byte {
	t.Helper()
	data := p.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var members []limittest.Member
	found := false
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		head, tail, ok := bytes.Cut(b, []byte(longValue))
		if !ok {
			members = append(members, limittest.Member{Name: f.Name, Data: b})
			continue
		}
		found = true
		body := bytes.Repeat([]byte("A"), 64<<10)
		members = append(members, limittest.Member{Name: f.Name, Big: &limittest.Repeat{Head: head, Body: body, Tail: tail, Count: longValueBytes / int64(len(body))}})
	}
	if !found {
		t.Fatal("no part holds the long value")
	}
	return limittest.Zip(members...)
}

// TestTagLongerThanTheTokenLimit: a tag longer than the scanner's token
// limit (an attribute value of 20 MiB) is cut there and counted, in the
// one limit.exceeded the scanners' bounds raise on the document, and the
// part is read on: the element the tag starts, what it holds and what
// follows it are read. Up to go-fast-core v0.6.2 the scanner ended the
// part there (xmlscan.ErrTokenTooLarge), and everything from that tag on
// was lost, with "the document body is cut off" (or the sheet, or the
// slide).
func TestTagLongerThanTheTokenLimit(t *testing.T) {
	expect := func(t *testing.T, doc *gofastcore.Document) {
		t.Helper()
		var got []string
		for _, w := range doc.AllWarnings() {
			if w.Code == gofastcore.WarnLimitExceeded || w.Code == gofastcore.WarnPartFailed {
				got = append(got, string(w.Code)+" "+w.Severity.String()+" "+w.Message)
			}
		}
		want := []string{"limit.exceeded error " + cutMessage}
		if strings.Join(got, "|") != strings.Join(want, "|") || len(doc.Warnings) == 0 {
			t.Errorf("warnings %q, want %q on the document", got, want)
		}
	}
	read := func(t *testing.T, data []byte) *gofastcore.Document {
		t.Helper()
		doc, err := extract(t, data, nil)
		if err != nil {
			t.Fatal(err)
		}
		ooxmltest.CheckDocument(t, doc)
		return doc
	}

	t.Run("docx", func(t *testing.T) {
		body := ooxmltest.Para("Before") + `<w:p><w:r><w:t xml:space="preserve">Held </w:t></w:r><w:r w:rsidR="` + longValue + `"><w:t>here</w:t></w:r></w:p>` +
			ooxmltest.Para("After")
		doc := read(t, withLongValue(t, ooxmltest.Docx(body)))
		expectBlocks(t, doc, `paragraph "Before"`, `paragraph "Held here"`, `paragraph "After"`)
		expect(t, doc)
	})

	t.Run("xlsx", func(t *testing.T) {
		rows := xlRow(1, xlStr("A1", "Before")) + `<row r="2"><c r="A2" t="inlineStr" x="` + longValue + `"><is><t>Held</t></is></c>` + xlStr("B2", "here") + `</row>` +
			xlRow(3, xlStr("A3", "After"))
		doc := read(t, withLongValue(t, ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: rows})))
		expectSheets(t, doc, `sheet 1 "S"`, `  table A1:B3 inferred [["Before" ""] ["Held" "here"] ["After" ""]]`)
		expect(t, doc)
	})

	t.Run("pptx", func(t *testing.T) {
		shapes := box(2, 10, 10, 100, 40, "", dpara("", plain("Before"))) +
			box(3, 10, 60, 100, 40, "", dpara("", plain("Held "), drun(` x="`+longValue+`"`, "", "here"))) +
			box(4, 10, 110, 100, 40, "", dpara("", plain("After")))
		doc := read(t, withLongValue(t, deck(ooxmltest.Slide{Shapes: shapes})))
		expectSlides(t, doc, `slide 1 ""`, `  paragraph "Before"`, `  paragraph "Held here"`, `  paragraph "After"`)
		expect(t, doc)
	})
}
