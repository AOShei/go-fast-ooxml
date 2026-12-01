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

// The messages of a data validation (its input message, promptTitle and
// prompt, and its error message, errorTitle and error) are attribute
// notes at the cells it is for, a note for each text with the attribute's
// name in Attrs["attribute"], of any kind of validation, following the
// table those cells are in.
func TestExcelValidationMessages(t *testing.T) {
	validations := `<dataValidations count="2">` +
		`<dataValidation type="whole" allowBlank="1" showInputMessage="1" showErrorMessage="1" promptTitle="Âge" prompt="Entrez votre âge en années" errorTitle="Erreur" error="Un nombre entier, s'il vous plaît" sqref="B2:B3"><formula1>0</formula1><formula2>130</formula2></dataValidation>` +
		`<dataValidation type="list" allowBlank="1" showInputMessage="1" prompt="Choose one" sqref="C2"><formula1>"a,b"</formula1></dataValidation>` +
		`</dataValidations>`
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "Name"), xlStr("B1", "Age"), xlStr("C1", "Pick")) + xlRow(2, xlStr("A2", "Ada"), xlStr("B2", "36"), xlStr("C2", "a")), Extra: validations})
	doc := excel(t, pkg, nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Table != nil {
			got = append(got, "table "+b.Loc.Range)
			continue
		}
		got = append(got, fmt.Sprintf("%s %s %q %s %s", b.Kind, b.Loc.Range, b.Text, b.Attrs[gofastcore.AttrNoteType], b.Attrs["attribute"]))
	}
	want := []string{
		`table A1:C2`,
		`note B2:B3 "Âge" attribute promptTitle`,
		`note B2:B3 "Entrez votre âge en années" attribute prompt`,
		`note B2:B3 "Erreur" attribute errorTitle`,
		`note B2:B3 "Un nombre entier, s'il vous plaît" attribute error`,
		`note C2 "a\nb" choices `,
		`note C2 "Choose one" attribute prompt`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocks:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
}

// A sheet's page headers and footers are header and footer blocks of its
// part, before and after its cells, their sections a tab apart and their
// fields as Excel's dialog names them; an even page's, where odd and even
// pages do not differ, is declared hidden.
func TestExcelHeadersAndFooters(t *testing.T) {
	hf := `<headerFooter><oddHeader>&amp;LConfidentiel&amp;CRapport annuel</oddHeader><oddFooter>&amp;CPage &amp;P of &amp;N</oddFooter><evenFooter>Even</evenFooter></headerFooter>`
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "cell")), Extra: hf})
	doc := excel(t, pkg, nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		got = append(got, fmt.Sprintf("%s %q %s", b.Kind, b.Text, b.Display))
	}
	want := []string{`header "Confidentiel\tRapport annuel" `, `table "" `, `footer "Page &[Page] of &[Pages]" `, `footer "Even" hidden`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocks:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
}
