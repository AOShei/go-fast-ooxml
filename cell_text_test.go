package gofastooxml_test

import (
	"testing"

	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// A cell's text is what the cell holds, white space at its ends included
// (D21), where xml:space="preserve" is in force in its text element: on
// the t itself, or inherited from the run, the string item, the shared
// strings' root, the cell, the row, sheetData or the worksheet's root;
// xml:space="default" ends it. Elsewhere the white space at a t's ends is
// not the cell's. A cell of white space alone is a cell. The padding a number format adds is not kept at the ends.
func TestExcelCellTextSpace(t *testing.T) {
	keep := func(s string) string { return `<t xml:space="preserve">` + s + `</t>` }
	inline := func(ref, attrs, is string) string {
		return `<c r="` + ref + `" t="inlineStr"` + attrs + `><is>` + is + `</is></c>`
	}
	data := xlRow(1, `<c r="A1" t="s"><v>0</v></c>`, `<c r="B1" t="s"><v>1</v></c>`, `<c r="C1" t="s"><v>2</v></c>`, `<c r="D1" t="s"><v>3</v></c>`, `<c r="E1" t="s"><v>4</v></c>`, `<c r="F1" t="s"><v>5</v></c>`) +
		xlRow(2, inline("A2", "", keep("  au bord  ")), inline("B2", "", `<t>  dropped  </t>`), inline("C2", ` xml:space="preserve"`, `<t> cell </t>`),
			inline("D2", "", keep(" ")), inline("E2", "", `<t> </t>`), inline("F2", "", `<r><t> a </t></r><r>`+keep(" b ")+`</r>`)) +
		`<row r="3" xml:space="preserve">` + inline("A3", "", `<t> row </t>`) + inline("B3", "", `<t xml:space="default"> not </t>`) +
		`<c r="C3" t="str"><f>"x"</f><v> formula </v></c>` + xlStyledStr("D3", 1, "  padded  ") + xlStyledStr("E3", 1, "x") + `</row>`
	styles := xlStyles(map[int]string{164: `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`}, nil, nil, `numFmtId="0"`, `numFmtId="164"`)
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "Ends", Data: data}).WithSheetStyles(styles)
	pkg.Rel("xl/workbook.xml", ooxmltest.RelSharedStrings, "sharedStrings.xml")
	pkg.Add("xl/sharedStrings.xml", ooxmltest.CTSharedStrings, `<sst xmlns="`+ooxmltest.NSSheet+`">`+
		`<si>`+keep("  au bord  ")+`</si><si><t> trimmed </t></si><si xml:space="preserve"><t> item </t></si>`+
		`<si><r xml:space="preserve"><t> run </t></r><r><t> other </t></r></si><si>`+keep("\tx\n")+`</si>`+
		`<si xml:space="preserve"><t xml:space="default"> back </t></si></sst>`)
	expectSheets(t, excel(t, pkg, nil),
		`sheet 1 "Ends"`,
		`  table A1:F3 inferred [["  au bord  " "trimmed" " item " " run other" "\tx\n" "back"] ["  au bord  " "dropped" " cell " " " "" "a b "] [" row " "not" " formula " "  padded  " "x" ""]]`,
	)

	// On the shared strings' root and on the worksheet's root.
	root := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "Ends", Data: "x"})
	root.Add("xl/worksheets/sheet1.xml", ooxmltest.CTWorksheet, `<worksheet xmlns="`+ooxmltest.NSSheet+`" xml:space="preserve"><sheetData>`+
		xlRow(1, `<c r="A1" t="s"><v>0</v></c>`, inline("B1", "", `<t> sheet </t>`))+`</sheetData></worksheet>`)
	root.Rel("xl/workbook.xml", ooxmltest.RelSharedStrings, "sharedStrings.xml")
	root.Add("xl/sharedStrings.xml", ooxmltest.CTSharedStrings, `<sst xmlns="`+ooxmltest.NSSheet+`" xml:space="preserve"><si><t> shared </t></si></sst>`)
	expectSheets(t, excel(t, root, nil),
		`sheet 1 "Ends"`,
		`  table A1:B1 inferred [[" shared " " sheet "]]`,
	)
}

// An .xlsb's strings, which have no mark of which white space is theirs,
// and a SpreadsheetML 2003 workbook's Data are kept as written.
func TestExcelCellTextKeptAsWritten(t *testing.T) {
	x := ooxmltest.Xlsb(nil, []string{"  au bord  ", " "}, nil, ooxmltest.XlsbSheet{Name: "Ends", Data: ooxmltest.Join(
		ooxmltest.Row(0, 0, 300),
		ooxmltest.Cell(ooxmltest.XCellIsst, 0, 0, ooxmltest.U32(0)),
		ooxmltest.Cell(ooxmltest.XCellIsst, 1, 0, ooxmltest.U32(1)),
		ooxmltest.Cell(ooxmltest.XCellSt, 2, 0, ooxmltest.WStr(" inline\n")),
	)})
	expectSheets(t, excel(t, x, nil),
		`sheet 1 "Ends"`,
		`  table A1:C1 inferred [["  au bord  " " " " inline\n"]]`,
	)

	doc, _ := readSS(t, ssBook(`<Worksheet ss:Name="Ends"><Table><Row><Cell><Data ss:Type="String">  au bord  </Data></Cell>`+
		`<Cell><Data ss:Type="String"> </Data></Cell><Cell><Data ss:Type="Number"> 12 </Data></Cell></Row></Table></Worksheet>`), nil)
	expectSheets(t, doc,
		`sheet 1 "Ends"`,
		`  table A1:C1 inferred [["  au bord  " " " "12"]]`,
	)
}

// A formula's text result (v in a cell of t="str") keeps the white space
// at its ends where xml:space="preserve" is in force there, as a t does
// ([MS-OI29500] 2.1.660 c): on the v, or inherited from the cell, the row,
// sheetData or the worksheet's root; xml:space="default" ends it. A result
// of white space alone, not marked, is the empty string: a result, not a
// formula without one. Numbers are read as before.
func TestExcelFormulaTextSpace(t *testing.T) {
	str := func(ref, attrs, v string) string {
		return `<c r="` + ref + `" t="str"` + attrs + `><f>"x"</f>` + v + `</c>`
	}
	data := xlRow(1, str("A1", "", `<v> dropped </v>`), str("B1", "", `<v xml:space="preserve"> on v </v>`),
		str("C1", ` xml:space="preserve"`, `<v> on cell </v>`), str("D1", ` xml:space="preserve"`, `<v xml:space="default"> ended </v>`),
		str("E1", "", `<v>  </v>`), str("F1", "", `<v xml:space="preserve"> </v>`), `<c r="G1"><f>1</f><v> 7 </v></c>`) +
		`<row r="2" xml:space="preserve">` + str("A2", "", `<v> row </v>`) + str("B2", "", "<v>\ttab\n</v>") + `</row>` +
		xlRow(3, str("A3", "", "<v>\nline\n</v>"))
	doc := excel(t, ooxmltest.Xlsx(ooxmltest.Sheet{Name: "F", Data: data}), nil)
	expectSheets(t, doc,
		`sheet 1 "F"`,
		`  table A1:D3 inferred [["dropped" " on v " " on cell " "ended"] [" row " "\ttab\n" "" ""] ["line" "" "" ""]]`,
		`  table F1:G1 inferred [[" " "7"]]`, // E1's result is empty: no cell between them
	)
	if w := doc.Parts[0].Warnings; len(w) != 0 {
		t.Errorf("warnings = %+v", w)
	}

	// On the worksheet's root and on sheetData.
	for _, at := range []string{"worksheet", "sheetData"} {
		ws, sd := "", ""
		if at == "worksheet" {
			ws = ` xml:space="preserve"`
		} else {
			sd = ` xml:space="preserve"`
		}
		pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "F", Data: "x"})
		pkg.Add("xl/worksheets/sheet1.xml", ooxmltest.CTWorksheet, `<worksheet xmlns="`+ooxmltest.NSSheet+`"`+ws+`><sheetData`+sd+`>`+
			xlRow(1, str("A1", "", `<v> kept </v>`))+`</sheetData></worksheet>`)
		expectSheets(t, excel(t, pkg, nil), `sheet 1 "F"`, `  table A1:A1 inferred [[" kept "]]`)
	}
}
