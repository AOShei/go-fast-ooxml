package gofastooxml_test

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	gofastooxml "github.com/go-fast-docs/go-fast-ooxml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

const (
	ctActiveX        = "application/vnd.ms-office.activeX+xml"
	relControl       = relBase + "control"
	relActiveXBinary = "http://schemas.microsoft.com/office/2006/relationships/activeXControlBinary"
)

// addControl adds an ActiveX control's part to pkg, named from source
// (the part that shows it) as dir/activeX/activeXn.xml, with the binary of
// its state if bin is not nil.
func addControl(pkg *ooxmltest.Package, source, dir string, n int, bin []byte) {
	name := fmt.Sprintf("activeX/activeX%d.xml", n)
	pkg.Add(dir+"/"+name, ctActiveX, `<ax:ocx xmlns:ax="http://schemas.microsoft.com/office/2006/activeX" xmlns:r="`+ooxmltest.NSRel+`" ax:classid="{8BD21D40-EC42-11CE-9E0D-00AA006002F3}" ax:persistence="persistStorage" r:id="rId1"/>`)
	rel := "../"
	if strings.Count(source, "/") == 1 {
		rel = ""
	}
	pkg.Rel(source, relControl, rel+name)
	if bin != nil {
		pkg.AddBytes(dir+"/"+strings.TrimSuffix(name, ".xml")+".bin", "application/vnd.ms-office.activeX", bin)
		pkg.Rel(dir+"/"+name, relActiveXBinary, fmt.Sprintf("activeX%d.bin", n))
	}
}

// A Word document's w:hyperlink to an address that runs a script
// (javascript:, vbscript:) is active content, counted with the HYPERLINK
// fields to one, as go-fast-html counts such a link, once for each of
// its relationships, whatever the options; a PRINT field sends code to
// the printer; each ActiveX control (a part of word/activeX) is counted
// as go-fast-rtf counts \objocx, and the binary of its state is handed
// to the child extractor, as rtf hands on the control's object. A
// CONTROL field, whose result shows the control, is not counted again.
func TestWordScriptHyperlinkPrintAndActiveX(t *testing.T) {
	res := func(s string) string { return run(text(s)) }
	link := func(id, s string) string { return `<w:hyperlink r:id="` + id + `">` + res(s) + `</w:hyperlink>` }
	pkg := ooxmltest.Docx(para(link("rId1", "Run")+link("rId2", "Box")+link("rId3", "Web")) +
		para(complexField(res(""), `PRINT \p page "0 0 moveto"`)) +
		para(complexField(res(""), `PRINTDATE`)) +
		para(complexField(`<w:r><w:object><w:control r:id="rId4" w:name="CheckBox1"/></w:object></w:r>`, `CONTROL Forms.CheckBox.1 \s`)))
	for i, target := range []string{"javascript:alert(1)", " VBScript:MsgBox(1)", "https://example.org/"} {
		if id := pkg.ExternalRel("word/document.xml", ooxmltest.RelHyperlink, target); id != fmt.Sprintf("rId%d", i+1) {
			t.Fatalf("relationship %s", id)
		}
	}
	addControl(pkg, "word/document.xml", "word", 1, []byte("state of the control"))
	addControl(pkg, "word/document.xml", "word", 2, nil)
	want := "2 ActiveX controls, 2 addresses that run a script (javascript:, vbscript:), 1 field that sends code to the printer; none of it is run"
	var got []string
	opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		got = append(got, name+" "+mime+" "+fmt.Sprint(size))
		d := gofastcore.New("")
		d.Warn(gofastcore.SeverityWarning, gofastcore.WarnChildUnsupported, "not read by this test")
		return d, nil
	}}
	doc := word(t, pkg, opts)
	expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo, want)
	if w := "activeX1.bin application/vnd.ms-office.activeX 20"; len(got) != 1 || got[0] != w {
		t.Errorf("handed on %q, want %q", got, w)
	}
	doc = word(t, pkg, &gofastcore.Options{Spans: true})
	expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo, want)
	if len(doc.Children) != 1 || doc.Children[0].Source.Name != "activeX1.bin" {
		t.Errorf("children %+v", doc.Children)
	}
}

// A PowerPoint link (a:hlinkClick) to an address that runs a script is
// active content, counted once for each relationship, as in a Word
// document; an ActiveX control of ppt/activeX is counted.
func TestPowerPointScriptLinkAndActiveX(t *testing.T) {
	linked := func(id int, link string) string {
		return strings.Replace(picture(id, "rId2", "", float64(10+100*id), 10, 50, 50, ""), `"/><p:cNvPicPr/>`, `">`+link+`</p:cNvPr><p:cNvPicPr/>`, 1)
	}
	pkg := deck(ooxmltest.Slide{Shapes: linked(2, `<a:hlinkClick r:id="rId3"/>`) + linked(3, `<a:hlinkClick r:id="rId4"/>`)})
	pkg.Rel("ppt/slides/slide1.xml", ooxmltest.RelImage, "../media/image1.png")                   // rId2
	pkg.ExternalRel("ppt/slides/slide1.xml", ooxmltest.RelHyperlink, "javascript:void(0)")        // rId3
	pkg.ExternalRel("ppt/slides/slide1.xml", ooxmltest.RelHyperlink, "https://example.org/slide") // rId4
	pkg.AddBytes("ppt/media/image1.png", "image/png", pngBytes(t, 4, 3))
	addControl(pkg, "ppt/slides/slide1.xml", "ppt", 1, nil)
	for _, opts := range []*gofastcore.Options{nil, {Spans: true}} {
		doc := powerpoint(t, pkg, opts)
		expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo,
			"1 ActiveX control, 1 address that runs a script (javascript:, vbscript:); none of it is run")
	}
}

// The binary of the state of a slide's or a sheet's ActiveX control is
// handed on when the document is read whole and when it is read a part
// at a time (File.Parts, then File.Children), as an embedded OLE object
// is.
func TestActiveXStateHandedOnAPartAtATime(t *testing.T) {
	slides := deck(ooxmltest.Slide{Shapes: picture(2, "rId2", "", 10, 10, 50, 50, "")})
	slides.Rel("ppt/slides/slide1.xml", ooxmltest.RelImage, "../media/image1.png")
	slides.AddBytes("ppt/media/image1.png", "image/png", pngBytes(t, 4, 3))
	addControl(slides, "ppt/slides/slide1.xml", "ppt", 1, []byte("state of the control"))
	sheets := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "a"))})
	addControl(sheets, firstSheet, "xl", 1, []byte("state of the control"))
	for name, pkg := range map[string]*ooxmltest.Package{"pptx": slides, "xlsx": sheets} {
		var got []string
		opts := &gofastcore.Options{Child: func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
			got = append(got, name+" "+fmt.Sprint(size))
			return gofastcore.New(""), nil
		}}
		doc, err := extract(t, pkg.Bytes(), opts)
		if err != nil {
			t.Fatal(err)
		}
		f, err := gofastooxml.OpenBytes(pkg.Bytes(), opts)
		if err != nil {
			t.Fatal(err)
		}
		for _, err := range f.Parts(context.Background()) {
			if err != nil {
				t.Fatal(err)
			}
		}
		children, err := f.Children(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if want := "activeX1.bin 20"; len(got) != 2 || got[0] != want || got[1] != want {
			t.Errorf("%s: handed on %q, want %q read whole and a part at a time", name, got, want)
		}
		if len(doc.Children) != 1 || len(children) != 1 || doc.Children[0].Source.Name != "activeX1.bin" || children[0].Source.Name != "activeX1.bin" {
			t.Errorf("%s: children read whole %d, a part at a time %d", name, len(doc.Children), len(children))
		}
	}
}

// An Excel cell's hyperlink to an address that runs a script is active
// content; an ActiveX control of xl/activeX is counted.
func TestExcelScriptLinkAndActiveX(t *testing.T) {
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "run"), xlStr("B1", "web")),
		Extra: `<hyperlinks><hyperlink ref="A1" r:id="rId1"/><hyperlink ref="B1" r:id="rId2"/></hyperlinks>`})
	if pkg.ExternalRel(firstSheet, ooxmltest.RelHyperlink, "vbscript:MsgBox(1)") != "rId1" ||
		pkg.ExternalRel(firstSheet, ooxmltest.RelHyperlink, "https://example.org/") != "rId2" {
		t.Fatal("relationship ids")
	}
	addControl(pkg, firstSheet, "xl", 1, nil)
	addControl(pkg, firstSheet, "xl", 2, nil)
	for _, opts := range []*gofastcore.Options{nil, {Spans: true}} {
		doc := excel(t, pkg, opts)
		expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo,
			"2 ActiveX controls, 1 address that runs a script (javascript:, vbscript:); none of it is run")
	}
}

// A Visio shape's link (a row of its Hyperlink section) to an address
// that runs a script is active content, each row once, whichever is the
// default, whatever the options.
func TestVisioScriptLink(t *testing.T) {
	links := `<Section N="Hyperlink"><Row N="Row_1"><Cell N="Address" V="javascript:go()"/></Row><Row N="Row_2"><Cell N="Address" V="https://example.com/b"/><Cell N="Default" V="1"/></Row></Section>`
	v := ooxmltest.Visio{Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: ooxmltest.VisioShape(1, 1, 1, 2, 1, links+ooxmltest.VisioText("go there")) +
		ooxmltest.VisioShape(2, 4, 1, 2, 1, `<Section N="Hyperlink"><Row N="Row_1"><Cell N="Address" V="vbscript:x"/></Row></Section>`)}}}
	for _, opts := range []*gofastcore.Options{nil, {Spans: true}} {
		doc := visio(t, v, opts)
		expectWarning(t, doc, gofastcore.WarnInputActiveContent, gofastcore.SeverityInfo,
			"2 addresses that run a script (javascript:, vbscript:); none of it is run")
	}
}

// A DATABASE field (the result of a query of a database) and an RD field
// (a file a table of contents or an index takes in) refer outside the
// document, as an INCLUDETEXT field does (go-fast-core's fieldcode).
func TestWordDatabaseAndRDFields(t *testing.T) {
	res := func(s string) string { return run(text(s)) }
	doc := word(t, ooxmltest.Docx(para(complexField(res("result"), `DATABASE \d "C:\\data\\orders.mdb" \s "SELECT * FROM Orders"`))+
		para(simpleField(`RD "chapter2.docx" \f`, res("")))+para(complexField(res("1"), `PAGE`))), nil)
	expectWarning(t, doc, gofastcore.WarnInputExternalReference, gofastcore.SeverityWarning, "2 references to files or addresses outside the document; nothing was fetched")
}
