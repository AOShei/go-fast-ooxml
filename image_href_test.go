package gofastooxml_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// imageHrefs returns Image.Href of each image block of the document, in
// order.
func imageHrefs(doc *gofastcore.Document) []string {
	var out []string
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Image != nil {
				out = append(out, b.Image.Href)
			}
		}
	}
	return out
}

func expectHrefs(t *testing.T, what string, doc *gofastcore.Document, want ...string) {
	t.Helper()
	if got := imageHrefs(doc); strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
		t.Errorf("%s: image hrefs %q, want %q", what, got, want)
	}
}

// A picture that is itself a link gives where it links to (Image.Href),
// whether or not Options.Spans asks for the links of text: a picture with
// a link of its own (a:hlinkClick of wp:docPr or pic:cNvPr, a VML shape's href),
// and a picture in a hyperlink or in the result of a HYPERLINK field.
func TestWordImageHref(t *testing.T) {
	picture := func(docPr string) string {
		return `<w:drawing><wp:inline><wp:extent cx="914400" cy="457200"/><wp:docPr id="1" name="Picture 1">` + docPr + `</wp:docPr>` +
			`<a:graphic><a:graphicData><pic:pic><pic:nvPicPr><pic:cNvPr id="0" name="p"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="rId1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`
	}
	build := func(body string) *ooxmltest.Package {
		pkg := ooxmltest.Docx(body)
		pkg.AddBytes("word/media/image1.png", "image/png", pngBytes(t, 4, 4))
		pkg.Rel("word/document.xml", ooxmltest.RelImage, "media/image1.png")                       // rId1
		pkg.ExternalRel("word/document.xml", ooxmltest.RelHyperlink, "https://example.org/own")    // rId2
		pkg.ExternalRel("word/document.xml", ooxmltest.RelHyperlink, "https://example.org/around") // rId3
		pkg.ExternalRel("word/document.xml", ooxmltest.RelImage, "file:///C:/pictures/linked.png") // rId4
		return pkg
	}
	field := func(code, result string) string {
		return run(`<w:fldChar w:fldCharType="begin"/>`) + run(`<w:instrText xml:space="preserve">`+code+`</w:instrText>`) +
			run(`<w:fldChar w:fldCharType="separate"/>`) + result + run(`<w:fldChar w:fldCharType="end"/>`)
	}
	body := para(run(picture(`<a:hlinkClick xmlns:a="`+ooxmltest.NSDraw+`" r:id="rId2"/>`))) +
		para(`<w:hyperlink r:id="rId3">`+run(picture(""))+`</w:hyperlink>`) +
		para(`<w:hyperlink w:anchor="Figures">`+run(picture(""))+`</w:hyperlink>`) +
		para(field(` HYPERLINK "https://example.org/field" `, run(picture("")))) +
		para(field(` HYPERLINK \l "Top" `, run(picture("")))) +
		// Its own link comes before the hyperlink around it.
		para(`<w:hyperlink r:id="rId3">`+run(picture(`<a:hlinkClick xmlns:a="`+ooxmltest.NSDraw+`" r:id="rId2"/>`))+`</w:hyperlink>`) +
		para(run(`<w:pict><v:shape href="https://example.org/vml"><v:imagedata r:id="rId1" o:title=""/></v:shape></w:pict>`)) +
		para(`<w:hyperlink r:id="rId3">`+run(`<w:pict><v:shape><v:imagedata r:id="rId1" o:title=""/></v:shape></w:pict>`)+`</w:hyperlink>`) +
		// A picture not in the file is named by Attrs["href"]; where it
		// links to is apart from that.
		para(`<w:hyperlink r:id="rId3">`+run(strings.Replace(picture(""), `r:embed="rId1"`, `r:link="rId4"`, 1))+`</w:hyperlink>`) +
		// Not a link.
		para(run(picture("")))
	want := []string{"https://example.org/own", "https://example.org/around", "#Figures", "https://example.org/field", "#Top",
		"https://example.org/own", "https://example.org/vml", "https://example.org/around", "https://example.org/around", ""}
	doc := word(t, build(body), &gofastcore.Options{Spans: true})
	expectHrefs(t, "with spans", doc, want...)
	var linked *gofastcore.Block
	for i := range doc.Parts[0].Blocks {
		if b := &doc.Parts[0].Blocks[i]; b.Attrs["href"] != "" {
			linked = b
		}
	}
	if linked == nil || linked.Attrs["href"] != "file:///C:/pictures/linked.png" || linked.Image.Href != "https://example.org/around" {
		t.Errorf("a linked picture in a hyperlink: %+v", linked)
	}
	// Markdown writes the link around the picture.
	if md := doc.Markdown(); !strings.Contains(md, "[![](word/media/image1.png)](<https://example.org/own>)") {
		t.Errorf("markdown has no link around the picture:\n%s", md)
	}
	// Image.Href is a field of the image, not a span: it is given
	// without spans too.
	expectHrefs(t, "without spans", word(t, build(body), nil), want...)
}

// A PowerPoint picture with a click link (a:hlinkClick of p:cNvPr) gives
// where it links to; an action that starts a program, opens a file or
// runs a macro is active content, not a link. A picture a layout puts on
// every slide gives it on each.
func TestPowerPointImageHref(t *testing.T) {
	click := func(attrs string) string {
		return `<a:hlinkClick r:id="` + attrs + `/>`
	}
	linked := func(id int, link string) string {
		return strings.Replace(picture(id, "rId2", "", float64(10+100*id), 10, 50, 50, ""), `"/><p:cNvPicPr/>`, `">`+link+`</p:cNvPr><p:cNvPicPr/>`, 1)
	}
	pkg := deck(ooxmltest.Slide{Shapes: linked(2, click(`rId3"`)) + linked(3, click(`rId4" action="ppaction://program"`)) +
		linked(4, click(`" action="ppaction://hlinkshowjump?jump=nextslide"`)) + linked(5, "")}, ooxmltest.Slide{})
	pkg.Rel("ppt/slides/slide1.xml", ooxmltest.RelImage, "../media/image1.png")                     // rId2
	pkg.ExternalRel("ppt/slides/slide1.xml", ooxmltest.RelHyperlink, "https://example.org/slide")   // rId3
	pkg.ExternalRel("ppt/slides/slide1.xml", ooxmltest.RelHyperlink, "file:///C:/tools/report.exe") // rId4
	pkg.AddBytes("ppt/media/image1.png", "image/png", pngBytes(t, 4, 3))
	id := pkg.Rel("ppt/slideLayouts/slideLayout1.xml", ooxmltest.RelImage, "../media/image1.png")
	link := pkg.ExternalRel("ppt/slideLayouts/slideLayout1.xml", ooxmltest.RelHyperlink, "https://example.org/logo")
	pkg.Layout("", testLayout()+strings.Replace(picture(9, id, "", 600, 500, 50, 50, ""), `"/><p:cNvPicPr/>`, `">`+click(link+`"`)+`</p:cNvPr><p:cNvPicPr/>`, 1), "")

	doc := powerpoint(t, pkg, &gofastcore.Options{Spans: true})
	expectHrefs(t, "with spans", doc, "https://example.org/slide", "", "", "", "https://example.org/logo", "https://example.org/logo")
	if msgs, _ := warningsOf(doc, gofastcore.WarnInputActiveContent); len(msgs) != 1 || !strings.HasPrefix(msgs[0], "1 ") {
		t.Errorf("input.active_content: %q, want one action", msgs)
	}
	expectHrefs(t, "without spans", powerpoint(t, pkg, nil), "https://example.org/slide", "", "", "", "https://example.org/logo", "https://example.org/logo")
}

// An Excel picture with a click link gives where it links to: an address,
// or a place in the workbook, which Excel writes as a relationship
// outside the file ("#Sheet2!A1").
func TestExcelImageHref(t *testing.T) {
	anchor := func(row, link string) string {
		return `<xdr:oneCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>` + row + `</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from><xdr:ext cx="100" cy="100"/>` +
			`<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="3" name="Picture 1">` + link + `</xdr:cNvPr><xdr:cNvPicPr/></xdr:nvPicPr><xdr:blipFill><a:blip r:embed="rId1"/></xdr:blipFill><xdr:spPr/></xdr:pic><xdr:clientData/></xdr:oneCellAnchor>`
	}
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "cell")), Extra: `<drawing r:id="rId1"/>`})
	pkg.Rel(firstSheet, relBase+"drawing", "../drawings/drawing1.xml")
	pkg.Add("xl/drawings/drawing1.xml", ctDrawing, drawingHeader+anchor("1", `<a:hlinkClick r:id="rId2"/>`)+anchor("5", `<a:hlinkClick r:id="rId3"/>`)+anchor("9", "")+`</xdr:wsDr>`)
	pkg.Rel("xl/drawings/drawing1.xml", relBase+"image", "../media/image1.png")                      // rId1
	pkg.ExternalRel("xl/drawings/drawing1.xml", ooxmltest.RelHyperlink, "https://example.org/sales") // rId2
	pkg.ExternalRel("xl/drawings/drawing1.xml", ooxmltest.RelHyperlink, "#Totals!B2")                // rId3
	pkg.AddBytes("xl/media/image1.png", "image/png", pngBytes(t, 3, 2))
	expectHrefs(t, "with spans", excel(t, pkg, &gofastcore.Options{Spans: true}), "https://example.org/sales", "#Totals!B2", "")
	expectHrefs(t, "without spans", excel(t, pkg, nil), "https://example.org/sales", "#Totals!B2", "")
}

// A Visio picture shape with a link: the shape's link is the picture's.
func TestVisioImageHref(t *testing.T) {
	shape := func(id, links string) string {
		return `<Shape ID="` + id + `" Type="Foreign"><Cell N="PinX" V="` + id + `"/><Cell N="PinY" V="2"/><Cell N="Width" V="1"/><Cell N="Height" V="1"/>` +
			links + `<ForeignData ForeignType="Bitmap"><Rel r:id="pic1"/></ForeignData></Shape>`
	}
	v := ooxmltest.Visio{Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: shape("1", `<Section N="Hyperlink"><Row N="Row_1"><Cell N="Address" V="https://example.com/a"/><Cell N="SubAddress" V="part"/></Row></Section>`) + shape("3", "")}}}
	pkg := v.Package()
	pkg.RelID("visio/pages/page1.xml", "pic1", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image", "../media/image1.png")
	pkg.AddBytes("visio/media/image1.png", "image/png", pngBytes(t, 3, 2))
	for _, spans := range []bool{true, false} {
		doc, err := extract(t, pkg.Bytes(), &gofastcore.Options{Spans: spans})
		if err != nil {
			t.Fatal(err)
		}
		ooxmltest.CheckDocument(t, doc)
		expectHrefs(t, "spans "+strconv.FormatBool(spans), doc, "https://example.com/a#part", "")
	}
}
