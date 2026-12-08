package gofastooxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// chartTable returns the first table of a chart in doc.
func chartTable(t *testing.T, doc *gofastcore.Document) *gofastcore.Table {
	t.Helper()
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Kind == gofastcore.KindTable && b.Attrs[gofastcore.AttrRole] == gofastcore.RoleChart {
				return b.Table
			}
		}
	}
	t.Fatal("no chart table")
	return nil
}

func colRanges(tb *gofastcore.Table) string {
	var s []string
	for _, l := range tb.ColLocs {
		s = append(s, l.Path+"|"+l.Range)
	}
	return fmt.Sprint(s)
}

// Each column of a chart's table says which cells it is taken from: in a
// document or presentation, cells of the workbook embedded with it (its
// member named); in a workbook, the workbook's own; none where the cells
// are in no workbook of the file.
func TestChartColumnRanges(t *testing.T) {
	drawing := `<w:drawing><wp:inline><wp:extent cx="5486400" cy="3200400"/><wp:docPr id="1" name="Chart 7"/>` +
		`<a:graphic><a:graphicData uri="` + chartURI + `"><c:chart` + chartNS + ` r:id="rId1"/></a:graphicData></a:graphic></wp:inline></w:drawing>`
	wordWith := func(embed bool) *gofastcore.Document {
		pkg := ooxmltest.Docx(para(run(drawing)))
		pkg.Rel("word/document.xml", relChart, "charts/chart1.xml")
		pkg.Add("word/charts/chart1.xml", ctChart, quarterly)
		if embed {
			pkg.Rel("word/charts/chart1.xml", relEmbeds, "../embeddings/Microsoft_Excel_Worksheet.xlsx")
			pkg.AddBytes("word/embeddings/Microsoft_Excel_Worksheet.xlsx", ctXlsx, chartWorkbook)
		}
		return word(t, pkg, nil)
	}
	t.Run("word, embedded workbook", func(t *testing.T) {
		const m = "word/embeddings/Microsoft_Excel_Worksheet.xlsx"
		want := fmt.Sprint([]string{m + "|Sheet1!$A$2:$A$3", m + "|Sheet1!$B$2:$B$9", m + "|Sheet1!$B$2:$B$9"})
		if got := colRanges(chartTable(t, wordWith(true))); got != want {
			t.Errorf("got %s\nwant %s", got, want)
		}
	})
	t.Run("word, no workbook", func(t *testing.T) {
		if tb := chartTable(t, wordWith(false)); tb.ColLocs != nil {
			t.Errorf("col_locs %+v for cells of no workbook", tb.ColLocs)
		}
	})
	t.Run("excel", func(t *testing.T) {
		pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "cell")), Extra: `<drawing r:id="rId1"/>`})
		pkg.Rel(firstSheet, relBase+"drawing", "../drawings/drawing1.xml")
		pkg.Add("xl/drawings/drawing1.xml", ctDrawing, drawingHeader+`<xdr:absoluteAnchor><xdr:pos x="0" y="0"/><xdr:ext cx="8000000" cy="5000000"/>`+
			`<xdr:graphicFrame><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Chart 1"/></xdr:nvGraphicFramePr><a:graphic><a:graphicData><c:chart r:id="rId1"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:absoluteAnchor></xdr:wsDr>`)
		pkg.Rel("xl/drawings/drawing1.xml", relBase+"chart", "../charts/chart1.xml")
		pkg.Add("xl/charts/chart1.xml", ctChart, strings.Replace(quarterly, `<c:externalData r:id="rId1"/>`, "", 1))
		doc := excel(t, pkg, nil)
		want := fmt.Sprint([]string{"|Sheet1!$A$2:$A$3", "|Sheet1!$B$2:$B$9", "|Sheet1!$B$2:$B$9"})
		if got := colRanges(chartTable(t, doc)); got != want {
			t.Errorf("got %s\nwant %s", got, want)
		}
	})
}
