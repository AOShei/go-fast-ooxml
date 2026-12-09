package gofastooxml_test

import (
	"slices"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// Helpers for Word fields: a field written in pieces (w:fldChar and
// w:instrText, the code in as many runs as given), its result, and a
// field written in one piece (w:fldSimple).
func complexField(result string, code ...string) string {
	s := run(`<w:fldChar w:fldCharType="begin"/>`)
	for _, c := range code {
		s += run(`<w:instrText xml:space="preserve">` + ooxmltest.EscapeXML(c) + `</w:instrText>`)
	}
	return s + run(`<w:fldChar w:fldCharType="separate"/>`) + result + run(`<w:fldChar w:fldCharType="end"/>`)
}

func simpleField(code, result string) string {
	return `<w:fldSimple w:instr="` + ooxmltest.EscapeXML(code) + `">` + result + `</w:fldSimple>`
}

// warningsOf returns the messages and severities of the document's
// warnings with the given code.
func warningsOf(doc *gofastcore.Document, code string) (msgs []string, sev []gofastcore.Severity) {
	for _, w := range doc.Warnings {
		if w.Code == code {
			msgs, sev = append(msgs, w.Message), append(sev, w.Severity)
		}
	}
	return msgs, sev
}

func expectWarning(t *testing.T, doc *gofastcore.Document, code string, sev gofastcore.Severity, want string) {
	t.Helper()
	msgs, sevs := warningsOf(doc, code)
	switch {
	case want == "" && len(msgs) == 0:
	case want == "":
		t.Errorf("%s: %q, want none", code, msgs)
	case len(msgs) != 1 || msgs[0] != want || sevs[0] != sev:
		t.Errorf("%s: %q %v, want %q %v", code, msgs, sevs, want, sev)
	}
}

// Fields that bring in a file (INCLUDEPICTURE, INCLUDETEXT, INCLUDE,
// LINK, IMPORT) are external references, and fields that ask another
// program for data (DDE, DDEAUTO) active content, as go-fast-rtf and
// go-fast-msbin count them in .rtf and .doc files: by the first word of
// the code, whatever its case, in fields written in pieces or in one, in
// the body, headers, footers, footnotes, endnotes and comments. Nothing
// is fetched or run.
func TestWordFieldsThatReferOutside(t *testing.T) {
	res := func(s string) string { return run(text(s)) }
	body := para(complexField(res("included"), " INCLU", `DETEXT "C:\\docs\\part.docx" \* MERGEFORMAT `)) +
		para(simpleField(` includepicture "https://example.org/logo.png" \d `, res("[picture]"))) +
		para(complexField(res("imported"), `Import "chart.wmf"`)) +
		para(complexField(res("linked text"), `LINK Excel.Sheet.12 "C:\\book.xlsx" "Sheet1!R1C1" \t`)) +
		para(complexField(res("quoted"), `"INCLUDE" "a.doc"`)) +
		// A field in the code of another is counted by its own code.
		para(run(`<w:fldChar w:fldCharType="begin"/>`)+run(`<w:instrText>IF </w:instrText>`)+
			complexField(res("v"), `INCLUDETEXT "x.txt"`)+
			run(`<w:instrText> = "v" "a" "b"</w:instrText>`)+run(`<w:fldChar w:fldCharType="separate"/>`)+
			res("a")+run(`<w:fldChar w:fldCharType="end"/>`)) +
		para(complexField(res("12"), `DDE Excel "C:\\book.xlsx" "R1C1"`)) +
		para(simpleField(`DDEAUTO Excel "C:\\book.xlsx" "R1C2"`, res("13"))) +
		// Not counted: other fields, and a first word that only begins
		// with a name.
		para(complexField(res("3"), `PAGE`)) +
		para(complexField(res("link"), `HYPERLINK "https://example.org/"`)) +
		para(simpleField(`MERGEFIELD Include`, res("name"))) +
		para(complexField(res("x"), `INCLUDETEXTS "a.txt"`)) +
		para(complexField(res("x"), `LINKS "a.txt"`)) +
		para(run(text("Notes."))+run(`<w:footnoteReference w:id="2"/>`)+run(`<w:endnoteReference w:id="2"/>`)+run(`<w:commentReference w:id="0"/>`))
	pkg := ooxmltest.Docx(body)
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr",
		para(complexField(res("header"), `INCLUDETEXT "header.docx"`)))
	pkg.WordPart("footer1.xml", "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml", ooxmltest.RelFooter, "ftr",
		para(simpleField(`DDE Word "a.doc" "x"`, res("footer"))))
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+para(complexField(res("note"), `IMPORT "a.wmf"`))+`</w:footnote>`)
	pkg.WordPart("endnotes.xml", ooxmltest.CTEndnotes, ooxmltest.RelEndnotes, "endnotes",
		`<w:endnote w:id="2">`+para(complexField(res("end"), `INCLUDEPICTURE "b.png"`))+`</w:endnote>`)
	pkg.WordPart("comments.xml", ooxmltest.CTComments, ooxmltest.RelComments, "comments",
		`<w:comment w:id="0" w:author="A">`+para(simpleField(`LINK Word.Document.12 "c.docx" ""`, res("comment")))+`</w:comment>`)
	doc := word(t, pkg, nil)
	// Body 6 (INCLUDETEXT, INCLUDEPICTURE, IMPORT, LINK, INCLUDE, the
	// nested INCLUDETEXT); header, footnote, endnote and comment 1 each.
	expectWarning(t, doc, gofastcore.WarnInputExternalReference, gofastcore.SeverityWarning, "10 references to files or addresses outside the document; nothing was fetched")
	// Body 2, footer 1.
	expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo, "3 DDE fields, which ask another program for data; none of it is run")

	// One DDE field, and nothing that refers outside.
	one := word(t, ooxmltest.Docx(para(complexField(res("12"), `DDEAUTO Excel "C:\\book.xlsx" "R1C1"`))), nil)
	expectWarning(t, one, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo, "1 DDE field, which asks another program for data; none of it is run")
	expectWarning(t, one, gofastcore.WarnInputExternalReference, 0, "")

	// A field's code stays where it was, as a note, whatever it counts as.
	if got := one.Parts[0].Blocks[1]; got.Kind != gofastcore.KindNote || got.Text != `DDEAUTO Excel "C:\\book.xlsx" "R1C1"` {
		t.Errorf("field code note: %+v", got)
	}
}

// A MACROBUTTON field runs a macro when clicked: it is active content,
// a field that runs a macro, as go-fast-msbin and go-fast-rtf count it
// and as go-fast-odf counts a text:execute-macro field, in the body and
// a header, and said with the document's DDE fields. A GOTOBUTTON
// field only jumps inside the document, and is not counted. The code,
// which names the macro, is the field's note.
func TestWordMacroButton(t *testing.T) {
	res := func(s string) string { return run(text(s)) }
	pkg := ooxmltest.Docx(para(complexField(res("Cliquez ici"), ` MACROBUTTON Envoyer Cliquez ici `)) +
		para(simpleField(`macrobutton "Normal.NewMacros.Run" Click`, res("Click"))) +
		para(complexField(res("Fin"), `GOTOBUTTON Fin Aller à la fin`)) +
		para(complexField(res("12"), `DDE Excel "C:\\book.xlsx" "R1C1"`)))
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr",
		para(complexField(res("Save"), `MACROBUTTON Save Save`)))
	doc := word(t, pkg, nil)
	expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo,
		"3 fields that run a macro, 1 DDE field, which asks another program for data; none of it is run")
	var notes []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrStored] == gofastcore.StoredFieldCode {
			notes = append(notes, b.Text)
		}
	}
	if want := []string{"MACROBUTTON Save Save", "MACROBUTTON Envoyer Cliquez ici", `macrobutton "Normal.NewMacros.Run" Click`,
		"GOTOBUTTON Fin Aller à la fin", `DDE Excel "C:\\book.xlsx" "R1C1"`}; !slices.Equal(notes, want) {
		t.Errorf("field code notes %q, want %q", notes, want)
	}

	one := word(t, ooxmltest.Docx(para(simpleField(`MACROBUTTON Envoyer Envoyer`, res("Envoyer")))), nil)
	expectWarning(t, one, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo,
		"1 field that runs a macro; none of it is run")
}

// A HYPERLINK field whose address is javascript: or vbscript: runs a
// script when the link is followed: it is active content, an address
// that runs a script, as go-fast-html counts such a link and as
// go-fast-msbin and go-fast-rtf count the field, in pieces or in one, in
// the body and a footnote. A link to a place in the document or to a web
// address is not counted. The code is the field's note, and the address
// the link's.
func TestWordScriptLink(t *testing.T) {
	res := func(s string) string { return run(text(s)) }
	pkg := ooxmltest.Docx(para(complexField(res("Click"), ` HYPERLINK "javascript:alert(1)" `)) +
		para(simpleField(`HYPERLINK "VBScript:MsgBox(1)" \o "Tip"`, res("Box"))) +
		para(complexField(res("Place"), `HYPERLINK \l "javascript"`)) +
		para(complexField(res("Web"), `HYPERLINK "https://example.org/"`)) +
		para(run(text("Note."))+run(`<w:footnoteReference w:id="2"/>`)))
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+para(complexField(res("note"), `HYPERLINK "javascript:void(0)"`))+`</w:footnote>`)
	doc := word(t, pkg, &gofastcore.Options{Spans: true})
	expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo,
		"3 addresses that run a script (javascript:, vbscript:); none of it is run")
	var notes, hrefs []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrStored] == gofastcore.StoredFieldCode {
			notes = append(notes, b.Text)
		}
		for _, sp := range b.Spans {
			if sp.Href != "" {
				hrefs = append(hrefs, b.Text[sp.Start:sp.End]+" "+sp.Href)
			}
		}
	}
	if !slices.Contains(notes, `HYPERLINK "javascript:alert(1)"`) {
		t.Errorf("field code notes %q", notes)
	}
	if !slices.Contains(hrefs, "Click javascript:alert(1)") {
		t.Errorf("links %q", hrefs)
	}
}

// A file a field brings in that is also a picture or object counted as
// an external reference, a picture linked to a file that an
// INCLUDEPICTURE field shows or an object linked to one that a LINK
// field shows, is one place, counted once, as go-fast-msbin counts it.
func TestWordFieldsCountedOnce(t *testing.T) {
	drawing := func(attrs string) string {
		return run(`<w:drawing><wp:inline><wp:extent cx="914400" cy="457200"/><wp:docPr id="1" name="Picture 1"/>` +
			`<a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip ` + attrs + `/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`)
	}
	vml := func(id string) string {
		return run(`<w:pict><v:shape><v:imagedata r:id="` + id + `" o:title=""/></v:shape></w:pict>`)
	}
	object := func(image, ole string) string {
		return run(`<w:object><v:shape><v:imagedata r:id="` + image + `" o:title=""/></v:shape>` +
			`<o:OLEObject Type="Link" ProgID="Excel.Sheet.12" ShapeID="_x0000_i1025" DrawAspect="Content" r:id="` + ole + `" UpdateMode="Always"><o:LinkType>EnhancedMetaFile</o:LinkType></o:OLEObject></w:object>`)
	}
	build := func(body string) *ooxmltest.Package {
		pkg := ooxmltest.Docx(body)
		pkg.AddBytes("word/media/image1.png", "image/png", pngBytes(t, 4, 4))
		pkg.Rel("word/document.xml", ooxmltest.RelImage, "media/image1.png")                          // rId1
		pkg.ExternalRel("word/document.xml", ooxmltest.RelImage, "file:///C:/pictures/logo.png")      // rId2
		pkg.ExternalRel("word/document.xml", ooxmltest.RelOLEObject, "file:///C:/books/figures.xlsx") // rId3
		return pkg
	}
	external := func(body string) string {
		msgs, _ := warningsOf(word(t, build(body), nil), gofastcore.WarnInputExternalReference)
		if len(msgs) == 0 {
			return "none"
		}
		return msgs[0]
	}
	// The package's two relationships to files outside, a picture and an
	// object, are one place each where they are used, and one each if
	// nothing uses them. A field that brings in one of them, from its
	// result, is one place with it (same); any other is a place of its
	// own (apart).
	same := "2 references to files or addresses outside the document; nothing was fetched"
	apart := "3 references to files or addresses outside the document; nothing was fetched"
	cases := []struct {
		name, body, want string
	}{
		// The field and the relationship are one reference.
		{"INCLUDEPICTURE, linked picture", para(complexField(drawing(`r:link="rId2"`), `INCLUDEPICTURE "C:\\pictures\\logo.png" \d`)), same},
		{"INCLUDEPICTURE, picture linked and saved", para(complexField(drawing(`r:embed="rId1" r:link="rId2"`), `INCLUDEPICTURE "C:\\pictures\\logo.png"`)), same},
		{"INCLUDEPICTURE, VML", para(complexField(vml("rId2"), `INCLUDEPICTURE "C:\\pictures\\logo.png" \d`)), same},
		{"INCLUDEPICTURE, simple", para(simpleField(`INCLUDEPICTURE "C:\\pictures\\logo.png" \d`, vml("rId2"))), same},
		{"LINK, linked object", para(complexField(object("rId1", "rId3"), `LINK Excel.Sheet.12 "C:\\books\\figures.xlsx" "Sheet1!R1C1:R4C3" \a \p`)), same},
		{"LINK, simple", para(simpleField(`LINK Excel.Sheet.12 "C:\\books\\figures.xlsx" "" \a \p`, object("rId1", "rId3"))), same},
		{"result over paragraphs", para(run(`<w:fldChar w:fldCharType="begin"/>`)+run(`<w:instrText>INCLUDEPICTURE "logo.png" \d</w:instrText>`)+run(`<w:fldChar w:fldCharType="separate"/>`)) +
			para(drawing(`r:link="rId2"`)+run(`<w:fldChar w:fldCharType="end"/>`)), same},
		// Two references.
		{"INCLUDEPICTURE, embedded picture, and a linked one", para(complexField(drawing(`r:embed="rId1"`), `INCLUDEPICTURE "C:\\pictures\\logo.png"`)) + para(drawing(`r:link="rId2"`)), apart},
		{"INCLUDETEXT holding a linked picture", para(complexField(drawing(`r:link="rId2"`), `INCLUDETEXT "C:\\docs\\part.docx"`)), apart},
		{"LINK holding a linked picture", para(complexField(drawing(`r:link="rId2"`), `LINK Word.Document.12 "C:\\docs\\part.docx" ""`)), apart},
		{"INCLUDEPICTURE holding a linked object", para(complexField(object("rId1", "rId3"), `INCLUDEPICTURE "C:\\pictures\\logo.png"`)), apart},
		{"linked picture in the code", para(run(`<w:fldChar w:fldCharType="begin"/>`) + run(`<w:instrText>INCLUDEPICTURE "logo.png"</w:instrText>`) + drawing(`r:link="rId2"`) +
			run(`<w:fldChar w:fldCharType="separate"/>`) + run(`<w:fldChar w:fldCharType="end"/>`)), apart},
	}
	for _, c := range cases {
		if got := external(c.body); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	// In a header the field and its picture are one place too.
	pkg := ooxmltest.Docx(para(run(text("Body."))))
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr",
		para(complexField(vml("rId1"), `INCLUDEPICTURE "C:\\pictures\\logo.png" \d`)))
	pkg.ExternalRel("word/header1.xml", ooxmltest.RelImage, "file:///C:/pictures/logo.png")
	expectWarning(t, word(t, pkg, nil), gofastcore.WarnInputExternalReference, gofastcore.SeverityWarning, "1 reference to a file or address outside the document; nothing was fetched")
}

// A field's type is read by go-fast-core's fieldcode, as go-fast-msbin
// and go-fast-rtf read it: the first word ends at white space, at a
// backslash (a switch) or at a quote (an argument), so a code with no
// space after its type is counted. A first word in quotes is the text
// between them; a word only partly quoted is not a type.
func TestWordFieldType(t *testing.T) {
	res := func(s string) string { return run(text(s)) }
	cases := []struct {
		code     string
		external int
	}{
		{`INCLUDETEXT"C:\\docs\\part.docx"`, 1},
		{`INCLUDEPICTURE\d "logo.png"`, 1},
		{"LINK\r\nExcel.Sheet.12 \"C:\\\\book.xlsx\" \"Sheet1!R1C1\"", 1},
		{`"INCLUDE" "a.doc"`, 1},
		{`"include text" "a.doc"`, 0},
		{`IN"CLUDE" "a.doc"`, 0},
		{`INCLUDETEXTS "a.txt"`, 0},
	}
	for _, c := range cases {
		for _, body := range []string{para(complexField(res("r"), c.code)), para(simpleField(c.code, res("r")))} {
			if got := externalCount(t, word(t, ooxmltest.Docx(body), nil)); got != c.external {
				t.Errorf("%q: %d, want %d", c.code, got, c.external)
			}
		}
	}
	doc := word(t, ooxmltest.Docx(para(complexField(res("r"), `DDEAUTO"Excel" "C:\\book.xlsx" "R1C1"`))), nil)
	expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo, "1 DDE field, which asks another program for data; none of it is run")
}
