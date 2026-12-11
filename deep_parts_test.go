package gofastooxml_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// What the parts other than a Word document's (D19) nest deeper than the
// scanner's bound (512): sheets, shared strings, comments and drawings of
// a workbook, slides, notes, layouts and masters, charts, diagrams,
// SpreadsheetML 2003 (whose text was read before, as part of the cell's
// value) and Word 2003 XML. Each build gives a file whose text "Inmost"
// is nested levels deep in the way named, between "Before" and "After"
// where the part has an order.

const mcNS = ` xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`

// deepPart is a way of nesting a part's text.
type deepPart struct {
	name string
	// open and close are one level; per is the elements in one.
	open, close string
	per         int
	// build gives the file with the levels (open...close, n deep)
	// around the inmost text.
	build func(levels string) []byte
	// inmost is what the levels hold; "" for a paragraph or run of
	// the text "Inmost" as the part writes them.
	inmost string
	// ordered says the text comes as "Before", "Inmost", "After" in the
	// document's text; otherwise "Inmost" is looked for in all it gives
	// (a master's text is the furniture of the slides).
	ordered bool
	// bound is the start of the warning of the reader's own bound, on
	// the part, that the nesting reaches at 600 levels; "" for none.
	bound string
}

// deepParts are the ways of nesting the text of each part.
func deepParts() []deepPart {
	xlDrawing := func(inner string) []byte {
		anchor := `<xdr:twoCellAnchor><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
			`<xdr:to><xdr:col>3</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>3</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>`
		pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "Before")), Extra: `<drawing r:id="rId1"/>`})
		pkg.Rel(firstSheet, relBase+"drawing", "../drawings/drawing1.xml")
		pkg.Add("xl/drawings/drawing1.xml", ctDrawing, drawingHeader+anchor+inner+`<xdr:clientData/></xdr:twoCellAnchor></xdr:wsDr>`)
		return pkg.Bytes()
	}
	xlShape := func(p string) string {
		return `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="5" name="S"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr/><xdr:txBody><a:bodyPr/>` + p + `</xdr:txBody></xdr:sp>`
	}
	inmostRun := `<a:r><a:t>Inmost</a:t></a:r>`
	slide := func(shapes string) []byte {
		return deck(ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Before"))) + shapes + box(4, 10, 300, 100, 40, "", dpara("", plain("After")))}).Bytes()
	}
	inmostBox := box(3, 10, 100, 100, 40, "", dpara("", plain("Inmost")))
	pgroup := `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="9" name="g"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`
	alt := `<mc:AlternateContent><mc:Choice Requires="p14">`
	altEnd := `</mc:Choice></mc:AlternateContent>`
	chart := func(rich string) []byte {
		pkg := deck(ooxmltest.Slide{Shapes: frame(3, 50, 60, 300, 200, chartURI, `<c:chart`+chartNS+` r:id="rId2"/>`)})
		xml := strings.Replace(strings.Replace(quarterly, `<c:chartSpace`, `<c:chartSpace`+mcNS, 1), `<a:r><a:t>Sales</a:t></a:r>`, rich, 1)
		withChart(pkg, "ppt/slides/slide1.xml", "ppt", xml, nil)
		return pkg.Bytes()
	}
	return []deepPart{
		{name: "inline string", open: `<r>`, close: `</r>`, per: 1, inmost: `<t>Inmost</t>`, ordered: true, build: func(levels string) []byte {
			return ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "Before")) + `<row r="2"><c r="A2" t="inlineStr"><is>` + levels + `</is></c></row>` + xlRow(3, xlStr("A3", "After"))}).Bytes()
		}},
		{name: "shared string", open: `<r>`, close: `</r>`, per: 1, inmost: `<t>Inmost</t>`, ordered: true, build: func(levels string) []byte {
			return ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "Before")) + `<row r="2"><c r="A2" t="s"><v>0</v></c></row>` + xlRow(3, xlStr("A3", "After"))}).
				WithSharedStrings("").Add("xl/sharedStrings.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml",
				`<sst xmlns="`+ooxmltest.NSSheet+`" count="1" uniqueCount="1"><si>`+levels+`</si></sst>`).Bytes()
		}},
		{name: "comment", open: `<r>`, close: `</r>`, per: 1, inmost: `<t>Inmost</t>`, build: func(levels string) []byte {
			pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "C", Data: xlRow(1, xlStr("A1", "Before"))})
			pkg.Rel(firstSheet, relBase+"comments", "../comments1.xml")
			pkg.Add("xl/comments1.xml", ctComments, `<comments xmlns="`+ooxmltest.NSSheet+`"><authors><author>Ada</author></authors><commentList>`+
				`<comment ref="A1" authorId="0"><text>`+levels+`</text></comment></commentList></comments>`)
			return pkg.Bytes()
		}},
		{name: "sheet drawing groups", open: `<xdr:grpSp><xdr:nvGrpSpPr><xdr:cNvPr id="4" name="G"/><xdr:cNvGrpSpPr/></xdr:nvGrpSpPr><xdr:grpSpPr/>`, close: `</xdr:grpSp>`, per: 1,
			inmost: xlShape(`<a:p>` + inmostRun + `</a:p>`), build: xlDrawing},
		{name: "sheet drawing alternate content in a paragraph", open: alt, close: altEnd, per: 2, inmost: inmostRun, build: func(levels string) []byte {
			return xlDrawing(xlShape(`<a:p>` + levels + `</a:p>`))
		}},
		{name: "slide groups", open: pgroup, close: `</p:grpSp>`, per: 1, inmost: inmostBox, ordered: true, build: slide,
			bound: "groups and alternate content nested deeper than 512 elements were read without recursion"},
		{name: "slide alternate content", open: alt, close: altEnd, per: 2, inmost: inmostBox, ordered: true, build: slide,
			bound: "groups and alternate content nested deeper than 512 elements were read without recursion"},
		{name: "slide alternate content in a paragraph", open: alt, close: altEnd, per: 2, inmost: plain("Inmost"), ordered: true, build: func(levels string) []byte {
			return slide(box(3, 10, 100, 100, 40, "", `<a:p>`+levels+`</a:p>`))
		}},
		{name: "notes groups", open: pgroup, close: `</p:grpSp>`, per: 1, inmost: inmostBox, build: func(levels string) []byte {
			return deck(ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Before"))), Notes: levels}).Bytes()
		}, bound: "groups and alternate content nested deeper than 512 elements were read without recursion"},
		{name: "layout groups", open: pgroup, close: `</p:grpSp>`, per: 1, inmost: inmostBox, build: func(levels string) []byte {
			return deck(ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Before")))}).Layout("", levels, "").Bytes()
		}, bound: "groups and alternate content nested deeper than 512 elements were read without recursion"},
		{name: "master groups", open: pgroup, close: `</p:grpSp>`, per: 1, inmost: inmostBox, build: func(levels string) []byte {
			return deck(ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Before")))}).Master("", levels, "", "").Bytes()
		}, bound: "groups and alternate content nested deeper than 512 elements were read without recursion"},
		{name: "chart title", open: alt, close: altEnd, per: 2, inmost: inmostRun, build: chart},
		{name: "diagram data", open: alt, close: altEnd, per: 2, inmost: inmostRun, build: func(levels string) []byte {
			pkg := deck(ooxmltest.Slide{Shapes: frame(3, 100, 50, 300, 200, diagramURI, `<dgm:relIds`+dgmNS+` r:dm="rId2" r:lo="rId9" r:qs="rId9" r:cs="rId9"/>`)})
			model, _ := smartArt("")
			pkg.Rel("ppt/slides/slide1.xml", relDiagramData, "../diagrams/data1.xml")
			pkg.Add("ppt/diagrams/data1.xml", ctDiagramData, strings.Replace(strings.Replace(model, `<dgm:dataModel`, `<dgm:dataModel`+mcNS, 1), `<a:r><a:t>Plan</a:t></a:r>`, levels, 1))
			return pkg.Bytes()
		}},
		{name: "SpreadsheetML 2003 cell", open: `<html:B>`, close: `</html:B>`, per: 1, inmost: `Inmost`, ordered: true, build: func(levels string) []byte {
			return ssBook(`<Worksheet ss:Name="S"><Table><Row><Cell><Data ss:Type="String">Before</Data></Cell></Row><Row><Cell><Data ss:Type="String">` + levels +
				`</Data></Cell></Row><Row><Cell><Data ss:Type="String">After</Data></Cell></Row></Table></Worksheet>`)
		}},
		{name: "SpreadsheetML 2003 comment", open: `<html:Font html:Color="#000000">`, close: `</html:Font>`, per: 1, inmost: `Inmost`, build: func(levels string) []byte {
			return ssBook(`<Worksheet ss:Name="S"><Table><Row><Cell><Data ss:Type="String">Before</Data><Comment ss:Author="Ada"><ss:Data>` + levels +
				`</ss:Data></Comment></Cell></Row></Table></Worksheet>`)
		}},
		{name: "Word 2003 smart tags", open: `<st1:place>`, close: `</st1:place>`, per: 1, inmost: wpara("Inmost"), ordered: true, build: deepWord2003},
		{name: "Word 2003 tables", open: `<w:tbl><w:tr><w:tc>`, close: `</w:tc></w:tr></w:tbl>`, per: 3, inmost: wpara("Inmost"), ordered: true, build: deepWord2003,
			bound: "tables nested more than 64 deep"},
		{name: "Word 2003 links", open: `<w:hlink w:bookmark="a">`, close: `</w:hlink>`, per: 1, inmost: `<w:r><w:t>Inmost</w:t></w:r>`, ordered: true, build: func(levels string) []byte {
			return deepWord2003(`<w:p>` + levels + `</w:p>`)
		}},
		{name: "Word 2003 insertions", open: `<aml:annotation aml:id="0" w:type="Word.Insertion" aml:author="Ann"><aml:content>`, close: `</aml:content></aml:annotation>`, per: 2,
			inmost: `<w:r><w:t>Inmost</w:t></w:r>`, ordered: true, build: func(levels string) []byte {
				return deepWord2003(`<w:p>` + levels + `</w:p>`)
			}},
	}
}

// deepWord2003 is a Word 2003 XML document whose body holds body between
// paragraphs "Before" and "After".
func deepWord2003(body string) []byte {
	return wordDoc("", wpara("Before")+body+wpara("After"))
}

// levels gives the levels of a way of nesting, n deep, around its inmost
// text.
func (c deepPart) levels(n int) string {
	return strings.Repeat(c.open, n) + c.inmost + strings.Repeat(c.close, n)
}

// unread says what of the text of the way of nesting doc does not give,
// or "".
func (c deepPart) unread(doc *gofastcore.Document) string {
	if !c.ordered {
		out, err := json.Marshal(doc)
		if err != nil || !bytes.Contains(out, []byte(`"Inmost"`)) {
			return fmt.Sprintf("\"Inmost\" not read (%v)", err)
		}
		return ""
	}
	text := doc.Text()
	if w := inOrder(text, []string{"Before", "Inmost", "After"}); w != "" {
		return fmt.Sprintf("%q not read: %.300q", w, text)
	}
	return ""
}

// TestDeepParts: in every part, text nested deeper than the scanner's
// bound is read, and the elements past it are counted in the scanner's
// limit.exceeded on the document; where a reader of its own bounds what
// it reads inside one another, past it the part says so. Before, the
// elements past the scanner's bound were read as part of their ancestor
// (FlattenDeep), and the text in them was lost: each case fails on the
// main branch. Nesting short of the bound reads as before, with no
// warning.
func TestDeepParts(t *testing.T) {
	for _, c := range deepParts() {
		t.Run(c.name, func(t *testing.T) {
			for _, n := range []int{30, 600} {
				doc, err := extract(t, c.build(c.levels(n)), nil)
				if err != nil {
					t.Fatal(err)
				}
				ooxmltest.CheckDocument(t, doc)
				if w := c.unread(doc); w != "" {
					t.Errorf("%d levels: %s", n, w)
				}
				var limits []string
				for _, w := range doc.AllWarnings() {
					switch w.Code {
					case gofastcore.WarnLimitExceeded, gofastcore.WarnPartFailed, gofastcore.WarnInputStreamDamaged:
						limits = append(limits, string(w.Code)+" "+w.Severity.String()+" "+w.Message)
					}
				}
				got := strings.Join(limits, "|")
				switch {
				case n < 512 && got != "":
					t.Errorf("%d levels: %q", n, got)
				case n > 512 && (!strings.Contains(got, "limit.exceeded error bounds of the XML scanner reached: ") ||
					!strings.Contains(got, " elements nested too deep read without their end tags matched to their start tags") ||
					!strings.Contains(got, c.bound) || len(limits) != 1+map[bool]int{true: 0, false: 1}[c.bound == ""]):
					t.Errorf("%d levels: %q, want the scanner's and %q", n, got, c.bound)
				}
			}
		})
	}
}

// TestDeepPartsHostile: a part nested a million elements deep, in each
// of the ways of TestDeepParts, is read without the recursion of a reader
// growing with the depth, which would end the process, and its text is
// read. What reading it allocates, garbage too, bounds what it held at
// once: no more than 16 MB, or than reading the same elements side by
// side, not nested, allocates (a string's runs are kept, one by one,
// however they nest), with an eighth to spare. Word 2003 XML is
// translated into the parts of a document of today before it is read
// (internal/wordml): the translation writes the elements it copies, and
// keeps the names of those open; the index of a file of one XML
// (internal/xmlindex) keeps the names of the elements open in what it
// passes over. Both keep a run of one name open inside one another as
// one, but elements of names that alternate each take some bytes: the
// memory of a file of one XML grows with the file, and may reach 16
// bytes for each byte of it. It runs without the race detector, as
// TestLargeFileBudgets does: the detector's allocator does not pack small
// objects together, and under it the 38 readings of a million elements
// take minutes.
func TestDeepPartsHostile(t *testing.T) {
	if underRace || testing.Short() {
		t.Skip("builds files of a million elements, read without the race detector")
	}
	const elements = 1_000_000
	for _, c := range deepParts() {
		t.Run(c.name, func(t *testing.T) {
			levels := elements / c.per
			read := func(data []byte) (*gofastcore.Document, uint64) {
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
				return doc, after.TotalAlloc - before.TotalAlloc
			}
			data := c.build(c.levels(levels))
			doc, alloc := read(data)
			_, flat := read(c.build(strings.Repeat(c.open+c.close, levels) + c.inmost))
			t.Logf("%d levels, %d KB: %d MB allocated; side by side %d MB", levels, len(data)>>10, alloc>>20, flat>>20)
			ceiling := max(16<<20, flat+flat/8)
			if strings.HasPrefix(c.name, "Word 2003") || strings.HasPrefix(c.name, "SpreadsheetML 2003") {
				ceiling = max(ceiling, 16*uint64(len(data)))
			}
			if alloc > ceiling {
				t.Errorf("reading it allocated %d MB, more than %d MB", alloc>>20, ceiling>>20)
			}
			if w := c.unread(doc); w != "" {
				t.Error(w)
			}
		})
	}
}
