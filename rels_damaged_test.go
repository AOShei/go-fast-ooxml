package gofastooxml_test

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	gofastooxml "github.com/go-fast-docs/go-fast-ooxml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// partAlone reads the part numbered number alone (File.Part), and gives
// it with the warnings about the file as read so far (File.Warnings).
func partAlone(t *testing.T, pkg *ooxmltest.Package, number int) *gofastcore.Document {
	t.Helper()
	f, err := gofastooxml.OpenBytes(pkg.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	part, err := f.Part(context.Background(), number)
	if err != nil {
		t.Fatal(err)
	}
	return &gofastcore.Document{Parts: []gofastcore.Part{part}, Warnings: f.Warnings()}
}

// damagedNames returns the messages of the document's input.stream_damaged
// warnings, the document's and its parts'.
func damagedNames(doc *gofastcore.Document) string {
	var msgs []string
	add := func(ws []gofastcore.Warning) {
		for _, w := range ws {
			if w.Code == gofastcore.WarnInputStreamDamaged {
				msgs = append(msgs, w.Message)
			}
		}
	}
	add(doc.Warnings)
	for i := range doc.Parts {
		add(doc.Parts[i].Warnings)
	}
	return strings.Join(msgs, " | ")
}

// expectDamaged checks that the relationships part name is said, once,
// to be damaged.
func expectDamaged(t *testing.T, doc *gofastcore.Document, name string) {
	t.Helper()
	if got := damagedNames(doc); strings.Count(got, name) != 1 {
		t.Errorf("input.stream_damaged %q: %q named %d times, want once", got, name, strings.Count(got, name))
	}
}

// A relationships part that breaks off is never passed over in silence:
// the relationships read before the damage are used, and the part is
// named in input.stream_damaged, once, for each kind of part whose
// relationships were read and their error dropped.

// A chart's relationships: the workbook it embeds, named before the
// damage, is still read as a child.
func TestDamagedRelsOfChart(t *testing.T) {
	drawing := `<w:drawing><wp:inline><wp:extent cx="5486400" cy="3200400"/><wp:docPr id="1" name="Chart 7"/>` +
		`<a:graphic><a:graphicData uri="` + chartURI + `"><c:chart` + chartNS + ` r:id="rId1"/></a:graphicData></a:graphic></wp:inline></w:drawing>`
	pkg := ooxmltest.Docx(para(run(drawing)))
	pkg.Rel("word/document.xml", relChart, "charts/chart1.xml")
	pkg.Add("word/charts/chart1.xml", ctChart, quarterly)
	pkg.Rel("word/charts/chart1.xml", relEmbeds, "../embeddings/Microsoft_Excel_Worksheet.xlsx")
	pkg.AddBytes("word/embeddings/Microsoft_Excel_Worksheet.xlsx", ctXlsx, chartWorkbook)
	pkg.CutRels("word/charts/chart1.xml")
	doc := word(t, pkg, &gofastcore.Options{Child: childExtractor})
	if len(doc.Children) != 1 || !strings.Contains(doc.Children[0].Text(), "only in the workbook") {
		t.Errorf("the workbook named before the damage: children %+v", doc.Children)
	}
	expectDamaged(t, doc, "word/charts/_rels/chart1.xml.rels")
}

// The relationships of the shapes drawn on a chart (c:userShapes).
func TestDamagedRelsOfChartShapes(t *testing.T) {
	chart := strings.Replace(quarterly, `<c:externalData r:id="rId1"/>`, `<c:userShapes r:id="rId1"/>`, 1)
	drawing := `<w:drawing><wp:inline><wp:extent cx="5486400" cy="3200400"/><wp:docPr id="1" name="Chart 7"/>` +
		`<a:graphic><a:graphicData uri="` + chartURI + `"><c:chart` + chartNS + ` r:id="rId1"/></a:graphicData></a:graphic></wp:inline></w:drawing>`
	pkg := ooxmltest.Docx(para(run(drawing)))
	pkg.Rel("word/document.xml", relChart, "charts/chart1.xml")
	pkg.Add("word/charts/chart1.xml", ctChart, chart)
	pkg.Rel("word/charts/chart1.xml", relBase+"chartUserShapes", "../drawings/drawing1.xml")
	pkg.Add("word/drawings/drawing1.xml", "application/vnd.openxmlformats-officedocument.drawingml.chartshapes+xml",
		`<c:userShapes`+chartNS+` xmlns:cdr="http://schemas.openxmlformats.org/drawingml/2006/chartDrawing"><cdr:relSizeAnchor><cdr:sp><cdr:txBody><a:p><a:r><a:t>A note on the chart</a:t></a:r></a:p></cdr:txBody></cdr:sp></cdr:relSizeAnchor></c:userShapes>`)
	pkg.Rel("word/drawings/drawing1.xml", ooxmltest.RelImage, "../media/image1.png")
	pkg.AddBytes("word/media/image1.png", "image/png", pngBytes(t, 2, 2))
	pkg.CutRels("word/drawings/drawing1.xml")
	doc := word(t, pkg, nil)
	if !strings.Contains(doc.Text(), "A note on the chart") {
		t.Errorf("text:\n%s", doc.Text())
	}
	expectDamaged(t, doc, "word/drawings/_rels/drawing1.xml.rels")
}

// The relationships of a diagram's data model.
func TestDamagedRelsOfDiagram(t *testing.T) {
	model, _ := smartArt("")
	drawing := `<w:drawing><wp:inline><wp:extent cx="5486400" cy="3200400"/><wp:docPr id="1" name="Diagram 1"/>` +
		`<a:graphic><a:graphicData uri="` + diagramURI + `"><dgm:relIds` + dgmNS + ` r:dm="rId1" r:lo="rId9" r:qs="rId9" r:cs="rId9"/></a:graphicData></a:graphic></wp:inline></w:drawing>`
	pkg := ooxmltest.Docx(para(run(text("Steps:")) + run(drawing)))
	pkg.Rel("word/document.xml", relDiagramData, "diagrams/data1.xml")
	pkg.Add("word/diagrams/data1.xml", ctDiagramData, model)
	pkg.Rel("word/diagrams/data1.xml", ooxmltest.RelImage, "../media/image1.png")
	pkg.AddBytes("word/media/image1.png", "image/png", pngBytes(t, 2, 2))
	pkg.CutRels("word/diagrams/data1.xml")
	doc := word(t, pkg, nil)
	if !strings.Contains(doc.Text(), "Agree scope") {
		t.Errorf("text:\n%s", doc.Text())
	}
	expectDamaged(t, doc, "word/diagrams/_rels/data1.xml.rels")
}

// The relationships of the pictures placed in cells: those named before
// the damage are shown.
func TestDamagedRelsOfPicturesInCells(t *testing.T) {
	pkg := picturesInCells(t)
	pkg.CutRels("xl/richData/richValueRel.xml")
	doc := excel(t, pkg, nil)
	images := 0
	for _, b := range doc.Parts[0].Blocks {
		if b.Image != nil {
			images++
		}
	}
	if images != 2 {
		t.Errorf("%d images, want 2", images)
	}
	expectDamaged(t, doc, "xl/richData/_rels/richValueRel.xml.rels")
}

// The relationships of a sheet, read when the workbook is opened for the
// tables a pivot cache may be drawn from, are said to be damaged when
// the sheet itself is not read; the table named before the damage is
// found, so the cache's source is in the workbook.
func TestDamagedRelsOfSheetForTables(t *testing.T) {
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "Data", Data: xlRow(1, xlStr("A1", "Region")) + xlRow(2, xlStr("A2", "North")),
		Extra: `<tableParts count="1"><tablePart r:id="rId1"/></tableParts>`})
	pkg.Rel(firstSheet, ooxmltest.RelTable, "../tables/table1.xml")
	pkg.Add("xl/tables/table1.xml", ctTable, `<table xmlns="`+ooxmltest.NSSheet+`" id="1" name="Sales" displayName="Sales" ref="A1:A2">`+
		`<tableColumns count="1"><tableColumn id="1" name="Region"/></tableColumns></table>`)
	pkg.CutRels(firstSheet)
	pkg.Add("xl/pivotCache/pivotCacheDefinition1.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml",
		`<pivotCacheDefinition xmlns="`+ooxmltest.NSSheet+`" xmlns:r="`+ooxmltest.NSRel+`"><cacheSource type="worksheet"><worksheetSource name="Sales"/></cacheSource>`+
			`<cacheFields count="1"><cacheField name="Region"><sharedItems><s v="North"/></sharedItems></cacheField></cacheFields></pivotCacheDefinition>`)
	id := pkg.Rel("xl/workbook.xml", relBase+"pivotCacheDefinition", "pivotCache/pivotCacheDefinition1.xml")
	pkg.Add("xl/workbook.xml", ooxmltest.CTWorkbook, `<workbook xmlns="`+ooxmltest.NSSheet+`" xmlns:r="`+ooxmltest.NSRel+`"><sheets><sheet name="Data" sheetId="1" r:id="rId1"/></sheets>`+
		`<definedNames><definedName name="Total">Data!$A$1</definedName></definedNames><pivotCaches><pivotCache cacheId="1" r:id="`+id+`"/></pivotCaches></workbook>`)
	doc := partAlone(t, pkg, 2)
	if len(doc.Parts) != 1 || doc.Parts[0].Kind != gofastcore.PartStored {
		t.Fatalf("parts: %+v", doc.Parts)
	}
	for _, b := range doc.Parts[0].Blocks {
		if b.Attrs[gofastcore.AttrStored] == gofastcore.StoredPivotCache {
			t.Errorf("the cache's source, a table named before the damage, was not found: %+v", b)
		}
	}
	expectDamaged(t, doc, "xl/worksheets/_rels/sheet1.xml.rels")
}

// The relationships of a Word document's main part, read when it is
// opened for what its stored part holds, are said to be damaged when
// only the stored part is read; the settings named before the damage
// give their variables.
func TestDamagedRelsOfWordStoredPart(t *testing.T) {
	pkg := ooxmltest.Docx(ooxmltest.Para("Body text."))
	pkg.WordPart("settings.xml", ooxmltest.CTSettings, ooxmltest.RelSettings, "settings", `<w:docVars><w:docVar w:name="A" w:val="b"/></w:docVars>`)
	pkg.CutRels("word/document.xml")
	doc := partAlone(t, pkg, 2)
	expectStored(t, doc, `paragraph "A: b" name=A stored=document_variable`)
	expectDamaged(t, doc, "word/_rels/document.xml.rels")

	// Read whole, the part is named once, by the body and the stored
	// part together.
	doc = word(t, pkg, nil)
	expectStored(t, doc, `paragraph "A: b" name=A stored=document_variable`)
	expectDamaged(t, doc, "word/_rels/document.xml.rels")
}

// The package's own relationships: the main part and the properties
// named before the damage are read, and the damage is said once.
func TestDamagedRootRels(t *testing.T) {
	pkg := ooxmltest.Docx(ooxmltest.Para("Body text.")).WithCore(`<dc:title>Kept title</dc:title>`)
	pkg.CutRels("")
	doc := word(t, pkg, nil)
	if doc.Metadata.Title != "Kept title" || !strings.Contains(doc.Text(), "Body text.") {
		t.Errorf("title %q, text %q", doc.Metadata.Title, doc.Text())
	}
	expectDamaged(t, doc, "_rels/.rels")
}
