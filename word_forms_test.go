package gofastooxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// formBlocks writes the body's blocks one to a line: kind, text, and the
// attributes a form gives (note type, field, control).
func formBlocks(doc *gofastcore.Document) []string {
	var out []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Attrs[gofastcore.AttrStored] == gofastcore.StoredFieldCode && b.Attrs[gofastcore.AttrField] == "" {
			continue // the code of a field, tested elsewhere
		}
		line := fmt.Sprintf("%s %q", b.Kind, b.Text)
		for _, k := range []string{gofastcore.AttrNoteType, gofastcore.AttrField, "control"} {
			if v := b.Attrs[k]; v != "" {
				line += " " + k + "=" + v
			}
		}
		out = append(out, line)
	}
	return out
}

// A drop-down list or combo box gives its entries as a choices note after
// the block it stands in, its name in Attrs["field"], as go-fast-rtf and
// go-fast-odf give theirs: a content control (w:sdt with w:dropDownList
// or w:comboBox) named by its title (w:alias) or else its tag, and a
// legacy drop-down form field (FORMDROPDOWN, w:ffData/w:ddList) named by
// w:ffData/w:name. What is chosen is the text shown, as before.
func TestWordDropDowns(t *testing.T) {
	sdt := func(props, content string) string {
		return `<w:sdt><w:sdtPr>` + props + `</w:sdtPr><w:sdtContent>` + content + `</w:sdtContent></w:sdt>`
	}
	list := `<w:dropDownList><w:listItem w:displayText="France" w:value="FR"/><w:listItem w:displayText="Canada" w:value="CA"/><w:listItem w:value="Belgique"/></w:dropDownList>`
	legacy := run(`<w:fldChar w:fldCharType="begin"><w:ffData><w:name w:val="Reponse"/><w:enabled/><w:ddList><w:result w:val="1"/>`+
		`<w:listEntry w:val="Oui"/><w:listEntry w:val="Non"/></w:ddList></w:ffData></w:fldChar>`) +
		run(`<w:instrText xml:space="preserve"> FORMDROPDOWN </w:instrText>`) + run(`<w:fldChar w:fldCharType="separate"/>`) +
		run(text("Non")) + run(`<w:fldChar w:fldCharType="end"/>`)
	body := para(run(text("Pays : "))+sdt(`<w:alias w:val="Pays"/><w:tag w:val="country"/>`+list, run(text("France")))) +
		sdt(`<w:tag w:val="ville"/><w:comboBox><w:listItem w:displayText="Paris"/><w:listItem w:displayText="Lyon"/></w:comboBox>`, para(run(text("Lyon")))) +
		para(run(text("Accord : "))+legacy) +
		para(run(text("Plain text control: "))+sdt(`<w:alias w:val="Name"/><w:text/>`, run(text("Ada"))))
	doc := word(t, ooxmltest.Docx(body), nil)
	want := []string{
		`paragraph "Pays : France"`,
		`note "France\nCanada\nBelgique" type=choices field=Pays`,
		`paragraph "Lyon"`,
		`note "Paris\nLyon" type=choices field=ville`,
		`paragraph "Accord : Non"`,
		`note "FORMDROPDOWN" type=field field=Reponse`,
		`note "Oui\nNon" type=choices field=Reponse`,
		`paragraph "Plain text control: Ada"`,
	}
	if got := formBlocks(doc); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocks:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
	if warned(doc, gofastcore.WarnInputUnreadContent) {
		t.Errorf("warnings %+v", doc.Warnings)
	}
}

// A ticked check box gives a block "checked" after its paragraph, with
// its name in Attrs["field"] and Attrs["control"] "checkbox", as
// go-fast-odf gives a form control's state: a legacy FORMCHECKBOX field
// (w:ffData/w:checkBox, w:checked or w:default) and a check box content
// control (w14:checkbox). One that is not ticked gives nothing more than
// its paragraph.
func TestWordCheckBoxes(t *testing.T) {
	legacy := func(name, state string) string {
		return run(`<w:fldChar w:fldCharType="begin"><w:ffData><w:name w:val="`+name+`"/><w:enabled/><w:checkBox><w:sizeAuto/>`+state+`</w:checkBox></w:ffData></w:fldChar>`) +
			run(`<w:instrText xml:space="preserve"> FORMCHECKBOX </w:instrText>`) + run(`<w:fldChar w:fldCharType="separate"/>`) + run(`<w:fldChar w:fldCharType="end"/>`)
	}
	box := func(alias, checked, glyph string) string {
		return `<w:sdt><w:sdtPr><w:alias w:val="` + alias + `"/><w14:checkbox xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"><w14:checked w14:val="` + checked + `"/></w14:checkbox></w:sdtPr>` +
			`<w:sdtContent>` + run(text(glyph)) + `</w:sdtContent></w:sdt>`
	}
	body := para(legacy("Agree", `<w:default w:val="0"/><w:checked/>`)+run(text(" I agree"))) +
		para(legacy("News", `<w:default w:val="0"/>`)+run(text(" Send news"))) +
		para(legacy("Old", `<w:default w:val="1"/>`)+run(text(" Default ticked"))) +
		para(box("Paid", "1", "☒")+run(text(" Paid"))) +
		para(box("Sent", "0", "☐")+run(text(" Sent")))
	want := []string{
		`paragraph "I agree"`,
		`note "FORMCHECKBOX" type=field field=Agree`,
		`paragraph "checked" field=Agree control=checkbox`,
		`paragraph "Send news"`,
		`note "FORMCHECKBOX" type=field field=News`,
		`paragraph "Default ticked"`,
		`note "FORMCHECKBOX" type=field field=Old`,
		`paragraph "checked" field=Old control=checkbox`,
		`paragraph "☒ Paid"`,
		`paragraph "checked" field=Paid control=checkbox`,
		`paragraph "☐ Sent"`,
	}
	if got := formBlocks(word(t, ooxmltest.Docx(body), nil)); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocks:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
}

// The text of WordArt (v:textpath string; a watermark is one) is the
// shape's text, a paragraph a line after the paragraph the shape is
// anchored in, a line of the header in a header, as go-fast-msbin and
// go-fast-rtf give it.
func TestWordWordArt(t *testing.T) {
	art := func(text string) string {
		return run(`<w:pict><v:shape id="PowerPlusWaterMarkObject1" type="#_x0000_t136" style="position:absolute;width:400pt;height:100pt">` +
			`<v:textpath style="font-family:&quot;Calibri&quot;" string="` + text + `"/></v:shape></w:pict>`)
	}
	pkg := ooxmltest.Docx(para(run(text("Body.")) + art("Draft&#10;copy")))
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", para(art("CONFIDENTIEL")))
	got := formBlocks(word(t, pkg, nil))
	want := []string{`header "CONFIDENTIEL"`, `paragraph "Body."`, `paragraph "Draft"`, `paragraph "copy"`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocks:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
}

// A header or footer whose text is that of one already given and shown
// is not given again, as go-fast-msbin and go-fast-odf give them: two
// sections with parts of their own that say the same give it once.
// Headers come before the body and footers after it.
func TestWordHeadersOnce(t *testing.T) {
	pkg := ooxmltest.Docx(para(run(text("Body."))))
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", para(run(text("Société Générale"))))
	pkg.WordPart("header2.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", para(run(text("Société Générale"))))
	pkg.WordPart("header3.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", para(run(text("Annexe"))))
	pkg.WordPart("footer1.xml", ooxmltest.CTFooter, ooxmltest.RelFooter, "ftr", para(run(text("Page"))))
	pkg.WordPart("footer2.xml", ooxmltest.CTFooter, ooxmltest.RelFooter, "ftr", para(run(text("Page"))))
	got := formBlocks(word(t, pkg, nil))
	want := []string{`header "Société Générale"`, `header "Annexe"`, `paragraph "Body."`, `footer "Page"`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("blocks:\n %s\nwant:\n %s", strings.Join(got, "\n "), strings.Join(want, "\n "))
	}
}
