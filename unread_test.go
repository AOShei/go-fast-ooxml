package gofastooxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

const (
	ctChartShapes = "application/vnd.openxmlformats-officedocument.drawingml.chartshapes+xml"
	relChartUser  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/chartUserShapes"
	ctGlossary    = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.glossary+xml"
	relGlossary   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/glossaryDocument"
	ctTags        = "application/vnd.openxmlformats-officedocument.presentationml.tags+xml"
	relTags       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/tags"
)

// unreadMessages returns the messages of the document's
// input.unread_content warnings.
func unreadMessages(doc *gofastcore.Document) []string {
	var out []string
	for _, w := range doc.Warnings {
		if w.Code == gofastcore.WarnInputUnreadContent {
			out = append(out, w.Message)
		}
	}
	return out
}

func expectUnread(t *testing.T, doc *gofastcore.Document, want ...string) {
	t.Helper()
	if got := unreadMessages(doc); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("input.unread_content: %q, want %q", got, want)
	}
}

// labelledChart is the quarterly chart with data labels on its first
// series, of which one has text of its own, and the shapes drawn on it
// in the part its relationship shapes names.
func labelledChart(shapes string) string {
	labels := `<c:dLbls>` +
		// Text of its own: read.
		`<c:dLbl><c:idx val="0"/><c:tx><c:rich><a:bodyPr/><a:p><a:r><a:t>Record high</a:t></a:r></a:p></c:rich></c:tx><c:showVal val="1"/></c:dLbl>` +
		// Text taken from a cell, and text that is all spaces: not read.
		`<c:dLbl><c:idx val="1"/><c:tx><c:strRef><c:f>Sheet1!$D$1</c:f><c:strCache><c:ptCount val="1"/><c:pt idx="0"><c:v>From a cell</c:v></c:pt></c:strCache></c:strRef></c:tx><c:showVal val="1"/></c:dLbl>` +
		`<c:dLbl><c:idx val="2"/><c:tx><c:rich><a:bodyPr/><a:p><a:r><a:t> </a:t></a:r></a:p></c:rich></c:tx></c:dLbl>` +
		// What every label of the series shows: not read.
		`<c:showVal val="1"/></c:dLbls>`
	xml := strings.Replace(quarterly, `<c:cat>`, labels+`<c:cat>`, 1)
	return strings.Replace(xml, `</c:chartSpace>`, `<c:userShapes r:id="`+shapes+`"/></c:chartSpace>`, 1)
}

// chartShapes is a part of shapes drawn on a chart: a text box, an arrow
// with no text, and a group of a text box with text and one of spaces.
// Two of them hold text.
const chartShapes = `<c:userShapes xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:cdr="http://schemas.openxmlformats.org/drawingml/2006/chartDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
	`<cdr:relSizeAnchor><cdr:from><cdr:x>0.1</cdr:x><cdr:y>0.8</cdr:y></cdr:from><cdr:to><cdr:x>0.5</cdr:x><cdr:y>0.9</cdr:y></cdr:to>` +
	`<cdr:sp macro="" textlink=""><cdr:nvSpPr><cdr:cNvPr id="2" name="TextBox 1"/><cdr:cNvSpPr txBox="1"/></cdr:nvSpPr><cdr:spPr/>` +
	`<cdr:txBody><a:bodyPr/><a:p><a:r><a:t>Source: survey</a:t></a:r></a:p></cdr:txBody></cdr:sp></cdr:relSizeAnchor>` +
	`<cdr:relSizeAnchor><cdr:from><cdr:x>0.2</cdr:x><cdr:y>0.2</cdr:y></cdr:from><cdr:to><cdr:x>0.3</cdr:x><cdr:y>0.3</cdr:y></cdr:to>` +
	`<cdr:sp macro="" textlink=""><cdr:nvSpPr><cdr:cNvPr id="3" name="Arrow 2"/><cdr:cNvSpPr/></cdr:nvSpPr><cdr:spPr><a:prstGeom prst="rightArrow"><a:avLst/></a:prstGeom></cdr:spPr></cdr:sp></cdr:relSizeAnchor>` +
	`<cdr:absSizeAnchor><cdr:from><cdr:x>0</cdr:x><cdr:y>0</cdr:y></cdr:from><cdr:ext cx="100" cy="100"/>` +
	`<cdr:grpSp><cdr:nvGrpSpPr><cdr:cNvPr id="4" name="Group 3"/><cdr:cNvGrpSpPr/></cdr:nvGrpSpPr><cdr:grpSpPr/>` +
	`<cdr:sp macro="" textlink=""><cdr:nvSpPr><cdr:cNvPr id="5" name="TextBox 4"/><cdr:cNvSpPr txBox="1"/></cdr:nvSpPr><cdr:spPr/><cdr:txBody><a:bodyPr/><a:p><a:r><a:t>Note</a:t></a:r></a:p></cdr:txBody></cdr:sp>` +
	`<cdr:sp macro="" textlink=""><cdr:nvSpPr><cdr:cNvPr id="6" name="TextBox 5"/><cdr:cNvSpPr txBox="1"/></cdr:nvSpPr><cdr:spPr/><cdr:txBody><a:bodyPr/><a:p><a:r><a:t>  </a:t></a:r></a:p></cdr:txBody></cdr:sp>` +
	`</cdr:grpSp></cdr:absSizeAnchor></c:userShapes>`

// withLabelledChart adds the labelled chart at dir/charts/chart1.xml,
// with its shapes at dir/drawings/drawing9.xml.
func withLabelledChart(pkg *ooxmltest.Package, dir string) {
	id := pkg.Rel(dir+"/charts/chart1.xml", relChartUser, "../drawings/drawing9.xml")
	pkg.Add(dir+"/charts/chart1.xml", ctChart, labelledChart(id))
	pkg.Add(dir+"/drawings/drawing9.xml", ctChartShapes, chartShapes)
}

// The data labels with text of their own and the text boxes drawn on a
// chart are read, a paragraph each after the chart's tables, in each of
// the three formats a chart is in; nothing is counted as not read. What
// the chart shows of its data is read as before.
func TestChartLabelsAndTextBoxes(t *testing.T) {
	t.Run("word", func(t *testing.T) {
		drawing := `<w:drawing><wp:inline><wp:extent cx="5486400" cy="3200400"/><wp:docPr id="1" name="Chart 7"/>` +
			`<a:graphic><a:graphicData uri="` + chartURI + `"><c:chart` + chartNS + ` r:id="rId1"/></a:graphicData></a:graphic></wp:inline></w:drawing>`
		pkg := ooxmltest.Docx(para(run(text("Before the chart.")) + run(drawing)))
		pkg.Rel("word/document.xml", relChart, "charts/chart1.xml")
		withLabelledChart(pkg, "word")
		doc := word(t, pkg, nil)
		expectBlocks(t, doc,
			`paragraph "Before the chart."`,
			`caption "Sales"`,
			`table chart=bar name=Chart 7 role=chart x_axis=Quarter header=1 [["" "North" "South"] ["Q1" "10" "7"] ["Q2" "12.5" "9"]]`,
			`paragraph "Record high"`,
			`paragraph "Source: survey"`,
			`paragraph "Note"`,
		)
		expectUnread(t, doc)
	})
	t.Run("excel", func(t *testing.T) {
		pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "cell")), Extra: `<drawing r:id="rId1"/>`})
		pkg.Rel(firstSheet, relBase+"drawing", "../drawings/drawing1.xml")
		pkg.Add("xl/drawings/drawing1.xml", ctDrawing, drawingHeader+`<xdr:absoluteAnchor><xdr:pos x="0" y="0"/><xdr:ext cx="8000000" cy="5000000"/>`+
			`<xdr:graphicFrame><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Chart 1"/></xdr:nvGraphicFramePr><a:graphic><a:graphicData><c:chart r:id="rId1"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:absoluteAnchor></xdr:wsDr>`)
		pkg.Rel("xl/drawings/drawing1.xml", relBase+"chart", "../charts/chart1.xml")
		withLabelledChart(pkg, "xl")
		doc := excel(t, pkg, nil)
		expectSheets(t, doc,
			`sheet 1 "S"`,
			`  table A1:A1 inferred [["cell"]]`,
			`  caption A1 "Sales"`,
			`  table A1 chart=bar name=Chart 1 role=chart x_axis=Quarter header=1 [["" "North" "South"] ["Q1" "10" "7"] ["Q2" "12.5" "9"]]`,
			`  paragraph A1 "Record high"`,
			`  paragraph A1 "Source: survey"`,
			`  paragraph A1 "Note"`,
		)
		expectUnread(t, doc)
	})
	t.Run("powerpoint", func(t *testing.T) {
		pkg := deck(ooxmltest.Slide{Shapes: frame(3, 50, 60, 300, 200, chartURI, `<c:chart`+chartNS+` r:id="rId2"/>`)})
		if id := pkg.Rel("ppt/slides/slide1.xml", relChart, "../charts/chart1.xml"); id != "rId2" {
			t.Fatalf("relationship %s", id)
		}
		withLabelledChart(pkg, "ppt")
		doc := powerpoint(t, pkg, nil)
		if text := doc.Text(); !strings.Contains(text, "North") || !strings.Contains(text, "Record high") || !strings.Contains(text, "Source: survey") {
			t.Errorf("text: %q", text)
		}
		expectUnread(t, doc)
	})
	t.Run("damaged shapes", func(t *testing.T) {
		// The part of the shapes breaks off: what was read of it is
		// given, and the part is said to be damaged.
		pkg := deck(ooxmltest.Slide{Shapes: frame(3, 50, 60, 300, 200, chartURI, `<c:chart`+chartNS+` r:id="rId2"/>`)})
		pkg.Rel("ppt/slides/slide1.xml", relChart, "../charts/chart1.xml")
		withLabelledChart(pkg, "ppt")
		pkg.Add("ppt/drawings/drawing9.xml", ctChartShapes, chartShapes[:strings.Index(chartShapes, `<cdr:absSizeAnchor>`)+40])
		doc := powerpoint(t, pkg, nil)
		if text := doc.Text(); !strings.Contains(text, "Record high") || !strings.Contains(text, "Source: survey") || strings.Contains(text, "Note") {
			t.Errorf("text: %q", text)
		}
		var damaged string
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputStreamDamaged {
				damaged = w.Message
			}
		}
		if !strings.Contains(damaged, "ppt/drawings/drawing9.xml") {
			t.Errorf("input.stream_damaged: %q", damaged)
		}
	})
}

// The building blocks of a Word document's glossary (AutoText, a cover
// page, the text a content control shows while it is empty) are content:
// they are read into the stored part, as go-fast-core's stored kind
// building_block, each block with its building block's name and gallery.
// A building block with no text gives nothing; there is no
// input.unread_content for them.
func TestWordBuildingBlocks(t *testing.T) {
	block := func(name, gallery, body string) string {
		return `<w:docPart><w:docPartPr><w:name w:val="` + name + `"/><w:category><w:name w:val="General"/><w:gallery w:val="` + gallery + `"/></w:category></w:docPartPr>` +
			`<w:docPartBody>` + body + `</w:docPartBody></w:docPart>`
	}
	glossary := `<w:glossaryDocument xmlns:w="` + ooxmltest.NSWord + `"><w:docParts>` +
		block("Signature", "autoTxt", para(run(text("Kind regards, the team")))) +
		block("CoverPage", "coverPg", para(run(text("Annual report")))+para(run(text("Second line")))) +
		block("DefaultPlaceholder", "placeholder", para(run(text("Click or tap here to enter text.")))) +
		block("EmptyPlaceholder", "placeholder", para(run(text("  ")))) +
		block("Empty", "autoTxt", `<w:p/>`) +
		block("Field", "autoTxt", `<w:sdt><w:sdtPr><w:docPartObj><w:docPartGallery w:val="placeholder"/></w:docPartObj></w:sdtPr><w:sdtContent>`+para(run(text("Insert a name")))+`</w:sdtContent></w:sdt>`) +
		`</w:docParts></w:glossaryDocument>`
	pkg := ooxmltest.Docx(para(run(text("The body."))))
	pkg.Rel("word/document.xml", relGlossary, "glossary/document.xml")
	pkg.Add("word/glossary/document.xml", ctGlossary, glossary)
	doc := word(t, pkg, nil)
	if len(doc.Parts) != 2 || doc.Parts[1].Kind != gofastcore.PartStored {
		t.Fatalf("%d parts", len(doc.Parts))
	}
	var got []string
	for _, b := range doc.Parts[1].Blocks {
		got = append(got, fmt.Sprintf("%s %q %s %s %s", b.Kind, b.Text, b.Attrs[gofastcore.AttrStored], b.Attrs[gofastcore.AttrName], b.Attrs[gofastcore.AttrGallery]))
	}
	want := []string{
		`paragraph "Kind regards, the team" building_block Signature autoTxt`,
		`paragraph "Annual report" building_block CoverPage coverPg`,
		`paragraph "Second line" building_block CoverPage coverPg`,
		`paragraph "Click or tap here to enter text." building_block DefaultPlaceholder placeholder`,
		`paragraph "Insert a name" building_block Field autoTxt`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("stored part:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
	expectUnread(t, doc)
	// The body is read as before.
	doc.Parts = doc.Parts[:1]
	expectBlocks(t, doc, `paragraph "The body."`)

	// A glossary whose building blocks have no text makes no stored part.
	empty := ooxmltest.Docx(para(run(text("The body."))))
	empty.Rel("word/document.xml", relGlossary, "glossary/document.xml")
	empty.Add("word/glossary/document.xml", ctGlossary, `<w:glossaryDocument xmlns:w="`+ooxmltest.NSWord+`"><w:docParts>`+block("Empty", "autoTxt", `<w:p/>`)+`</w:docParts></w:glossaryDocument>`)
	if doc := word(t, empty, nil); len(doc.Parts) != 1 {
		t.Errorf("%d parts for a glossary with no text", len(doc.Parts))
	}
}

// The lists of programmable tags that add-ins and macros store on a
// presentation, its slides, their shapes and the layouts are not read,
// and are counted, each list once.
func TestUnreadPowerPointTags(t *testing.T) {
	tags := func(pairs ...string) string {
		var b strings.Builder
		b.WriteString(`<p:tagLst` + ooxmltest.PresNS + `>`)
		for i := 0; i+1 < len(pairs); i += 2 {
			fmt.Fprintf(&b, `<p:tag name="%s" val="%s"/>`, pairs[i], pairs[i+1])
		}
		b.WriteString(`</p:tagLst>`)
		return b.String()
	}
	custData := func(id string) string { return `<p:custDataLst><p:tags r:id="` + id + `"/></p:custDataLst>` }
	slide := "ppt/slides/slide1.xml"
	pkg := deck(ooxmltest.Slide{Shapes: ooxmltest.Shape(2, custData("rId2"), ooxmltest.Xfrm(10, 10, 300, 40), ooxmltest.TextBody(dpara("", plain("Tagged shape"))))})
	if id := pkg.Rel(slide, relTags, "../tags/tag1.xml"); id != "rId2" {
		t.Fatalf("relationship %s", id)
	}
	pkg.Add("ppt/tags/tag1.xml", ctTags, tags("ADDIN_SHAPE", "think of a number"))
	pkg.Rel("ppt/slideLayouts/slideLayout1.xml", relTags, "../tags/tag2.xml")
	pkg.Add("ppt/tags/tag2.xml", ctTags, tags("LAYOUT_ID", "7"))
	pkg.Rel("ppt/presentation.xml", relTags, "tags/tag3.xml")
	pkg.Add("ppt/tags/tag3.xml", ctTags, tags("DECK_STATE", "draft", "OWNER", "finance"))
	doc := powerpoint(t, pkg, nil)
	if text := doc.Text(); !strings.Contains(text, "Tagged shape") || strings.Contains(text, "think of a number") || strings.Contains(text, "finance") {
		t.Errorf("text: %q", text)
	}
	expectUnread(t, doc, "3 programmable tag lists")

	// With only some of the slides asked for, the count is the same: the
	// lists are counted for the presentation as a whole.
	doc, err := extract(t, pkg.Bytes(), &gofastcore.Options{Parts: gofastcore.PartRange{First: 1, Last: 1}})
	if err != nil {
		t.Fatal(err)
	}
	expectUnread(t, doc, "3 programmable tag lists")
}
