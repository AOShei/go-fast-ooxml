package gofastooxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-ooxml/internal/ooxmltest"
)

// A sheet's form controls give what their stand-in shapes do not, as
// go-fast-odf gives a form control's: a ticked check box or option button
// a block "checked" ("mixed" for a check box in the third state) at its
// cell, with its name in Attrs["field"] and its kind in
// Attrs["control"]; a list or combo box the entries of its range on the
// same sheet as a choices note there. A box that is not ticked, and a
// list whose range is on another sheet, give nothing.
func TestExcelFormControls(t *testing.T) {
	control := func(id, rel, name string, col, row int) string {
		return fmt.Sprintf(`<control shapeId="%s" r:id="%s" name="%s"><controlPr><anchor><from><xdr:col>%d</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></from>`+
			`<to><xdr:col>%d</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></to></anchor></controlPr></control>`, id, rel, name, col, row, col+1, row+1)
	}
	controls := `<controls xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing">` +
		`<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="x14">` + control("1025", "rId1", "Check Box 1", 3, 0) + `</mc:Choice>` +
		`<mc:Fallback>` + control("1025", "rId1", "Check Box 1", 3, 0) + `</mc:Fallback></mc:AlternateContent>` +
		control("1026", "rId2", "Check Box 2", 3, 2) + control("1027", "rId3", "List Box 3", 5, 0) + control("1028", "rId4", "Drop Down 4", 5, 4) +
		`</controls>`
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "Paris"), xlStr("H1", "Rouge")) + xlRow(2, xlStr("H2", "Vert")) + xlRow(3, xlStr("H3", "Bleu")), Extra: controls})
	props := []string{
		`objectType="CheckBox" checked="Checked"`,
		`objectType="CheckBox"`,
		`objectType="List" fmlaRange="$H$1:$H$3"`,
		`objectType="Drop" fmlaRange="Other!$A$1:$A$3"`,
	}
	for i, p := range props {
		name := fmt.Sprintf("ctrlProps/ctrlProp%d.xml", i+1)
		pkg.Rel(firstSheet, relBase+"ctrlProp", "../"+name)
		pkg.Add("xl/"+name, "application/vnd.ms-excel.controlproperties+xml",
			`<formControlPr xmlns="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" `+p+`/>`)
	}
	doc := excel(t, pkg, nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Table != nil {
			continue
		}
		got = append(got, fmt.Sprintf("%s %s %q %s %s %s", b.Kind, b.Loc.Range, b.Text, b.Attrs[gofastcore.AttrNoteType], b.Attrs[gofastcore.AttrField], b.Attrs["control"]))
	}
	want := []string{
		`paragraph D1 "checked"  Check Box 1 checkbox`,
		`note F1 "Rouge\nVert\nBleu" choices List Box 3 `,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocks:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
}
