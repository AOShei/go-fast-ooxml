package gofastooxml_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-ooxml/internal/ooxmltest"
)

// externalCount returns the number input.external_reference gives, 0 if
// the document has no such warning.
func externalCount(t *testing.T, doc *gofastcore.Document) int {
	t.Helper()
	msgs, _ := warningsOf(doc, gofastcore.WarnInputExternalReference)
	if len(msgs) == 0 {
		return 0
	}
	if len(msgs) > 1 {
		t.Errorf("input.external_reference given %d times: %q", len(msgs), msgs)
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.Fields(msgs[0])[0], ","))
	if err != nil {
		t.Fatalf("message %q: %v", msgs[0], err)
	}
	return n
}

// The addresses outside the file the tests below link to.
const (
	logoAddress  = "file:///C:/pictures/logo.png"
	bookAddress  = "file:///C:/books/figures.xlsx"
	clipAddress  = "file:///C:/clips/talk.mp4"
	otherAddress = "https://example.org/template.dotm"
)

// linkedDrawing is a Word run holding a picture whose image is the
// relationship id names (r:link, the picture is not in the file).
func linkedDrawing(id string) string {
	return run(`<w:drawing><wp:inline><wp:extent cx="914400" cy="457200"/><wp:docPr id="1" name="Picture 1"/>` +
		`<a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:link="` + id + `"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`)
}

// input.external_reference counts places, as every go-fast library does:
// each picture, object or field that refers outside the document, and
// each reference of the document itself (an attached template), once.
// The same address used in two places counts twice, as go-fast-msbin
// counts a .doc whose picture is linked twice. Linked pictures in
// headers, footers, footnotes, endnotes and comments count as in the
// body.
func TestWordExternalPlaces(t *testing.T) {
	alternate := func(id string) string {
		return run(`<mc:AlternateContent><mc:Choice Requires="wps"><w:drawing><wp:inline><wp:extent cx="914400" cy="457200"/><wp:docPr id="2" name="Picture 2"/>` +
			`<a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:link="` + id + `"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></mc:Choice>` +
			`<mc:Fallback><w:pict><v:shape><v:imagedata r:id="` + id + `" o:title=""/></v:shape></w:pict></mc:Fallback></mc:AlternateContent>`)
	}
	withLogo := func(body string) *ooxmltest.Package {
		pkg := ooxmltest.Docx(body)
		pkg.ExternalRel("word/document.xml", ooxmltest.RelImage, logoAddress) // rId1
		return pkg
	}
	withTemplate := func(pkg *ooxmltest.Package) *ooxmltest.Package {
		pkg.Rel("word/document.xml", ooxmltest.RelSettings, "settings.xml")
		pkg.Add("word/settings.xml", ooxmltest.CTSettings, `<w:settings`+ooxmltest.WordNS+`><w:attachedTemplate r:id="rId1"/></w:settings>`)
		pkg.ExternalRel("word/settings.xml", ooxmltest.RelTemplate, otherAddress)
		return pkg
	}
	// in puts a paragraph with a picture linked to the logo in a part of
	// its own, which has the relationship.
	in := func(name, ct, relType, root, wrap string) *ooxmltest.Package {
		pkg := ooxmltest.Docx(para(run(text("Body."))))
		pkg.WordPart(name, ct, relType, root, strings.Replace(wrap, "%", para(linkedDrawing("rId1")), 1))
		pkg.ExternalRel("word/"+name, ooxmltest.RelImage, logoAddress)
		return pkg
	}
	none := &gofastcore.Options{Images: gofastcore.ImagesNone}
	cases := []struct {
		name string
		pkg  *ooxmltest.Package
		opts *gofastcore.Options
		want int
	}{
		{"a linked picture", withLogo(para(linkedDrawing("rId1"))), nil, 1},
		{"one picture used twice", withLogo(para(linkedDrawing("rId1")) + para(linkedDrawing("rId1"))), nil, 2},
		{"one picture used twice, pictures not asked for", withLogo(para(linkedDrawing("rId1")) + para(linkedDrawing("rId1"))), none, 2},
		{"a relationship nothing uses", withLogo(para(run(text("No picture.")))), nil, 1},
		{"an attached template", withTemplate(ooxmltest.Docx(para(run(text("Body."))))), nil, 1},
		{"a template and a picture used twice", withTemplate(withLogo(para(linkedDrawing("rId1")) + para(linkedDrawing("rId1")))), nil, 3},
		// The same picture in two forms, for new readers and for old.
		{"alternate content", withLogo(para(alternate("rId1"))), nil, 1},
		{"alternate content, pictures not asked for", withLogo(para(alternate("rId1"))), none, 1},
		{"a header", in("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", "%"), nil, 1},
		{"a footer", in("footer1.xml", ooxmltest.CTFooter, ooxmltest.RelFooter, "ftr", "%"), nil, 1},
		{"a footnote", in("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes", `<w:footnote w:id="1">%</w:footnote>`), nil, 1},
		{"an endnote", in("endnotes.xml", ooxmltest.CTEndnotes, ooxmltest.RelEndnotes, "endnotes", `<w:endnote w:id="1">%</w:endnote>`), nil, 1},
		{"a comment", in("comments.xml", ooxmltest.CTComments, ooxmltest.RelComments, "comments", `<w:comment w:id="0" w:author="A">%</w:comment>`), nil, 1},
	}
	for _, c := range cases {
		if got := externalCount(t, word(t, c.pkg, c.opts)); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}

	// A linked object is one place, with its stand-in picture in the
	// file; a chart linked to a workbook outside is one.
	object := ooxmltest.Docx(para(run(`<w:object><v:shape><v:imagedata r:id="rId1" o:title=""/></v:shape>` +
		`<o:OLEObject Type="Link" ProgID="Excel.Sheet.12" r:id="rId2" UpdateMode="Always"/></w:object>`)))
	object.Rel("word/document.xml", ooxmltest.RelImage, "media/image1.png")
	object.AddBytes("word/media/image1.png", "image/png", pngBytes(t, 4, 4))
	object.ExternalRel("word/document.xml", ooxmltest.RelOLEObject, bookAddress)
	if got := externalCount(t, word(t, object, nil)); got != 1 {
		t.Errorf("a linked object: %d, want 1", got)
	}
	drawing := `<w:drawing><wp:inline><wp:extent cx="5486400" cy="3200400"/><wp:docPr id="1" name="Chart 7"/>` +
		`<a:graphic><a:graphicData uri="` + chartURI + `"><c:chart` + chartNS + ` r:id="rId1"/></a:graphicData></a:graphic></wp:inline></w:drawing>`
	linkedChart := ooxmltest.Docx(para(run(drawing)))
	linkedChart.Rel("word/document.xml", relChart, "charts/chart1.xml")
	linkedChart.Add("word/charts/chart1.xml", ctChart, quarterly)
	linkedChart.ExternalRel("word/charts/chart1.xml", ooxmltest.RelOLEObject, bookAddress)
	if got := externalCount(t, word(t, linkedChart, nil)); got != 1 {
		t.Errorf("a linked chart: %d, want 1", got)
	}
}

// PowerPoint counts the same places: on slides, and once each on the
// layouts and masters, however many slides show them; nothing on a notes
// page.
func TestPowerPointExternalPlaces(t *testing.T) {
	linked := func(slides ...ooxmltest.Slide) *ooxmltest.Package {
		pkg := deck(slides...)
		for i := range slides {
			pkg.ExternalRel("ppt/slides/slide"+strconv.Itoa(i+1)+".xml", ooxmltest.RelImage, logoAddress) // rId2, after the layout
		}
		return pkg
	}
	once := ooxmltest.Slide{Shapes: picture(2, "rId2", "", 100, 100, 200, 150, "")}
	twice := ooxmltest.Slide{Shapes: picture(2, "rId2", "", 100, 100, 200, 150, "") + picture(3, "rId2", "", 400, 100, 100, 100, "")}
	if got := externalCount(t, powerpoint(t, linked(once), nil)); got != 1 {
		t.Errorf("a linked picture: %d, want 1", got)
	}
	if got := externalCount(t, powerpoint(t, linked(twice), nil)); got != 2 {
		t.Errorf("one picture twice on a slide: %d, want 2", got)
	}
	if got := externalCount(t, powerpoint(t, linked(twice), &gofastcore.Options{Images: gofastcore.ImagesNone})); got != 2 {
		t.Errorf("one picture twice on a slide, pictures not asked for: %d, want 2", got)
	}
	if got := externalCount(t, powerpoint(t, linked(once, once), nil)); got != 2 {
		t.Errorf("a linked picture on two slides: %d, want 2", got)
	}

	// A picture on the layout, shown on both slides, is one place.
	layout := deck(ooxmltest.Slide{}, ooxmltest.Slide{})
	id := layout.ExternalRel("ppt/slideLayouts/slideLayout1.xml", ooxmltest.RelImage, logoAddress)
	layout.Layout("", testLayout()+picture(9, id, "", 10, 10, 50, 50, ""), "")
	if got := externalCount(t, powerpoint(t, layout, nil)); got != 1 {
		t.Errorf("a linked picture on the layout: %d, want 1", got)
	}

	// Speaker notes are text: a notes page's references are not
	// counted.
	notes := deck(ooxmltest.Slide{Notes: noteShapes(dpara("", plain("Say this.")))})
	notes.ExternalRel("ppt/notesSlides/notesSlide1.xml", ooxmltest.RelImage, logoAddress)
	if got := externalCount(t, powerpoint(t, notes, nil)); got != 0 {
		t.Errorf("a notes page: %d, want 0", got)
	}

	// A linked object, and a video clip that both its references name.
	frame := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Object 3"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>` +
		ooxmltest.Xfrm(10, 10, 100, 100) + `<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/presentationml/2006/ole">` +
		`<p:oleObj progId="Excel.Sheet.12" r:id="rId2"><p:link updateAutomatic="1"/></p:oleObj></a:graphicData></a:graphic></p:graphicFrame>`
	if got := externalCount(t, powerpoint(t, linked(ooxmltest.Slide{Shapes: frame}), nil)); got != 1 {
		t.Errorf("a linked object: %d, want 1", got)
	}
	video := `<p:pic><p:nvPicPr><p:cNvPr id="5" name="talk"/><p:cNvPicPr/><p:nvPr><a:videoFile r:link="rId2"/>` +
		`<p:extLst><p:ext uri="{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}"><p14:media xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main" r:link="rId3"/></p:ext></p:extLst></p:nvPr></p:nvPicPr>` +
		`<p:blipFill><a:blip r:embed="rId4"/></p:blipFill><p:spPr>` + ooxmltest.Xfrm(10, 10, 100, 100) + `</p:spPr></p:pic>`
	clip := deck(ooxmltest.Slide{Shapes: video})
	clip.ExternalRel("ppt/slides/slide1.xml", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/video", clipAddress) // rId2
	clip.ExternalRel("ppt/slides/slide1.xml", "http://schemas.microsoft.com/office/2007/relationships/media", clipAddress)              // rId3
	clip.Rel("ppt/slides/slide1.xml", ooxmltest.RelImage, "../media/poster.png")                                                        // rId4
	if got := externalCount(t, powerpoint(t, clip, nil)); got != 1 {
		t.Errorf("a linked video clip: %d, want 1", got)
	}

	// The same object in two forms, the second with the picture of it,
	// as PowerPoint writes a linked object: one place, and the picture
	// is given.
	alternate := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Object 3"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>` +
		ooxmltest.Xfrm(10, 10, 100, 100) + `<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/presentationml/2006/ole">` +
		`<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice xmlns:v="urn:schemas-microsoft-com:vml" Requires="v">` +
		`<p:oleObj progId="Excel.Sheet.12" r:id="rId2"><p:link updateAutomatic="1"/></p:oleObj></mc:Choice>` +
		`<mc:Fallback><p:oleObj progId="Excel.Sheet.12" r:id="rId2"><p:link updateAutomatic="1"/>` + picture(5, "rId3", "", 10, 10, 100, 100, "") +
		`</p:oleObj></mc:Fallback></mc:AlternateContent></a:graphicData></a:graphic></p:graphicFrame>`
	object := linked(ooxmltest.Slide{Shapes: alternate})
	object.Rel("ppt/slides/slide1.xml", ooxmltest.RelImage, "../media/image1.png") // rId3
	object.AddBytes("ppt/media/image1.png", "image/png", pngBytes(t, 4, 3))
	doc := powerpoint(t, object, nil)
	if got := externalCount(t, doc); got != 1 {
		t.Errorf("a linked object in two forms: %d, want 1", got)
	}
	if len(doc.Parts[0].Blocks) != 1 || doc.Parts[0].Blocks[0].Kind != gofastcore.KindImage {
		t.Errorf("a linked object in two forms: blocks %+v", doc.Parts[0].Blocks)
	}
	// A picture in two forms, read twice when the first gives nothing,
	// then the picture again: two places.
	pictures := `<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="p14">` +
		picture(2, "rId2", "", 10, 10, 50, 50, "") + `</mc:Choice><mc:Fallback>` + picture(3, "rId2", "", 10, 10, 50, 50, "") +
		`</mc:Fallback></mc:AlternateContent>` + picture(4, "rId2", "", 100, 10, 50, 50, "")
	if got := externalCount(t, powerpoint(t, linked(ooxmltest.Slide{Shapes: pictures}), &gofastcore.Options{Images: gofastcore.ImagesNone})); got != 2 {
		t.Errorf("a picture in two forms, and again: %d, want 2", got)
	}
}

// Excel counts its links to other workbooks once each, a sheet's own
// references once each, and the pictures and charts of its drawings.
func TestExcelExternalPlaces(t *testing.T) {
	anchor := func(row int, inner string) string {
		return `<xdr:oneCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>` + strconv.Itoa(row) +
			`</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from><xdr:ext cx="100" cy="100"/>` + inner + `<xdr:clientData/></xdr:oneCellAnchor>`
	}
	pic := `<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="3" name="Picture 1"/><xdr:cNvPicPr/></xdr:nvPicPr><xdr:blipFill><a:blip r:link="rId1"/></xdr:blipFill><xdr:spPr/></xdr:pic>`
	chartFrame := `<xdr:graphicFrame><xdr:nvGraphicFramePr><xdr:cNvPr id="4" name="Chart 1"/></xdr:nvGraphicFramePr><a:graphic><a:graphicData><c:chart r:id="rId2"/></a:graphicData></a:graphic></xdr:graphicFrame>`
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "cell")), Extra: `<drawing r:id="rId1"/>`})
	pkg.Rel(firstSheet, relBase+"drawing", "../drawings/drawing1.xml")
	pkg.ExternalRel(firstSheet, ooxmltest.RelOLEObject, bookAddress) // an object linked to a workbook
	pkg.Add("xl/drawings/drawing1.xml", ctDrawing, drawingHeader+anchor(1, pic)+anchor(5, pic)+anchor(10, chartFrame)+`</xdr:wsDr>`)
	pkg.ExternalRel("xl/drawings/drawing1.xml", relBase+"image", logoAddress)
	pkg.Rel("xl/drawings/drawing1.xml", relBase+"chart", "../charts/chart1.xml")
	pkg.Add("xl/charts/chart1.xml", ctChart, quarterly)
	pkg.ExternalRel("xl/charts/chart1.xml", ooxmltest.RelOLEObject, bookAddress)
	// The object, the picture twice, the chart's workbook.
	if got := externalCount(t, excel(t, pkg, nil)); got != 4 {
		t.Errorf("a sheet: %d, want 4", got)
	}

	// A picture in two forms, read twice when the first gives nothing,
	// then the picture again: two places.
	pkg = ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "cell")), Extra: `<drawing r:id="rId1"/>`})
	pkg.Rel(firstSheet, relBase+"drawing", "../drawings/drawing1.xml")
	pkg.Add("xl/drawings/drawing1.xml", ctDrawing, drawingHeader+`<mc:AlternateContent><mc:Choice Requires="a14">`+anchor(1, pic)+`</mc:Choice>`+
		`<mc:Fallback>`+anchor(1, pic)+`</mc:Fallback></mc:AlternateContent>`+anchor(5, pic)+`</xdr:wsDr>`)
	pkg.ExternalRel("xl/drawings/drawing1.xml", relBase+"image", logoAddress)
	if got := externalCount(t, excel(t, pkg, &gofastcore.Options{Images: gofastcore.ImagesNone})); got != 2 {
		t.Errorf("a picture in two forms, and again: %d, want 2", got)
	}
}

// Visio counts each shape whose foreign data is outside the file, and a
// master's once, however many shapes are instances of it.
func TestVisioExternalPlaces(t *testing.T) {
	foreign := func(id int) string {
		return `<Shape ID="` + strconv.Itoa(id) + `" Type="Foreign"><Cell N="PinX" V="2"/><Cell N="PinY" V="2"/><Cell N="Width" V="2"/><Cell N="Height" V="2"/>` +
			`<ForeignData ForeignType="Object"><Rel r:id="rId1"/></ForeignData></Shape>`
	}
	v := ooxmltest.Visio{Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: foreign(1) + foreign(2)}}}
	pkg := v.Package()
	pkg.ExternalRel("visio/pages/page1.xml", ooxmltest.RelOLEObject, bookAddress)
	doc, err := extract(t, pkg.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := externalCount(t, doc); got != 2 {
		t.Errorf("one object on two shapes: %d, want 2", got)
	}

	instance := func(id int) string {
		return `<Shape ID="` + strconv.Itoa(id) + `" Master="1"><Cell N="PinX" V="` + strconv.Itoa(id) + `"/><Cell N="PinY" V="2"/></Shape>`
	}
	v = ooxmltest.Visio{
		Pages:   []ooxmltest.VisioPage{{Name: "P", Shapes: instance(1) + instance(2)}},
		Masters: []ooxmltest.VisioMaster{{Name: "Linked", Shapes: foreign(5)}},
	}
	pkg = v.Package()
	pkg.ExternalRel("visio/masters/master1.xml", ooxmltest.RelOLEObject, bookAddress)
	doc, err = extract(t, pkg.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := externalCount(t, doc); got != 1 {
		t.Errorf("a master's object, two instances: %d, want 1", got)
	}
}
