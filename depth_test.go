package gofastooxml_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// TestDeepNesting: elements nested deeper than the scanner's bound (512)
// are counted in the one limit.exceeded the scanners' bounds raise, and
// the part is read on. Before, the part ended there ("the document body
// is cut off") and everything after the deep element was lost. In the
// parts of a Word document that hold paragraphs they are read as tokens,
// with their names (xmlscan's DeepNames), and the text in them is read;
// elsewhere they are read as part of their ancestor (FlattenDeep), and
// text in an element the reader reads is left out.
func TestDeepNesting(t *testing.T) {
	// expect checks the blocks' warnings: one limit.exceeded at error on
	// the document, the count of the elements encoding/xml finds deeper
	// than 512 in the part, worded by message, and nothing on the parts.
	expect := func(t *testing.T, doc *gofastcore.Document, data []byte, part string, message func(int) string) {
		t.Helper()
		var got []string
		for _, w := range doc.AllWarnings() {
			if w.Code == gofastcore.WarnLimitExceeded || w.Code == gofastcore.WarnPartFailed {
				got = append(got, string(w.Code)+" "+w.Severity.String()+" "+w.Message)
			}
		}
		n := deeperThan(t, data, part, 512)
		want := []string{"limit.exceeded error " + message(n)}
		if n == 0 || strings.Join(got, "|") != strings.Join(want, "|") || len(doc.Warnings) == 0 {
			t.Errorf("warnings %q, want %q on the document", got, want)
		}
	}

	// A paragraph in 300 content controls, 600 elements: w:document and
	// w:body are two levels, so 510 are elements kept on the scanner's
	// stack and 90 are past it, with the paragraph, its run and its w:t,
	// which are read: the paragraph is read, and the elements counted.
	sdt := ooxmltest.Para("Before") + strings.Repeat(`<w:sdt><w:sdtContent>`, 300) + ooxmltest.Para("Deep") +
		strings.Repeat(`</w:sdtContent></w:sdt>`, 300) + ooxmltest.Para("After")
	data := ooxmltest.Docx(sdt).Bytes()
	doc := word(t, ooxmltest.Docx(sdt), nil)
	expectBlocks(t, doc, `paragraph "Before"`, `paragraph "Deep"`, `paragraph "After"`)
	expect(t, doc, data, "word/document.xml", deepNamedMessage)
	if n := deeperThan(t, data, "word/document.xml", 512); n != 90+3 {
		t.Errorf("%d elements deeper than 512, want 93", n)
	}

	// A run in 600 smart tags inside a paragraph: the paragraph is read
	// whole, the deep run's text in its place (with no space before
	// "end", as the file writes it).
	smart := ooxmltest.Para("Before") + `<w:p><w:r><w:t xml:space="preserve">Start </w:t></w:r>` + strings.Repeat(`<w:smartTag w:uri="u" w:element="e">`, 600) +
		`<w:r><w:t>deep</w:t></w:r>` + strings.Repeat(`</w:smartTag>`, 600) + `<w:r><w:t>end</w:t></w:r></w:p>` + ooxmltest.Para("After")
	data = ooxmltest.Docx(smart).Bytes()
	doc = word(t, ooxmltest.Docx(smart), nil)
	expectBlocks(t, doc, `paragraph "Before"`, `paragraph "Start deepend"`, `paragraph "After"`)
	expect(t, doc, data, "word/document.xml", deepNamedMessage)

	// Nesting at the bound and no deeper is read whole, with no warning.
	atBound := strings.Repeat(`<w:sdt><w:sdtContent>`, 253) + ooxmltest.Para("Deep") + strings.Repeat(`</w:sdtContent></w:sdt>`, 253) + ooxmltest.Para("After")
	if n := deeperThan(t, ooxmltest.Docx(atBound).Bytes(), "word/document.xml", 512); n != 0 {
		t.Fatalf("%d elements deeper than 512", n)
	}
	doc = word(t, ooxmltest.Docx(atBound), nil)
	expectBlocks(t, doc, `paragraph "Deep"`, `paragraph "After"`)
	for _, w := range doc.AllWarnings() {
		if w.Code == gofastcore.WarnLimitExceeded || w.Code == gofastcore.WarnPartFailed {
			t.Errorf("at the bound: %s %q", w.Code, w.Message)
		}
	}

	// A sheet: deep elements inside a cell; the cell's value and the rows
	// after it are read.
	deep := strings.Repeat(`<extLst>`, 600) + strings.Repeat(`</extLst>`, 600)
	rows := xlRow(1, xlStr("A1", "Before")) + `<row r="2">` + xlStr("A2", "Cell") + `<c r="B2">` + deep + `<v>7</v></c></row>` + xlRow(3, xlStr("A3", "After"))
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: rows})
	doc = excel(t, pkg, nil)
	expectSheets(t, doc, `sheet 1 "S"`, `  table A1:B3 inferred [["Before" ""] ["Cell" "7"] ["After" ""]]`)
	expect(t, doc, pkg.Bytes(), "xl/worksheets/sheet1.xml", deepMessage)
}

// deeperThan counts the elements of a part nested deeper than max, as
// encoding/xml reads the part, with no bound on nesting: what the scanner
// reads as part of their ancestor.
func deeperThan(t *testing.T, pkg []byte, name string, max int) int {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := zr.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := xml.NewDecoder(f)
	depth, n := 0, 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return n
		}
		if err != nil {
			t.Fatal(err)
		}
		switch tok.(type) {
		case xml.StartElement:
			if depth++; depth > max {
				n++
			}
		case xml.EndElement:
			depth--
		}
	}
}

// deepMessage is the warning of n elements nested too deep read as part
// of their ancestor.
func deepMessage(n int) string {
	return "bounds of the XML scanner reached: " + strconv.Itoa(n) + " elements nested too deep read as part of their ancestor"
}

// deepNamedMessage is the warning of n elements nested too deep read as
// tokens with their names (DeepNames).
func deepNamedMessage(n int) string {
	return "bounds of the XML scanner reached: " + strconv.Itoa(n) + " elements nested too deep read without their end tags matched to their start tags"
}
