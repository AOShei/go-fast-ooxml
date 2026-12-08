package gofastooxml_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// What speaker notes are, in .pptx as go-fast-msbin reads them in .ppt:
// text with its formatting. The text of every shape of a notes page is
// read, in the order the shapes of a slide are read in, and its tables;
// its header and footer follow; the date and the page number, which
// PowerPoint fills in when it prints, are not read. Pictures, charts,
// SmartArt, objects and clips are counted as not read.

// notesMaster adds a notes master whose placeholders are where the
// placeholders of the notes pages take their places from.
func notesMaster(pkg *ooxmltest.Package) {
	const presNS = ` xmlns:a="` + ooxmltest.NSDraw + `" xmlns:r="` + ooxmltest.NSRel + `" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	at := func(y float64) string { return ooxmltest.Xfrm(40, y, 460, 40) }
	pkg.Add("ppt/notesMasters/notesMaster1.xml", "application/vnd.openxmlformats-officedocument.presentationml.notesMaster+xml",
		`<p:notesMaster`+presNS+`><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`+
			ooxmltest.Shape(2, ph("hdr", 1), at(0), ooxmltest.TextBody(dpara("")))+
			ooxmltest.Shape(3, ph("sldImg", 2), at(60), "")+
			ooxmltest.Shape(4, ph("body", 3), at(300), ooxmltest.TextBody(dpara("", plain("Click to edit Master text styles"))))+
			ooxmltest.Shape(5, ph("ftr", 4), at(680), ooxmltest.TextBody(dpara("")))+
			ooxmltest.Shape(6, ph("sldNum", 5), at(680), ooxmltest.TextBody(dpara("", plain("‹#›"))))+
			`</p:spTree></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:notesMaster>`)
	pkg.Rel("ppt/presentation.xml", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesMaster", "notesMasters/notesMaster1.xml")
}

func TestPowerPointNotesAreTheTextOfEveryShape(t *testing.T) {
	notes := ooxmltest.Shape(2, ph("sldImg", 2), "", "") +
		// The header comes first in the file, and is given after the
		// notes, as the notes master's is.
		ooxmltest.Shape(7, ph("hdr", 6), "", ooxmltest.TextBody(dpara("", plain("Notes header")))) +
		// The body placeholder has no place of its own: it takes the
		// notes master's, half way down the page.
		ooxmltest.Shape(3, ph("body", 3), "", ooxmltest.TextBody(dpara("", plain("Say this.")), dpara(""), dpara("", plain("Then this.")))) +
		box(4, 40, 500, 460, 40, "", dpara("", plain("A text box below the notes"))) +
		box(5, 40, 100, 460, 40, "", dpara("", plain("A text box above them"))) +
		// Another placeholder, and a group's text.
		ooxmltest.Shape(6, ph("", 7), ooxmltest.Xfrm(40, 560, 460, 40), ooxmltest.TextBody(dpara("", plain("Another placeholder")))) +
		`<p:grpSp><p:nvGrpSpPr><p:cNvPr id="10" name="Group"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		box(11, 40, 620, 460, 30, "", dpara("", plain("In a group"))) + `</p:grpSp>` +
		// A text box of the page's own with the slide's number: it shows
		// the number, as on a slide.
		box(12, 40, 700, 460, 20, "", dpara("", plain("Page "), `<a:fld id="{1}" type="slidenum"><a:rPr lang="en-US"/><a:t>9</a:t></a:fld>`)) +
		// The date and the number are filled in when the page is printed.
		ooxmltest.Shape(8, ph("dt", 4), "", ooxmltest.TextBody(dpara("", plain("1/12/2026")))) +
		ooxmltest.Shape(9, ph("sldNum", 5), "", ooxmltest.TextBody(dpara("", plain("7"))))
	pkg := deck(ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Slide text"))), Notes: notes})
	notesMaster(pkg)
	doc := powerpoint(t, pkg, nil)
	expectSlides(t, doc,
		`slide 1 ""`,
		`  paragraph "Slide text"`,
		`  note "A text box above them" type=speaker`,
		`  note "Say this." type=speaker`,
		`  note "Then this." type=speaker`,
		`  note "A text box below the notes" type=speaker`,
		`  note "Another placeholder" type=speaker`,
		`  note "In a group" type=speaker`,
		`  note "Page 1" type=speaker`,
		`  header "Notes header"`,
	)
	if len(doc.Warnings) != 0 {
		t.Errorf("warnings: %v", doc.Warnings)
	}

	// Without a notes master the placeholders have no place: they come
	// after the shapes that have one, in the order of the file.
	doc = powerpoint(t, deck(ooxmltest.Slide{Notes: notes}), nil)
	expectSlides(t, doc,
		`slide 1 ""`,
		`  note "A text box above them" type=speaker`,
		`  note "A text box below the notes" type=speaker`,
		`  note "Another placeholder" type=speaker`,
		`  note "In a group" type=speaker`,
		`  note "Page 1" type=speaker`,
		`  note "Say this." type=speaker`,
		`  note "Then this." type=speaker`,
		`  header "Notes header"`,
	)
}

// The notes keep their formatting and their links: the notes page's
// relationships are read for the addresses of links, and nothing on it
// is counted as referring outside the file.
func TestPowerPointNotesFormattingAndLinks(t *testing.T) {
	notes := noteShapes(dpara("", plain("Read "), drun(` b="1"`, "", "the report"), plain(" at "),
		drun("", `<a:hlinkClick r:id="rId2"/>`, "this address"), plain(".")))
	pkg := deck(ooxmltest.Slide{Notes: notes + picture(9, "rId1", "", 40, 600, 100, 100, "")})
	const page = "ppt/notesSlides/notesSlide1.xml"
	pkg.ExternalRel(page, ooxmltest.RelImage, logoAddress)
	pkg.ExternalRel(page, ooxmltest.RelHyperlink, "https://example.com/report")
	doc := powerpoint(t, pkg, &gofastcore.Options{Spans: true})
	expectSlides(t, doc,
		`slide 1 ""`,
		`  note "Read the report at this address." ["the report" bold] ["this address" ->https://example.com/report] type=speaker`,
		`  header "A header of the notes page"`,
	)
	if got := externalCount(t, doc); got != 0 {
		t.Errorf("input.external_reference: %d, want 0", got)
	}
	if msgs, _ := warningsOf(doc, gofastcore.WarnInputUnreadContent); strings.Join(msgs, "|") != "1 picture in speaker notes" {
		t.Errorf("input.unread_content: %q", msgs)
	}
	// Without spans the relationships are not needed, and the text is
	// the same.
	doc = powerpoint(t, pkg, nil)
	expectSlides(t, doc,
		`slide 1 ""`,
		`  note "Read the report at this address." type=speaker`,
		`  header "A header of the notes page"`,
	)
}

// A table on a notes page is a table, as on a slide, with the name of its
// frame.
func TestPowerPointNotesTables(t *testing.T) {
	notes := noteShapes(dpara("", plain("The figures:"))) +
		tableFrame(8, 40, 600, 460, 60, `<a:tblPr firstRow="1"/>`, trow(tc("Year"), tc("Sales")), trow(tc("2026"), tc("12")))
	pkg := deck(ooxmltest.Slide{Notes: notes})
	notesMaster(pkg)
	expectLines(t, renderSlides(powerpoint(t, pkg, nil), true),
		`slide 1 ""`,
		`  note "The figures:" type=speaker`,
		`  table name=Table 8 header=1 [["Year" "Sales"] ["2026" "12"]]`,
		`  header "A header of the notes page"`,
	)
}

// Pictures, charts, SmartArt, objects and clips on a notes page are not
// read, and are counted, each once.
func TestPowerPointNotesContentThatIsNotRead(t *testing.T) {
	ole := func(inner string) string {
		return `<p:oleObj name="Worksheet" r:id="rId3" progId="Excel.Sheet.12"><p:embed/>` + inner + `</p:oleObj>`
	}
	preview := picture(21, "rId1", "", 40, 300, 200, 100, "")
	video := `<p:pic><p:nvPicPr><p:cNvPr id="22" name="Clip"/><p:cNvPicPr/><p:nvPr><a:videoFile r:link="rId4"/></p:nvPr></p:nvPicPr>` +
		`<p:blipFill><a:blip r:embed="rId1"/></p:blipFill><p:spPr>` + ooxmltest.Xfrm(300, 300, 100, 80) + rectGeom + `</p:spPr></p:pic>`
	notes := noteShapes(dpara("", plain("Talk over the chart."))) +
		picture(20, "rId1", "A photograph", 40, 500, 100, 100, "") +
		frame(23, 40, 600, 200, 100, chartURI, `<c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rId2"/>`) +
		frame(24, 40, 650, 200, 100, diagramURI, `<dgm:relIds`+dgmNS+` r:dm="rId2" r:lo="rId2" r:qs="rId2" r:cs="rId2"/>`) +
		// An object in two forms, each with a picture of it: one object.
		frame(25, 40, 300, 200, 100, "http://schemas.openxmlformats.org/presentationml/2006/ole",
			`<mc:AlternateContent><mc:Choice Requires="v">`+ole(preview)+`</mc:Choice><mc:Fallback>`+ole(preview)+`</mc:Fallback></mc:AlternateContent>`) +
		video
	pkg := deck(ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Slide"))), Notes: notes})
	doc := powerpoint(t, pkg, nil)
	expectSlides(t, doc,
		`slide 1 ""`,
		`  paragraph "Slide"`,
		`  note "Talk over the chart." type=speaker`,
		`  header "A header of the notes page"`,
	)
	var codes []string
	for _, w := range doc.Warnings {
		codes = append(codes, w.Code+": "+w.Message)
	}
	want := "input.unread_content: 1 SmartArt diagram in speaker notes, 1 audio or video clip in speaker notes, 1 chart in speaker notes, 1 object in speaker notes, 1 picture in speaker notes"
	if strings.Join(codes, "\n") != want {
		t.Errorf("warnings:\n %s\nwant:\n %s", strings.Join(codes, "\n "), want)
	}
}

// What the notes master holds besides its header, footer and text, which
// it puts on every notes page, is counted as a notes page's is, once
// for the notes master however many notes pages there are; it is read
// with the notes, so a presentation with no notes does not count it.
func TestPowerPointNotesMasterContentThatIsNotRead(t *testing.T) {
	const presNS = ` xmlns:a="` + ooxmltest.NSDraw + `" xmlns:r="` + ooxmltest.NSRel + `" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	ole := `<p:oleObj name="Worksheet" r:id="rId3" progId="Excel.Sheet.12"><p:embed/>` + picture(21, "rId1", "", 40, 300, 200, 100, "") + `</p:oleObj>`
	build := func(notes ...string) *ooxmltest.Package {
		slides := make([]ooxmltest.Slide, len(notes))
		for i, n := range notes {
			slides[i] = ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Slide"))), Notes: n}
		}
		pkg := deck(slides...)
		pkg.Add("ppt/notesMasters/notesMaster1.xml", "application/vnd.openxmlformats-officedocument.presentationml.notesMaster+xml",
			`<p:notesMaster`+presNS+`><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`+
				ooxmltest.Shape(2, ph("body", 3), ooxmltest.Xfrm(40, 300, 460, 40), ooxmltest.TextBody(dpara("", plain("Click to edit Master text styles"))))+
				picture(10, "rId1", "A logo", 40, 700, 50, 20, "")+
				frame(11, 40, 600, 200, 100, chartURI, `<c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rId2"/>`)+
				frame(12, 40, 650, 200, 100, diagramURI, `<dgm:relIds`+dgmNS+` r:dm="rId2" r:lo="rId2" r:qs="rId2" r:cs="rId2"/>`)+
				frame(13, 300, 650, 200, 100, "http://schemas.openxmlformats.org/presentationml/2006/ole", ole)+
				`</p:spTree></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:notesMaster>`)
		pkg.Rel("ppt/presentation.xml", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesMaster", "notesMasters/notesMaster1.xml")
		return pkg
	}
	unread := func(doc *gofastcore.Document) string {
		msgs, _ := warningsOf(doc, gofastcore.WarnInputUnreadContent)
		return strings.Join(msgs, "|")
	}
	say := noteShapes(dpara("", plain("Say this.")))
	withPicture := say + picture(20, "rId1", "A photograph", 40, 500, 100, 100, "")
	for _, c := range []struct {
		name  string
		notes []string
		want  string
	}{
		{"two notes pages", []string{say, say}, "1 SmartArt diagram in speaker notes, 1 chart in speaker notes, 1 object in speaker notes, 1 picture in speaker notes"},
		{"and a picture of a notes page", []string{withPicture, say}, "2 pictures in speaker notes, 1 SmartArt diagram in speaker notes, 1 chart in speaker notes, 1 object in speaker notes"},
		{"no notes", []string{"", ""}, ""},
	} {
		for _, workers := range []int{1, 4} {
			if got := unread(powerpointWith(t, build(c.notes...), workers)); got != c.want {
				t.Errorf("%s, %d workers: input.unread_content %q, want %q", c.name, workers, got, c.want)
			}
		}
	}
}

// powerpointWith reads a presentation with the given number of workers.
func powerpointWith(t *testing.T, pkg *ooxmltest.Package, workers int) *gofastcore.Document {
	t.Helper()
	return powerpoint(t, pkg, &gofastcore.Options{Workers: workers})
}

// A part named as a slide's notes that is not a notes page gives no
// notes.
func TestPowerPointNotesPartOfAnotherKind(t *testing.T) {
	pkg := deck(ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Only the slide")))})
	pkg.Rel("ppt/slides/slide1.xml", ooxmltest.RelNotesSlide, "slide1.xml")
	expectSlides(t, powerpoint(t, pkg, nil), `slide 1 ""`, `  paragraph "Only the slide"`)
}

// A presentation's sections (p14:sectionLst) are its own table of
// contents: Document.Outline, each section's name with the number of its
// first slide (0 for a section with none).
func TestPowerPointSections(t *testing.T) {
	slide := ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Slide")))}
	pkg := deck(slide, slide, slide)
	data, err := pkg.Part("ppt/presentation.xml")
	if err != nil {
		t.Fatal(err)
	}
	sections := `<p:extLst><p:ext uri="{521415D9-36F7-43E2-AB2F-B90AF26B5E84}"><p14:sectionLst xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main">` +
		`<p14:section name="Introduction" id="{1}"><p14:sldIdLst><p14:sldId id="256"/></p14:sldIdLst></p14:section>` +
		`<p14:section name="Résultats" id="{2}"><p14:sldIdLst><p14:sldId id="257"/><p14:sldId id="258"/></p14:sldIdLst></p14:section>` +
		`<p14:section name="Empty" id="{3}"><p14:sldIdLst/></p14:section></p14:sectionLst></p:ext></p:extLst>`
	pkg.Add("ppt/presentation.xml", ooxmltest.CTPresentation, strings.Replace(string(data), `</p:presentation>`, sections+`</p:presentation>`, 1))
	doc := powerpoint(t, pkg, nil)
	got := fmt.Sprint(doc.Outline)
	if want := "[{Introduction 1 1 0} {Résultats 1 2 0} {Empty 1 0 0}]"; got != want {
		t.Errorf("outline %s, want %s", got, want)
	}
}

// A table a layout or master has of its own (not a placeholder) is read,
// and shown on every slide that uses the layout, as its text and pictures
// are; a placeholder's is not, as before.
func TestPowerPointLayoutTables(t *testing.T) {
	slide := ooxmltest.Slide{Shapes: box(2, 10, 10, 100, 40, "", dpara("", plain("Slide")))}
	pkg := deck(slide, slide)
	pkg.Layout("", testLayout()+tableFrame(40, 50, 450, 600, 50, `<a:tblPr/>`, trow(tc("Quarter"), tc("Sales"))), "")
	doc := powerpoint(t, pkg, nil)
	for _, p := range doc.Parts {
		var tables []string
		for _, b := range p.Blocks {
			if b.Table != nil {
				tables = append(tables, fmt.Sprint(b.Table.Rows))
			}
		}
		if len(tables) != 1 || tables[0] != "[[Quarter Sales]]" {
			t.Errorf("slide %d: tables %q", p.Number, tables)
		}
	}
}
