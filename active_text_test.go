package gofastooxml_test

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/vba/vbatest"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// noteLines lists the notes of a document's parts as "text attr=value"
// for the attributes given.
func noteLines(doc *gofastcore.Document, attrs ...string) []string {
	var out []string
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Kind != gofastcore.KindNote {
				continue
			}
			line := fmt.Sprintf("%q", b.Text)
			for _, k := range attrs {
				if v := b.Attrs[k]; v != "" {
					line += " " + k + "=" + v
				}
			}
			out = append(out, line)
		}
	}
	return out
}

// A legacy form field that runs macros when it is entered or left
// (w:ffData/w:entryMacro, w:exitMacro) names them on its field's note,
// as go-fast-rtf and go-fast-msbin do (Attrs["entry_macro"],
// Attrs["exit_macro"]), and the field is counted once as a field that
// runs a macro, however many it names.
func TestWordFormFieldMacros(t *testing.T) {
	field := run(`<w:fldChar w:fldCharType="begin"><w:ffData><w:name w:val="Amount"/><w:enabled/><w:entryMacro w:val="CheckIn"/><w:exitMacro w:val="Module1.Total"/><w:textInput/></w:ffData></w:fldChar>`) +
		run(`<w:instrText xml:space="preserve"> FORMTEXT </w:instrText>`) + run(`<w:fldChar w:fldCharType="separate"/>`) +
		run(text("12")) + run(`<w:fldChar w:fldCharType="end"/>`)
	doc := word(t, ooxmltest.Docx(para(run(text("Amount: "))+field)), nil)
	got := noteLines(doc, gofastcore.AttrField, "entry_macro", "exit_macro")
	if want := `"FORMTEXT" field=Amount entry_macro=CheckIn exit_macro=Module1.Total`; strings.Join(got, "|") != want {
		t.Errorf("notes %q, want %q", got, want)
	}
	msgs, sev := warningsOf(doc, gofastcore.WarnInputActiveContent)
	if want := "1 field that runs a macro; none of it is run"; len(msgs) != 1 || msgs[0] != want || sev[0] != gofastcore.SeverityInfo {
		t.Errorf("input.active_content %q %v, want %q", msgs, sev, want)
	}
	if warned(doc, gofastcore.WarnInputUnreadContent) {
		t.Errorf("warnings %+v", doc.Warnings)
	}

	// A field with no code makes no note: the macros it names are
	// counted as content not read.
	bare := run(`<w:fldChar w:fldCharType="begin"><w:ffData><w:name w:val="Amount"/><w:entryMacro w:val="CheckIn"/></w:ffData></w:fldChar>`) +
		run(`<w:fldChar w:fldCharType="separate"/>`) + run(text("12")) + run(`<w:fldChar w:fldCharType="end"/>`)
	doc = word(t, ooxmltest.Docx(para(bare)), nil)
	if msgs, _ := warningsOf(doc, gofastcore.WarnInputUnreadContent); len(msgs) != 1 || msgs[0] != "1 field that runs a macro (what it runs)" {
		t.Errorf("input.unread_content %q", msgs)
	}
}

// An action of a Word drawing that starts a program, opens a file or
// runs a macro (a:hlinkClick of wp:docPr or of the picture's own
// properties, which Word writes both) is active content, counted once for
// the drawing, and what it does is read as text after the drawing's
// blocks (dml.ActionLines); it is not the picture's link.
func TestWordDrawingActions(t *testing.T) {
	click := `<a:hlinkClick xmlns:a="` + ooxmltest.NSDraw + `" r:id="rId9" action="ppaction://program"/>`
	drawing := run(`<w:drawing><wp:inline><wp:extent cx="914400" cy="457200"/><wp:docPr id="1" name="Picture 1" descr="Start">` + click + `</wp:docPr>` +
		`<a:graphic><a:graphicData><pic:pic><pic:nvPicPr><pic:cNvPr id="1" name="Picture 1">` + click + `</pic:cNvPr><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip r:embed="rId1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`)
	// A picture whose action names a macro by no name: nothing of what it
	// runs is text.
	nameless := run(`<w:drawing><wp:inline><wp:extent cx="914400" cy="457200"/><wp:docPr id="2" name="Picture 2">` +
		`<a:hlinkClick xmlns:a="` + ooxmltest.NSDraw + `" r:id="" action="ppaction://macro"/></wp:docPr>` +
		`<a:graphic><a:graphicData><pic:pic><pic:nvPicPr><pic:cNvPr id="2" name="Picture 2"/><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip r:embed="rId1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`)
	pkg := ooxmltest.Docx(para(run(text("Press ")) + drawing + nameless))
	pkg.AddBytes("word/media/image1.png", "image/png", pngBytes(t, 4, 4))
	pkg.Rel("word/document.xml", ooxmltest.RelImage, "media/image1.png") // rId1
	for pkg.ExternalRel("word/document.xml", ooxmltest.RelHyperlink, "C:/tools/run.exe") != "rId9" {
	}
	doc := word(t, pkg, &gofastcore.Options{Images: gofastcore.ImagesMeta})
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindCode {
			got = append(got, b.Text+" "+b.Attrs[gofastcore.AttrStored]+" "+b.Language)
		}
	}
	if want := "Action start program: C:/tools/run.exe macro "; strings.Join(got, "|") != want {
		t.Errorf("code %q, want %q", got, want)
	}
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindImage && b.Image.Href != "" {
			t.Errorf("the picture links to %q", b.Image.Href)
		}
	}
	msgs, _ := warningsOf(doc, gofastcore.WarnInputActiveContent)
	if want := "1 action that starts a program, opens a file or runs a macro (read as text into the stored part), 1 action that starts a program, opens a file or runs a macro named by other than text; none of it is run"; len(msgs) != 1 || msgs[0] != want {
		t.Errorf("input.active_content %q, want %q", msgs, want)
	}
	if msgs, _ := warningsOf(doc, gofastcore.WarnInputUnreadContent); len(msgs) != 1 || msgs[0] != "1 action whose target is not text" {
		t.Errorf("input.unread_content %q", msgs)
	}
}

// An action of a shape on a sheet, of the shape or of its text, that
// starts a program, opens a file or runs a macro is active content, and
// what it does is read as text at the shape's cell.
func TestExcelShapeActions(t *testing.T) {
	anchor := func(row int, sp string) string {
		return fmt.Sprintf(`<xdr:twoCellAnchor><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>`+
			`<xdr:to><xdr:col>4</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>%s<xdr:clientData/></xdr:twoCellAnchor>`, row, row+2, sp)
	}
	drawing := drawingHeader +
		anchor(1, `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="2" name="Button"><a:hlinkClick r:id="" action="ppaction://macro?name=Recalc"/></xdr:cNvPr><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr/><xdr:txBody><a:bodyPr/><a:lstStyle/>`+
			`<a:p><a:r><a:rPr lang="en-GB"/><a:t>Recalculate</a:t></a:r></a:p></xdr:txBody></xdr:sp>`) +
		anchor(5, `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="3" name="Text"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr/><xdr:txBody><a:bodyPr/><a:lstStyle/>`+
			`<a:p><a:r><a:rPr lang="en-GB"><a:hlinkClick r:id="rId1" action="ppaction://hlinkfile"/></a:rPr><a:t>Open the report</a:t></a:r></a:p></xdr:txBody></xdr:sp>`) +
		// A macro the action does not name, and a program with no
		// relationship: nothing of what they run is text.
		anchor(9, `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="4" name="Nameless"><a:hlinkClick r:id="" action="ppaction://macro"/></xdr:cNvPr><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr/></xdr:sp>`) +
		anchor(13, `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="5" name="Text"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr/><xdr:txBody><a:bodyPr/><a:lstStyle/>`+
			`<a:p><a:r><a:rPr lang="en-GB"><a:hlinkClick r:id="" action="ppaction://program"/></a:rPr><a:t>Run it</a:t></a:r></a:p></xdr:txBody></xdr:sp>`) +
		`</xdr:wsDr>`
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "cell")), Extra: `<drawing r:id="rId1"/>`})
	pkg.Rel(firstSheet, relBase+"drawing", "../drawings/drawing1.xml")
	pkg.Add("xl/drawings/drawing1.xml", ctDrawing, drawing)
	pkg.ExternalRel("xl/drawings/drawing1.xml", ooxmltest.RelHyperlink, "report.docx")
	doc := excel(t, pkg, nil)
	var got []string
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindCode && b.Attrs[gofastcore.AttrStored] == gofastcore.StoredMacro {
			got = append(got, b.Loc.Range+" "+b.Text)
		}
	}
	if want := "B2 Action run macro: Recalc|B6 Action open file: report.docx"; strings.Join(got, "|") != want {
		t.Errorf("notes %q, want %q", got, want)
	}
	msgs, _ := warningsOf(doc, gofastcore.WarnInputActiveContent)
	if want := "2 actions that start a program, open a file or run a macro (read as text into the stored part), 2 actions that start a program, open a file or run a macro named by other than text; none of it is run"; len(msgs) != 1 || msgs[0] != want {
		t.Errorf("input.active_content %q, want %q", msgs, want)
	}
	if msgs, _ := warningsOf(doc, gofastcore.WarnInputUnreadContent); len(msgs) != 1 || msgs[0] != "2 actions whose targets are not text" {
		t.Errorf("input.unread_content %q", msgs)
	}
}

// activeMime wraps a compound file as Word 2003 keeps a document's VBA
// project: an ActiveMime container, its stream compressed with zlib at
// 0x32.
func activeMime(t *testing.T, cfb []byte) []byte {
	t.Helper()
	head := make([]byte, 0x32)
	copy(head, "ActiveMime")
	binary.LittleEndian.PutUint16(head[0x1E:], 0x32-46)
	binary.LittleEndian.PutUint32(head[0x2E:], uint32(len(cfb)))
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(cfb)
	w.Close()
	return append(head, z.Bytes()...)
}

// The VBA project of a WordprocessingML 2003 document (w:docSuppData,
// w:binData w:name="editdata.mso", an ActiveMime container) is read as
// a .docm's is: its modules' code into the stored part. One that cannot
// be read is active content, and content not read.
func TestWordMLVBAProject(t *testing.T) {
	supp := func(data []byte) string {
		return `<w:docSuppData><w:binData w:name="editdata.mso">` + base64.StdEncoding.EncodeToString(data) + `</w:binData></w:docSuppData>`
	}
	project := vbatest.VBAProject(1252, vbatest.VBAModule{Name: "Module1", Code: "Attribute VB_Name = \"Module1\"\r\nSub AutoOpen()\r\n    MsgBox \"Hello\"\r\nEnd Sub\r\n"})
	doc, _ := readWord(t, wordDoc(supp(activeMime(t, project)), wpara("Text")), nil)
	var code []string
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Kind == gofastcore.KindCode {
				code = append(code, fmt.Sprint(p.Kind == gofastcore.PartStored)+" "+b.Attrs[gofastcore.AttrName]+" "+b.Language+" "+b.Text)
			}
		}
	}
	if want := "true Module1 vba Attribute VB_Name = \"Module1\"\nSub AutoOpen()\n    MsgBox \"Hello\"\nEnd Sub"; strings.Join(code, "|") != want {
		t.Errorf("code %q, want %q", code, want)
	}
	msgs, _ := warningsOf(doc, gofastcore.WarnInputActiveContent)
	if want := "1 VBA project (macros) (read as text into the stored part); none of it is run"; len(msgs) != 1 || msgs[0] != want {
		t.Errorf("input.active_content %q, want %q", msgs, want)
	}
	if warned(doc, gofastcore.WarnInputUnreadContent) {
		t.Errorf("warnings %+v", doc.Warnings)
	}

	for _, bad := range [][]byte{[]byte("not a container"), append([]byte("ActiveMime"), make([]byte, 64)...)} {
		doc, _ := readWord(t, wordDoc(supp(bad), wpara("Text")), nil)
		msgs, _ := warningsOf(doc, gofastcore.WarnInputActiveContent)
		if want := "1 VBA project (macros) not read; none of it is run"; len(msgs) != 1 || msgs[0] != want {
			t.Errorf("%q: input.active_content %q, want %q", bad[:10], msgs, want)
		}
		msgs, _ = warningsOf(doc, gofastcore.WarnInputUnreadContent)
		if want := "1 VBA project (macros) not read"; len(msgs) != 1 || msgs[0] != want {
			t.Errorf("%q: input.unread_content %q, want %q", bad[:10], msgs, want)
		}
	}
}

// A VBA module whose source text is empty (removed, so that only its
// compiled code runs, or none at all) is counted in input.unread_content
// at warning, in every format that holds a VBA project; the project is
// still active content, and the modules with source are read.
func TestVBAModuleWithNoSource(t *testing.T) {
	project := vbatest.VBAProject(1252,
		vbatest.VBAModule{Name: "Module1", Code: "Attribute VB_Name = \"Module1\"\r\nSub Main()\r\nEnd Sub\r\n"},
		vbatest.VBAModule{Name: "Stomped", Code: ""},
		vbatest.VBAModule{Name: "Blank", Code: "\r\n\r\n"})
	with := func(pkg *ooxmltest.Package, main string) []byte {
		pkg.Rel(main, relVBA, "vbaProject.bin")
		pkg.AddBytes(strings.TrimSuffix(main, "/"+main[strings.LastIndex(main, "/")+1:])+"/vbaProject.bin", ooxmltest.CTVBA, project)
		return pkg.Bytes()
	}
	files := map[string][]byte{
		"docx": with(ooxmltest.Docx(ooxmltest.Para("Body")), "word/document.xml"),
		"xlsx": with(ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "a"))}), "xl/workbook.xml"),
		"pptx": with(ooxmltest.Pptx(ooxmltest.Slide{Shapes: ooxmltest.TextShape(2, 10, 10, 200, 50, ooxmltest.DrawPara("Slide"))}), "ppt/presentation.xml"),
		"vsdx": with(ooxmltest.Visio{Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: ooxmltest.VisioShape(1, 1, 1, 2, 1, ooxmltest.VisioText("hello"))}}}.Package(), "visio/document.xml"),
		"xml":  wordDoc(`<w:docSuppData><w:binData w:name="editdata.mso">`+base64.StdEncoding.EncodeToString(activeMime(t, project))+`</w:binData></w:docSuppData>`, wpara("Text")),
	}
	for name, data := range files {
		doc, err := extract(t, data, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ooxmltest.CheckDocument(t, doc)
		var modules []string
		for _, b := range doc.Parts[len(doc.Parts)-1].Blocks {
			if b.Kind == gofastcore.KindCode {
				modules = append(modules, b.Attrs[gofastcore.AttrName])
			}
		}
		if strings.Join(modules, " ") != "Module1" {
			t.Errorf("%s: modules %q", name, modules)
		}
		msgs, sev := warningsOf(doc, gofastcore.WarnInputUnreadContent)
		if want := "2 VBA modules with no source text (their compiled code not read)"; len(msgs) != 1 || msgs[0] != want || sev[0] != gofastcore.SeverityWarning {
			t.Errorf("%s: input.unread_content %q %v, want %q", name, msgs, sev, want)
		}
		if msgs, _ := warningsOf(doc, gofastcore.WarnInputActiveContent); len(msgs) != 1 || !strings.Contains(msgs[0], "1 VBA project (macros) (read as text into the stored part)") {
			t.Errorf("%s: input.active_content %q", name, msgs)
		}
	}
}
