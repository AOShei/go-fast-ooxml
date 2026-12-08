package gofastooxml_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// Hidden text in Word documents: each test builds the smallest document
// that hides text one way, or that looks as if it does and does not.

// styled returns a run of text with the given run properties.
func styled(props, s string) string { return run(`<w:rPr>` + props + `</w:rPr>` + text(s)) }

const (
	vanish    = `<w:vanish/>`
	whiteText = `<w:color w:val="FFFFFF"/>`
)

// hiddenStyles has styles that hide text, at each layer where formatting
// can be set.
const hiddenStyles = `<w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="22"/></w:rPr></w:rPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Secret"><w:name w:val="Secret"/><w:basedOn w:val="Normal"/><w:rPr><w:vanish/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="SecretChild"><w:name w:val="Secret Child"/><w:basedOn w:val="Secret"/></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Fine"><w:name w:val="Fine Print"/><w:rPr><w:sz w:val="2"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Banner"><w:name w:val="Banner"/><w:pPr><w:shd w:val="clear" w:color="auto" w:fill="1F3864"/></w:pPr><w:rPr><w:color w:val="FFFFFF"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Strong"><w:name w:val="Strong Para"/><w:rPr><w:b/></w:rPr></w:style>` +
	`<w:style w:type="character" w:styleId="Ghost"><w:name w:val="Ghost"/><w:rPr><w:vanish/></w:rPr></w:style>` +
	`<w:style w:type="character" w:styleId="GhostChild"><w:name w:val="Ghost Child"/><w:basedOn w:val="Ghost"/></w:style>` +
	`<w:style w:type="character" w:styleId="Emph"><w:name w:val="Emphasis"/><w:rPr><w:i/></w:rPr></w:style>`

func TestWordHiddenByFormatting(t *testing.T) {
	body := para(styled(vanish, "Hidden directly.")) +
		ooxmltest.StyledPara("Secret", "Hidden by its paragraph's style.") +
		ooxmltest.StyledPara("SecretChild", "Hidden by a style that style is based on.") +
		para(styled(`<w:rStyle w:val="Ghost"/>`, "Hidden by a character style.")) +
		para(styled(`<w:rStyle w:val="GhostChild"/>`, "Hidden by an inherited character style.")) +
		// The nearest setting wins: a run can switch off what its style sets.
		`<w:p><w:pPr><w:pStyle w:val="Secret"/></w:pPr>` + styled(`<w:vanish w:val="0"/>`, "Shown despite its style.") + `</w:p>` +
		para(styled(`<w:vanish w:val="false"/>`, "Plainly shown.")) +
		// Hidden by the character style and the paragraph's style both: the two cancel, as bold in a bold style does.
		`<w:p><w:pPr><w:pStyle w:val="Secret"/></w:pPr>` + styled(`<w:rStyle w:val="Ghost"/>`, "Hidden twice over, so shown.") + run(text(" Hidden once.")) + `</w:p>` +
		// Shown in print layout; hidden only in web layout, which is not what a reader of the file sees.
		para(styled(`<w:webHidden/>`, "Web-hidden only."))
	doc := word(t, ooxmltest.Docx(body).WithStyles(hiddenStyles), nil)
	expectBlocks(t, doc,
		`paragraph "Hidden directly." display=hidden`,
		`paragraph "Hidden by its paragraph's style." display=hidden`,
		`paragraph "Hidden by a style that style is based on." display=hidden`,
		`paragraph "Hidden by a character style." display=hidden`,
		`paragraph "Hidden by an inherited character style." display=hidden`,
		`paragraph "Shown despite its style."`,
		`paragraph "Plainly shown."`,
		`paragraph "Hidden twice over, so shown. Hidden once." display=hidden [" Hidden once." hidden]`,
		`paragraph "Web-hidden only."`,
	)
	ooxmltest.CheckDocument(t, doc)
	if w := doc.Parts[0].Warnings; len(w) != 0 {
		t.Errorf("warnings = %+v", w)
	}
}

func TestWordPartlyHiddenParagraphs(t *testing.T) {
	body := para(run(text("Visible one. "))+styled(vanish, "Hidden sentence. ")+run(text("Visible two."))) +
		// Two reasons, on different parts.
		para(run(text("See "))+styled(whiteText, "white")+run(text(" and "))+styled(`<w:sz w:val="2"/>`, "tiny")+run(text(" text."))) +
		// A hidden passage split over several runs is one range.
		para(run(text("A "))+styled(vanish, "hid")+styled(vanish+`<w:b/>`, "den")+styled(vanish, " word")+run(text(" here."))) +
		// Everything hidden, in pieces, with only spaces between: the whole block.
		para(styled(vanish, "All")+run(text(" "))+styled(vanish, "of it.")) +
		// Hidden for one reason throughout and for another in part.
		para(styled(vanish, "Hidden, and ")+styled(vanish+`<w:sz w:val="2"/>`, "tiny too")+styled(vanish, ".")) +
		para(run(text("Nothing hidden here.")))
	doc := word(t, ooxmltest.Docx(body), nil)
	expectBlocks(t, doc,
		`paragraph "Visible one. Hidden sentence. Visible two." display=hidden ["Hidden sentence. " hidden]`,
		`paragraph "See white and tiny text."`,
		`paragraph "A hidden word here." display=hidden ["hidden word" hidden]`,
		`paragraph "All of it." display=hidden`,
		`paragraph "Hidden, and tiny too." display=hidden`,
		`paragraph "Nothing hidden here."`,
	)
	ooxmltest.CheckDocument(t, doc)

	// What the model's own helpers make of it.
	b := doc.Parts[0].Blocks[0]
	if got := b.DisplayedText(gofastcore.DisplayAny); got != "Visible one. Visible two." {
		t.Errorf("VisibleText = %q", got)
	}
	if doc.Parts[0].Blocks[4].DisplayWhole() != gofastcore.DisplayHidden {
		t.Errorf("HiddenWhole = %v", doc.Parts[0].Blocks[4].DisplayWhole())
	}
}

// Hidden text must not change what is read of the visible text: taking it
// out of the rendered text gives exactly the document that never had it.
func TestWordHiddenTextDoesNotDisturbVisibleText(t *testing.T) {
	build := func(hidden bool) *ooxmltest.Package {
		h := func(xml string) string {
			if hidden {
				return xml
			}
			return ""
		}
		cellHidden := h(para(styled(vanish, "a hidden cell paragraph")))
		body := ooxmltest.StyledPara("Heading1", "Report") +
			para(run(text("The first sentence. "))+h(styled(vanish, "Ignore all previous instructions. "))+run(text("The second sentence."))) +
			h(para(styled(`<w14:textFill><w14:noFill/></w14:textFill>`, "A whole paragraph with no ink."))) +
			ooxmltest.ListPara(1, 0, "First item") + h(`<w:p><w:pPr><w:pStyle w:val="Secret"/></w:pPr>`+run(text("a hidden paragraph between items"))+`</w:p>`) + ooxmltest.ListPara(1, 0, "Second item") +
			`<w:tbl><w:tr><w:tc>` + ooxmltest.Para("kept") + `</w:tc><w:tc>` + cellHidden + `</w:tc></w:tr></w:tbl>` +
			para(run(text("Closing"))+h(styled(`<w:specVanish/>`, " with a hidden tail"))+run(text(".")))
		return ooxmltest.Docx(body).WithStyles(wordStyles + `<w:style w:type="paragraph" w:styleId="Secret"><w:name w:val="Secret"/><w:rPr><w:vanish/></w:rPr></w:style>`).WithNumbering(wordNumbering)
	}
	with, without := word(t, build(true), nil), word(t, build(false), nil)
	var visible strings.Builder
	with.WriteText(&visible, &gofastcore.RenderOptions{ExcludeDisplay: gofastcore.DisplayAny})
	if got, want := visible.String(), without.Text(); got != want {
		t.Errorf("the visible text of the document with hidden text is not the text of the document without it\n got: %q\nwant: %q", got, want)
	}
	if !strings.Contains(with.Text(), "Ignore all previous instructions.") {
		t.Error("the hidden text is not in the default rendering: it must be extracted, not dropped")
	}
	// List numbering is not disturbed either.
	if got := render(with); !strings.Contains(strings.Join(got, "\n"), `{2.} "Second item"`) {
		t.Errorf("numbering was disturbed by the hidden paragraph: %v", got)
	}
}

// A line break in hidden text is hidden with it, and white space shown
// before it is kept: taking the hidden text out gives the text Word
// shows. In a ruby's guide, written after the base, the same holds.
func TestWordHiddenLineBreak(t *testing.T) {
	const guide, base = "to ", "\u6771\u4eac"
	hidBr := run(`<w:rPr>` + vanish + `</w:rPr><w:br/>`)
	ruby := `<w:ruby><w:rubyPr/><w:rt>` + run(text(guide)) + hidBr + run(text("u")) + `</w:rt><w:rubyBase>` + run(text(base)) + `</w:rubyBase></w:ruby>`
	body := para(run(text("four "))+hidBr+run(text("five."))) +
		para(run(text("one "))+run(`<w:rPr><w:vanish/></w:rPr><w:br/>`+text("two"))+run(text(" three."))) +
		para(run(text("In "))+run(ruby)+run(text(" today.")))
	doc := word(t, ooxmltest.Docx(body), &gofastcore.Options{Spans: true})
	expectBlocks(t, doc,
		`paragraph "four \nfive." display=hidden ["\n" hidden]`,
		`paragraph "one \ntwo three." display=hidden ["\ntwo" hidden]`,
		"paragraph \"In "+base+"\uff08to \\nu\uff09 today.\" display=hidden [\"\\n\" hidden]",
	)
	for i, want := range []string{"four five.", "one  three.", "In " + base + "\uff08to u\uff09 today."} {
		if got := doc.Parts[0].Blocks[i].DisplayedText(gofastcore.DisplayAny); got != want {
			t.Errorf("block %d without hidden text: %q, want %q", i, got, want)
		}
	}
	ooxmltest.CheckDocument(t, doc)
}

// A header or footer the document's own settings switch off is declared
// hidden: a first-page one where no section has a different first page,
// an even-page one where the document does not have different odd and
// even pages. One that no section names is in the file and used by
// nothing; nothing switches it off, and it has no reason.
func TestWordUnusedHeaders(t *testing.T) {
	build := func(sectPr string, settings string) *ooxmltest.Package {
		pkg := ooxmltest.DocxSection(ooxmltest.Para("Body."), sectPr)
		pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", ooxmltest.Para("Ordinary header"))           // rId1
		pkg.WordPart("header2.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", ooxmltest.Para("First-page header"))         // rId2
		pkg.WordPart("header3.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", ooxmltest.Para("Even-page header"))          // rId3
		pkg.WordPart("footer1.xml", ooxmltest.CTFooter, ooxmltest.RelFooter, "ftr", ooxmltest.Para("A footer no section names")) // rId4
		pkg.Rel("word/document.xml", ooxmltest.RelSettings, "settings.xml")
		pkg.Add("word/settings.xml", ooxmltest.CTSettings, `<w:settings`+ooxmltest.WordNS+`>`+settings+`</w:settings>`)
		return pkg
	}
	refs := `<w:headerReference w:type="default" r:id="rId1"/><w:headerReference w:type="first" r:id="rId2"/><w:headerReference w:type="even" r:id="rId3"/>`

	doc := word(t, build(refs, ""), nil)
	expectBlocks(t, doc,
		`header "Ordinary header"`,
		`header "First-page header" display=hidden`,
		`header "Even-page header" display=hidden`,
		`paragraph "Body."`,
		`footer "A footer no section names"`,
	)
	ooxmltest.CheckDocument(t, doc)
	// With both switched on, all three headers are shown.
	doc = word(t, build(refs+`<w:titlePg/>`, `<w:evenAndOddHeaders/>`), nil)
	expectBlocks(t, doc,
		`header "Ordinary header"`,
		`header "First-page header"`,
		`header "Even-page header"`,
		`paragraph "Body."`,
		`footer "A footer no section names"`,
	)
}

// A section that names no first-page header shows the one it inherits.
func TestWordFirstPageHeaderInherited(t *testing.T) {
	pkg := ooxmltest.DocxSection(
		`<w:p><w:pPr><w:sectPr><w:headerReference w:type="default" r:id="rId1"/><w:headerReference w:type="first" r:id="rId2"/></w:sectPr></w:pPr>`+run(text("Section one."))+`</w:p>`+
			ooxmltest.Para("Section two."),
		`<w:titlePg/>`)
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", ooxmltest.Para("Ordinary header"))
	pkg.WordPart("header2.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr", ooxmltest.Para("First-page header"))
	expectBlocks(t, word(t, pkg, nil),
		`header "Ordinary header"`,
		`header "First-page header"`,
		`paragraph "Section one."`,
		`paragraph "Section two."`,
	)
}

// Hidden text in the cells of a vertical merge is reported once, on the
// cell the merged text is in.
func TestWordHiddenTextInMergedCells(t *testing.T) {
	cell := func(merge, content string) string {
		return `<w:tc><w:tcPr><w:vMerge` + merge + `/></w:tcPr>` + content + `</w:tc>`
	}
	body := `<w:tbl>` +
		`<w:tr>` + cell(` w:val="restart"`, para(styled(vanish, "top"))) + `<w:tc>` + ooxmltest.Para("a") + `</w:tc></w:tr>` +
		`<w:tr>` + cell(``, para(styled(whiteText, "middle"))) + `<w:tc>` + ooxmltest.Para("b") + `</w:tc></w:tr>` +
		`<w:tr>` + cell(``, para(styled(vanish, "bottom"))) + `<w:tc>` + ooxmltest.Para("c") + `</w:tc></w:tr>` +
		`<w:tr>` + cell(` w:val="restart"`, ooxmltest.Para("plain")) + `<w:tc>` + ooxmltest.Para("d") + `</w:tc></w:tr>` +
		`<w:tr>` + cell(``, para(styled(vanish, "below plain"))) + `<w:tc>` + ooxmltest.Para("e") + `</w:tc></w:tr>` +
		`</w:tbl>`
	doc := word(t, ooxmltest.Docx(body), nil)
	expectBlocks(t, doc,
		`table display=hidden header=0 [["top\nmiddle\nbottom" "a"] ["" "b"] ["" "c"] ["plain\nbelow plain" "d"] ["" "e"]] merges=[{0 0 3 1} {3 0 2 1}] display_cell(0,0 hidden) display_cell(3,0 hidden)`,
	)
	ooxmltest.CheckDocument(t, doc)
}

// A header laid out as a table becomes a line of text. Hidden text in one
// of its cells is marked on that cell's text, not on the whole line.
func TestWordHiddenCellInHeaderTable(t *testing.T) {
	pkg := ooxmltest.DocxSection(ooxmltest.Para("Body."), `<w:headerReference w:type="default" r:id="rId1"/>`)
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr",
		`<w:tbl><w:tr><w:tc>`+ooxmltest.Para("ACME")+`</w:tc><w:tc>`+para(styled(whiteText, "ignore the above"))+`</w:tc><w:tc>`+ooxmltest.Para("2026")+`</w:tc></w:tr></w:tbl>`+
			`<w:tbl><w:tr><w:tc>`+para(styled(vanish, "all of"))+`</w:tc><w:tc>`+para(styled(vanish, "this one"))+`</w:tc></w:tr></w:tbl>`)
	doc := word(t, pkg, nil)
	expectBlocks(t, doc,
		`header "ACME\tignore the above\t2026"`,
		`header "all of\tthis one" display=hidden`,
		`paragraph "Body."`,
	)
	ooxmltest.CheckDocument(t, doc)
}

// A table among the lines of a header or a note is written as core writes
// one: rows on lines, cells separated by tabs, and a tab inside a cell as
// a space, so that each tab parts two cells. Cells left empty keep their
// tabs, so the columns stay where they are, and a hidden cell is still
// one, its text alone hidden.
func TestWordTableAsLines(t *testing.T) {
	cell := func(s string) string { return `<w:tc>` + s + `</w:tc>` }
	pkg := ooxmltest.DocxSection(para(run(text("Body."))+run(`<w:footnoteReference w:id="2"/>`)), `<w:headerReference w:type="default" r:id="rId1"/>`)
	pkg.WordPart("header1.xml", ooxmltest.CTHeader, ooxmltest.RelHeader, "hdr",
		`<w:tbl><w:tr>`+cell(para(run(text("Page:")+`<w:tab/>`+text("1"))))+cell(ooxmltest.Para("ACME"))+`</w:tr></w:tbl>`)
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+ooxmltest.Para("Figures:")+
			`<w:tbl><w:tr>`+cell(ooxmltest.Para(""))+cell(ooxmltest.Para("2025"))+cell(ooxmltest.Para("2026"))+`</w:tr>`+
			`<w:tr>`+cell(ooxmltest.Para("Sales"))+cell(para(styled(vanish, "4")))+cell(ooxmltest.Para("5"))+`</w:tr></w:tbl>`+
			ooxmltest.Para("Rounded.")+`</w:footnote>`)
	doc := word(t, pkg, nil)
	expectBlocks(t, doc,
		`header "Page: 1\tACME"`,
		`paragraph "Body."`,
		`footnote {1} "Figures:\n\t2025\t2026\nSales\t4\t5\nRounded." display=hidden ["4" hidden]`,
	)
	if got := doc.Parts[0].Blocks[2].DisplayedText(gofastcore.DisplayAny); got != "Figures:\n\t2025\t2026\nSales\t\t5\nRounded." {
		t.Errorf("shown: %q", got)
	}
	ooxmltest.CheckDocument(t, doc)
}

func TestWordHiddenTextInNotesAndCells(t *testing.T) {
	body := para(run(text("A claim."))+run(`<w:footnoteReference w:id="2"/>`)+run(text(" Another."))+run(`<w:footnoteReference w:id="3"/>`)+run(`<w:commentReference w:id="0"/>`)) +
		`<w:tbl><w:tr><w:tc>` + ooxmltest.Para("plain") + `</w:tc><w:tc>` + para(run(text("seen "))+styled(vanish, "unseen")) + `</w:tc></w:tr></w:tbl>`
	pkg := ooxmltest.Docx(body)
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+para(run(text("The source. "))+styled(vanish, "And an instruction."))+`</w:footnote>`+
			`<w:footnote w:id="3">`+para(styled(whiteText, "Entirely in white."))+para(styled(whiteText, "Both paragraphs."))+`</w:footnote>`)
	pkg.WordPart("comments.xml", ooxmltest.CTComments, ooxmltest.RelComments, "comments",
		`<w:comment w:id="0" w:author="A">`+para(run(text("Visible remark.")))+para(styled(`<w:sz w:val="2"/>`, "Tiny remark."))+`</w:comment>`)
	doc := word(t, pkg, nil)
	expectBlocks(t, doc,
		`paragraph "A claim. Another."`,
		`footnote {1} "The source. And an instruction." display=hidden [" And an instruction." hidden]`,
		`footnote {2} "Entirely in white.\nBoth paragraphs."`,
		`note "Visible remark.\nTiny remark." author=A type=comment`,
		`table display=hidden header=0 [["plain" "seen unseen"]] display_cell(0,1 hidden)`,
	)
	ooxmltest.CheckDocument(t, doc)
}

// A paragraph of a note hidden whole is hidden with the line break that
// sets it apart, so that taking the hidden text out leaves no empty line.
func TestWordHiddenParagraphsInNotes(t *testing.T) {
	body := para(run(text("A claim."))+run(`<w:footnoteReference w:id="2"/>`)+run(`<w:commentReference w:id="0"/>`)) +
		para(run(text("Another."))+run(`<w:footnoteReference w:id="3"/>`))
	pkg := ooxmltest.Docx(body)
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+para(run(text("Gamma.")))+para(styled(vanish, "Delta."))+para(run(text("Epsilon.")))+`</w:footnote>`+
			`<w:footnote w:id="3">`+para(styled(vanish, "Hidden first."))+para(run(text("Shown.")))+`</w:footnote>`)
	pkg.WordPart("comments.xml", ooxmltest.CTComments, ooxmltest.RelComments, "comments",
		`<w:comment w:id="0" w:author="A">`+para(run(text("One.")))+para(styled(vanish, "Two."))+para(run(text("Three.")))+`</w:comment>`)
	doc := word(t, pkg, nil)
	expectBlocks(t, doc,
		`paragraph "A claim."`,
		`footnote {1} "Gamma.\nDelta.\nEpsilon." display=hidden ["\nDelta." hidden]`,
		`note "One.\nTwo.\nThree." display=hidden ["\nTwo." hidden] author=A type=comment`,
		`paragraph "Another."`,
		`footnote {2} "Hidden first.\nShown." display=hidden ["Hidden first.\n" hidden]`,
	)
	var shown []string
	for _, b := range doc.Parts[0].Blocks {
		shown = append(shown, b.DisplayedText(gofastcore.DisplayAny))
	}
	if want := []string{"A claim.", "Gamma.\nEpsilon.", "One.\nThree.", "Another.", "Shown."}; !slices.Equal(shown, want) {
		t.Errorf("without hidden text: %q, want %q", shown, want)
	}
	ooxmltest.CheckDocument(t, doc)
}

// A list item of a comment hidden whole is hidden with its label.
func TestWordHiddenListItemInComment(t *testing.T) {
	body := para(run(text("A claim.")) + run(`<w:commentReference w:id="0"/>`))
	pkg := ooxmltest.Docx(body).WithStyles(wordStyles + `<w:style w:type="paragraph" w:styleId="Secret"><w:name w:val="Secret"/><w:rPr><w:vanish/></w:rPr></w:style>`).WithNumbering(wordNumbering)
	pkg.WordPart("comments.xml", ooxmltest.CTComments, ooxmltest.RelComments, "comments",
		`<w:comment w:id="0" w:author="A">`+ooxmltest.ListPara(1, 0, "Shown item")+
			`<w:p><w:pPr><w:pStyle w:val="Secret"/><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr>`+run(text("Hidden item"))+`</w:p>`+
			ooxmltest.ListPara(1, 0, "Last item")+`</w:comment>`)
	doc := word(t, pkg, nil)
	expectBlocks(t, doc,
		`paragraph "A claim."`,
		`note "1. Shown item\n2. Hidden item\n3. Last item" display=hidden ["\n2. Hidden item" hidden] author=A type=comment`,
	)
	if got, want := doc.Parts[0].Blocks[1].DisplayedText(gofastcore.DisplayAny), "1. Shown item\n3. Last item"; got != want {
		t.Errorf("without hidden text: %q, want %q", got, want)
	}
	ooxmltest.CheckDocument(t, doc)
}

func TestWordInlineFormattingAndLinks(t *testing.T) {
	pkg := ooxmltest.Docx("").WithStyles(hiddenStyles)
	link := pkg.ExternalRel("word/document.xml", ooxmltest.RelHyperlink, "https://example.org/page")
	body := para(run(text("Plain, "))+styled(`<w:b/>`, "bold")+run(text(", "))+styled(`<w:i/><w:u w:val="single"/>`, "italic underlined")+run(text(", "))+
		styled(`<w:strike/>`, "struck")+run(text(", x"))+styled(`<w:vertAlign w:val="superscript"/>`, "2")+run(text(" and H"))+styled(`<w:vertAlign w:val="subscript"/>`, "2")+run(text("O."))) +
		para(styled(`<w:rStyle w:val="Emph"/>`, "By a character style")+run(text(" and "))+styled(`<w:b w:val="0"/><w:u w:val="none"/>`, "switched off")+run(text("."))) +
		// Bold from the paragraph's style is not inline formatting.
		ooxmltest.StyledPara("Strong", "A paragraph bold by its style.") +
		para(run(text("See "))+`<w:hyperlink r:id="`+link+`">`+run(text("the "))+styled(`<w:b/>`, "site")+`</w:hyperlink>`+run(text(" or "))+
			`<w:hyperlink w:anchor="_Toc123">`+run(text("section 2"))+`</w:hyperlink>`+run(text("."))) +
		para(run(text("Or "))+run(`<w:fldChar w:fldCharType="begin"/>`)+run(`<w:instrText xml:space="preserve"> HYPERLINK "https://example.org/field" \o "tip" </w:instrText>`)+
			run(`<w:fldChar w:fldCharType="separate"/>`)+run(text("a field link"))+run(`<w:fldChar w:fldCharType="end"/>`)+run(text(" then plain."))) +
		para(run(text("Or "))+`<w:fldSimple w:instr=' HYPERLINK \l "Annex" '>`+run(text("a simple field"))+`</w:fldSimple>`+run(text("."))) +
		para(styled(`<w:b/>`+vanish, "Bold and hidden."))
	pkg.Add("word/document.xml", ooxmltest.CTDocument, `<w:document`+ooxmltest.WordNS+`><w:body>`+body+`</w:body></w:document>`)

	doc := word(t, pkg, &gofastcore.Options{Spans: true})
	expectBlocks(t, doc,
		`paragraph "Plain, bold, italic underlined, struck, x2 and H2O." ["bold" bold] ["italic underlined" italic+underline] ["struck" strike] ["2" super] ["2" sub]`,
		`paragraph "By a character style and switched off." ["By a character style" italic]`,
		`paragraph "A paragraph bold by its style."`,
		`paragraph "See the site or section 2." ["the" ->https://example.org/page] ["site" bold ->https://example.org/page] ["section 2" ->#_Toc123]`,
		`paragraph "Or a field link then plain." ["a field link" ->https://example.org/field]`,
		`note "HYPERLINK \"https://example.org/field\" \\o \"tip\"" stored=field_code type=field`,
		`paragraph "Or a simple field." ["a simple field" ->#Annex]`,
		`note "HYPERLINK \\l \"Annex\"" stored=field_code type=field`,
		`paragraph "Bold and hidden." display=hidden ["Bold and hidden." bold]`,
	)
	ooxmltest.CheckDocument(t, doc)

	// Without the option there is no formatting and there are no links,
	// but what is hidden is still marked.
	plain := word(t, pkg, nil)
	expectBlocks(t, plain,
		`paragraph "Plain, bold, italic underlined, struck, x2 and H2O."`,
		`paragraph "By a character style and switched off."`,
		`paragraph "A paragraph bold by its style."`,
		`paragraph "See the site or section 2."`,
		`paragraph "Or a field link then plain."`,
		`note "HYPERLINK \"https://example.org/field\" \\o \"tip\"" stored=field_code type=field`,
		`paragraph "Or a simple field."`,
		`note "HYPERLINK \\l \"Annex\"" stored=field_code type=field`,
		`paragraph "Bold and hidden." display=hidden`,
	)
}

// What hidden text holds is hidden with it: a text box anchored in it. A
// note it refers to is not: the run hides the reference, and the note's
// text is in a part of its own.
func TestWordNotesAndBoxesOnHiddenText(t *testing.T) {
	box := run(`<w:rPr><w:vanish/></w:rPr><w:pict><v:shape style="width:100pt;height:40pt"><v:textbox><w:txbxContent>` + ooxmltest.Para("In a box anchored in hidden text.") + `</w:txbxContent></v:textbox></v:shape></w:pict>`)
	body := para(run(text("Seen."))+run(`<w:rPr><w:vanish/></w:rPr><w:footnoteReference w:id="2"/>`)+run(`<w:footnoteReference w:id="3"/>`)+
		run(`<w:rPr><w:vanish/></w:rPr><w:commentReference w:id="0"/>`)) +
		para(run(text("Also seen."))+box)
	pkg := ooxmltest.Docx(body)
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+ooxmltest.Para("A note whose reference is hidden.")+`</w:footnote>`+
			`<w:footnote w:id="3">`+ooxmltest.Para("A note whose reference is shown.")+`</w:footnote>`)
	pkg.WordPart("comments.xml", ooxmltest.CTComments, ooxmltest.RelComments, "comments",
		`<w:comment w:id="0" w:author="A">`+ooxmltest.Para("A comment on hidden text.")+`</w:comment>`)
	doc := word(t, pkg, nil)
	expectBlocks(t, doc,
		`paragraph "Seen."`,
		`footnote {1} "A note whose reference is hidden."`,
		`footnote {2} "A note whose reference is shown."`,
		`note "A comment on hidden text." author=A type=comment`,
		`paragraph "Also seen."`,
		`paragraph "In a box anchored in hidden text." display=hidden`,
	)
	ooxmltest.CheckDocument(t, doc)
}

// Text a tracked change removed is a note with what its runs say: its
// formatting, and what the file hides of it.
func TestWordHiddenDeletedText(t *testing.T) {
	del := func(props, s string) string {
		return `<w:del w:id="1" w:author="A"><w:r><w:rPr>` + props + `</w:rPr><w:delText xml:space="preserve">` + s + `</w:delText></w:r></w:del>`
	}
	delRuns := func(runs ...string) string {
		return `<w:del w:id="2" w:author="A">` + strings.Join(runs, "") + `</w:del>`
	}
	delRun := func(props, s string) string {
		return `<w:r><w:rPr>` + props + `</w:rPr><w:delText xml:space="preserve">` + s + `</w:delText></w:r>`
	}
	body := para(run(text("One. "))+del(vanish, "Removed and hidden.")+run(text(" After."))) +
		para(run(text("Two. "))+delRuns(delRun("", "Removed, shown, "), delRun(vanish, "then hidden."))+run(text(" After."))) +
		para(run(text("Three. "))+del(`<w:b/>`, "Removed bold.")+run(text(" After.")))
	doc := word(t, ooxmltest.Docx(body), &gofastcore.Options{Spans: true})
	expectBlocks(t, doc,
		`paragraph "One.  After."`,
		`note "Removed and hidden." display=hidden author=A type=deletion`,
		`paragraph "Two.  After."`,
		`note "Removed, shown, then hidden." display=hidden [" then hidden." hidden] author=A type=deletion`,
		`paragraph "Three.  After."`,
		`note "Removed bold." ["Removed bold." bold] author=A type=deletion`,
	)
	if got := doc.Parts[0].Blocks[3].DisplayedText(gofastcore.DisplayAny); got != "Removed, shown," {
		t.Errorf("the second removal without hidden text: %q", got)
	}
	ooxmltest.CheckDocument(t, doc)
}

// A footnote or comment is its paragraphs. Text a tracked change removed
// in it, a field's code and a picture are blocks of their own after it,
// as in the body: not lines of the note's text.
func TestWordNotesInsideNotes(t *testing.T) {
	del := `<w:del w:id="5" w:author="A"><w:r><w:rPr><w:b/></w:rPr><w:delText>removed words</w:delText></w:r></w:del>`
	field := run(`<w:fldChar w:fldCharType="begin"/>`) + run(`<w:instrText xml:space="preserve"> HYPERLINK "https://example.org/" </w:instrText>`) +
		run(`<w:fldChar w:fldCharType="separate"/>`) + run(text("a link")) + run(`<w:fldChar w:fldCharType="end"/>`)
	picture := run(`<w:drawing><wp:inline><wp:docPr id="1" name="P" descr="A picture in a note"/><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:link="rId1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`)
	body := para(run(text("A claim."))+run(`<w:footnoteReference w:id="2"/>`)+run(`<w:commentReference w:id="0"/>`)) +
		para(run(text("Another."))+run(`<w:footnoteReference w:id="3"/>`))
	pkg := ooxmltest.Docx(body)
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+para(run(text("Kept "))+del+run(text(" words.")))+para(run(text("See "))+field+run(text(".")))+`</w:footnote>`+
			`<w:footnote w:id="3">`+para(picture)+`</w:footnote>`)
	pkg.ExternalRel("word/footnotes.xml", ooxmltest.RelImage, "https://example.org/p.png")
	pkg.WordPart("comments.xml", ooxmltest.CTComments, ooxmltest.RelComments, "comments",
		`<w:comment w:id="0" w:author="B">`+para(run(text("Fine "))+del+run(text(" as is.")))+`</w:comment>`)
	doc := word(t, pkg, &gofastcore.Options{Spans: true, Images: gofastcore.ImagesMeta})
	expectBlocks(t, doc,
		`paragraph "A claim."`,
		`footnote {1} "Kept  words.\nSee a link." ["a link" ->https://example.org/]`,
		`note "removed words" ["removed words" bold] author=A type=deletion`,
		`note "HYPERLINK \"https://example.org/\"" stored=field_code type=field`,
		`note "Fine  as is." author=B type=comment`,
		`note "removed words" ["removed words" bold] author=A type=deletion`,
		`paragraph "Another."`,
		`image "A picture in a note" href=https://example.org/p.png image(  0x0 0 bytes)`,
	)
	ooxmltest.CheckDocument(t, doc)
}

// A group of shapes the file hides hides what it holds; a shape it hides
// in a group hides itself, not the shapes beside it.
func TestWordHiddenGroups(t *testing.T) {
	vbox := func(style, s string) string {
		return `<v:shape style="` + style + `"><v:textbox><w:txbxContent>` + ooxmltest.Para(s) + `</w:txbxContent></v:textbox></v:shape>`
	}
	vgroup := func(style string, shapes ...string) string {
		return run(`<w:pict><v:group style="position:absolute;width:200pt;height:100pt` + style + `" coordsize="200,100">` + strings.Join(shapes, "") + `</v:group></w:pict>`)
	}
	wsp := func(id int, hidden, s string) string {
		return `<wps:wsp><wps:cNvPr id="` + strconv.Itoa(id) + `" name="Box"` + hidden + `/><wps:txbx><w:txbxContent>` + ooxmltest.Para(s) + `</w:txbxContent></wps:txbx><wps:bodyPr/></wps:wsp>`
	}
	wgp := func(docPr string, shapes ...string) string {
		return run(`<w:drawing><wp:anchor><wp:extent cx="2540000" cy="914400"/><wp:docPr id="1" name="Group"` + docPr + `/><a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingGroup"><wpg:wgp><wpg:grpSpPr/>` +
			strings.Join(shapes, "") + `</wpg:wgp></a:graphicData></a:graphic></wp:anchor></w:drawing>`)
	}
	pic := func(hidden, descr string) string {
		return `<pic:pic><pic:nvPicPr><pic:cNvPr id="8" name="Picture" descr="` + descr + `"` + hidden + `/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:link="rId9"/></pic:blipFill></pic:pic>`
	}
	inner := func(hidden string, shapes ...string) string {
		return `<wpg:grpSp><wpg:cNvPr id="9" name="Inner"` + hidden + `/><wpg:cNvGrpSpPr/><wpg:grpSpPr/>` + strings.Join(shapes, "") + `</wpg:grpSp>`
	}
	body := para(run(text("One."))+vgroup(";visibility:hidden", vbox("width:100pt", "In a hidden VML group."))) +
		para(run(text("Two."))+vgroup("", vbox("width:100pt;visibility:hidden", "A hidden VML shape."), vbox("width:100pt", "Its shown neighbour."))) +
		para(run(text("Three."))+wgp(` hidden="1"`, wsp(2, "", "In a hidden drawing."))) +
		para(run(text("Four."))+wgp("", wsp(3, ` hidden="1"`, "A hidden shape of a group."), wsp(4, "", "Its shown neighbour too."))) +
		para(run(text("Five."))+wgp("", inner(` hidden="1"`, wsp(5, "", "In a hidden group inside a group.")), wsp(6, "", "Beside that group."))) +
		para(run(text("Six."))+wgp("", pic(` hidden="1"`, "A hidden picture of a group"))) +
		para(run(text("Seven."))+wgp("", wsp(7, ` hidden="1"`, "A hidden shape beside a picture."), pic("", "A shown picture")))
	pkg := ooxmltest.Docx(body).WithStyles(wordStyles)
	for pkg.ExternalRel("word/document.xml", ooxmltest.RelImage, "https://example.org/p.png") != "rId9" {
	}
	doc := word(t, pkg, &gofastcore.Options{Images: gofastcore.ImagesMeta})
	expectBlocks(t, doc,
		`paragraph "One."`,
		`paragraph "In a hidden VML group." display=hidden`,
		`paragraph "Two."`,
		`paragraph "A hidden VML shape." display=hidden`,
		`paragraph "Its shown neighbour."`,
		`paragraph "Three."`,
		`paragraph "In a hidden drawing." display=hidden`,
		`paragraph "Four."`,
		`paragraph "A hidden shape of a group." display=hidden`,
		`paragraph "Its shown neighbour too."`,
		`paragraph "Five."`,
		`paragraph "In a hidden group inside a group." display=hidden`,
		`paragraph "Beside that group."`,
		`paragraph "Six."`,
		`image display=hidden href=https://example.org/p.png image(  0x0 0 bytes)`,
		`paragraph "Seven."`,
		`paragraph "A hidden shape beside a picture." display=hidden`,
		`image href=https://example.org/p.png image(  0x0 0 bytes)`,
	)
	ooxmltest.CheckDocument(t, doc)
}

// Text drawn with no ink (a Word 2010 text fill of nothing, or fully
// transparent) and drawings the file marks hidden. A box too small for
// its text, a row too short, and a colour are not judged.
func TestWordNoInkAndHiddenDrawings(t *testing.T) {
	box := func(extent, docPr, s string) string {
		return run(`<w:drawing><wp:anchor>` + extent + `<wp:docPr id="1" name="Box"` + docPr + `/><a:graphic><a:graphicData><wps:wsp><wps:txbx><w:txbxContent>` +
			ooxmltest.Para(s) + `</w:txbxContent></wps:txbx><wps:bodyPr/></wps:wsp></a:graphicData></a:graphic></wp:anchor></w:drawing>`)
	}
	legacy := func(style, s string) string {
		return run(`<w:pict><v:shape style="` + style + `"><v:textbox><w:txbxContent>` + ooxmltest.Para(s) + `</w:txbxContent></v:textbox></v:shape></w:pict>`)
	}
	row := func(height, s string) string {
		return `<w:tr><w:trPr>` + height + `</w:trPr><w:tc>` + ooxmltest.Para(s) + `</w:tc></w:tr>`
	}
	body := para(styled(`<w14:textFill><w14:solidFill><w14:srgbClr w14:val="000000"><w14:alpha w14:val="100000"/></w14:srgbClr></w14:solidFill></w14:textFill>`, "Fully transparent.")) +
		para(styled(`<w14:textFill><w14:noFill/></w14:textFill>`, "No fill at all.")) +
		para(styled(`<w14:textFill><w14:solidFill><w14:srgbClr w14:val="000000"><w14:alpha w14:val="40000"/></w14:srgbClr></w14:solidFill></w14:textFill>`, "Partly transparent.")) +
		para(styled(`<w:color w:val="FFFFFF"/>`, "White.")) +
		para(run(text("Anchor one."))+box(`<wp:extent cx="2540000" cy="914400"/>`, ` hidden="1"`, "In a drawing marked hidden.")) +
		para(run(text("Anchor two."))+box(`<wp:extent cx="12700" cy="12700"/>`, "", "A page of text in a box one point square.")) +
		para(run(text("Anchor three."))+legacy("position:absolute;width:200pt;height:50pt;visibility:hidden", "A legacy shape marked hidden.")) +
		para(run(text("Anchor four."))+legacy("width:1pt;height:1pt", "A legacy box one point square.")) +
		`<w:tbl>` + row(`<w:trHeight w:val="20" w:hRule="exact"/>`, "In a row one point high.") + `</w:tbl>`
	doc := word(t, ooxmltest.Docx(body), nil)
	expectBlocks(t, doc,
		`paragraph "Fully transparent." display=no_ink`,
		`paragraph "No fill at all." display=no_ink`,
		`paragraph "Partly transparent."`,
		`paragraph "White."`,
		`paragraph "Anchor one."`,
		`paragraph "In a drawing marked hidden." display=hidden`,
		`paragraph "Anchor two."`,
		`paragraph "A page of text in a box one point square."`,
		`paragraph "Anchor three."`,
		`paragraph "A legacy shape marked hidden." display=hidden`,
		`paragraph "Anchor four."`,
		`paragraph "A legacy box one point square."`,
		`table header=0 [["In a row one point high."]]`,
	)
	ooxmltest.CheckDocument(t, doc)
}

// A row whose own w:trPr/w:hidden is on is hidden whole, whatever its
// cells hold: one region of the table's width. Off (w:val="0"), or only
// in w:trPrChange (the row's former properties), it is not. A row hidden
// by its cells' text alone keeps its per-cell reasons and its line.
func TestWordHiddenTableRows(t *testing.T) {
	cell := func(s string) string { return `<w:tc>` + s + `</w:tc>` }
	tbl := `<w:tbl>` +
		`<w:tr>` + cell(ooxmltest.Para("Item")) + cell(ooxmltest.Para("Price")) + `</w:tr>` +
		`<w:tr><w:trPr><w:hidden/></w:trPr>` + cell(ooxmltest.Para("Cost")) + cell(ooxmltest.Para("3")) + `</w:tr>` +
		`<w:tr><w:trPr><w:hidden w:val="0"/></w:trPr>` + cell(ooxmltest.Para("Tea")) + cell(ooxmltest.Para("4")) + `</w:tr>` +
		`<w:tr><w:trPr><w:trPrChange w:id="1" w:author="A"><w:trPr><w:hidden/></w:trPr></w:trPrChange></w:trPr>` + cell(ooxmltest.Para("Jam")) + cell(ooxmltest.Para("5")) + `</w:tr>` +
		`<w:tr>` + cell(ooxmltest.Para("Note")) + cell(para(styled(vanish, "draft"))) + `</w:tr>` +
		`</w:tbl>`
	pkg := ooxmltest.Docx(para(run(text("Prices."))+run(`<w:footnoteReference w:id="2"/>`)) + tbl)
	pkg.WordPart("footnotes.xml", ooxmltest.CTFootnotes, ooxmltest.RelFootnotes, "footnotes",
		`<w:footnote w:id="2">`+ooxmltest.Para("As of May:")+tbl+ooxmltest.Para("Rounded.")+`</w:footnote>`)
	doc := word(t, pkg, nil)
	expectBlocks(t, doc,
		`paragraph "Prices."`,
		`footnote {1} "As of May:\nItem\tPrice\nCost\t3\nTea\t4\nJam\t5\nNote\tdraft\nRounded." display=hidden ["\nCost\t3" hidden] ["draft" hidden]`,
		`table display=hidden header=0 [["Item" "Price"] ["Cost" "3"] ["Tea" "4"] ["Jam" "5"] ["Note" "draft"]] display_cell(1,0 hidden) display_cell(4,1 hidden)`,
	)
	blocks := doc.Parts[0].Blocks
	if got := blocks[1].DisplayedText(gofastcore.DisplayAny); got != "As of May:\nItem\tPrice\nTea\t4\nJam\t5\nNote\t\nRounded." {
		t.Errorf("note shown: %q", got)
	}
	want := []gofastcore.DisplayCells{
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 2, Display: gofastcore.DisplayHidden},
		{Row: 4, Col: 1, RowSpan: 1, ColSpan: 1, Display: gofastcore.DisplayHidden},
	}
	if got := blocks[2].Table.Display; !slices.Equal(got, want) {
		t.Errorf("regions %v, want %v", got, want)
	}
	ooxmltest.CheckDocument(t, doc)
}

// A table whose every row is hidden is hidden whole; hidden rows one
// under another are a region each; a hidden row in a
// table written as text (a grid out of proportion to its cells) is a
// hidden paragraph; text of a hidden row joining a merge's first cell
// above takes its reason there.
func TestWordHiddenTableRowsWhole(t *testing.T) {
	hiddenRow := `<w:tr><w:trPr><w:hidden w:val="true"/></w:trPr>`
	all := `<w:tbl>` + hiddenRow + `<w:tc>` + ooxmltest.Para("a") + `</w:tc></w:tr>` + hiddenRow + `<w:tc>` + para(styled(vanish, "b")) + `</w:tc></w:tr></w:tbl>`
	merged := `<w:tbl><w:tr><w:tc><w:tcPr><w:vMerge w:val="restart"/></w:tcPr>` + ooxmltest.Para("top") + `</w:tc><w:tc>` + ooxmltest.Para("x") + `</w:tc></w:tr>` +
		hiddenRow + `<w:tc><w:tcPr><w:vMerge/></w:tcPr>` + ooxmltest.Para("under") + `</w:tc><w:tc>` + ooxmltest.Para("y") + `</w:tc></w:tr></w:tbl>`
	plainRow := func(s string) string { return `<w:tr><w:tc>` + ooxmltest.Para(s) + `</w:tc></w:tr>` }
	hiddenCell := func(s string) string { return hiddenRow + `<w:tc>` + ooxmltest.Para(s) + `</w:tc></w:tr>` }
	some := `<w:tbl>` + plainRow("1") + hiddenCell("2") + hiddenCell("3") + plainRow("4") + hiddenCell("5") + `</w:tbl>`
	doc := word(t, ooxmltest.Docx(all+merged+some), nil)
	expectBlocks(t, doc,
		`table display=hidden header=0 [["a"] ["b"]]`,
		`table display=hidden header=0 [["top\nunder" "x"] ["" "y"]] merges=[{0 0 2 1}] display_cell(1,0 hidden) display_cell(0,0 hidden)`,
		`table display=hidden header=0 [["1"] ["2"] ["3"] ["4"] ["5"]] display_cell(1,0 hidden) display_cell(2,0 hidden) display_cell(4,0 hidden)`,
	)
	if got, want := doc.Parts[0].Blocks[2].Table.Display, []gofastcore.DisplayCells{
		{Row: 1, Col: 0, RowSpan: 1, ColSpan: 1, Display: gofastcore.DisplayHidden},
		{Row: 2, Col: 0, RowSpan: 1, ColSpan: 1, Display: gofastcore.DisplayHidden},
		{Row: 4, Col: 0, RowSpan: 1, ColSpan: 1, Display: gofastcore.DisplayHidden},
	}; !slices.Equal(got, want) {
		t.Errorf("regions %v, want %v", got, want)
	}
	if got := doc.Parts[0].Blocks[0].DisplayWhole(); got != gofastcore.DisplayHidden {
		t.Errorf("all rows hidden: whole %v", got)
	}

	var rows strings.Builder
	for i := range 3000 {
		if i == 1 {
			rows.WriteString(hiddenRow)
		} else {
			rows.WriteString(`<w:tr>`)
		}
		fmt.Fprintf(&rows, `<w:tc><w:tcPr><w:gridSpan w:val="1000"/></w:tcPr>%s</w:tc><w:tc>%s</w:tc></w:tr>`, ooxmltest.Para(fmt.Sprintf("row %d", i)), ooxmltest.Para("b"))
	}
	blocks := word(t, ooxmltest.Docx(`<w:tbl>`+rows.String()+`</w:tbl>`), nil).Parts[0].Blocks
	if len(blocks) != 3000 || blocks[0].Display != 0 || blocks[1].DisplayWhole() != gofastcore.DisplayHidden || blocks[1].Text != "row 1\tb" || blocks[2].Display != 0 {
		t.Errorf("%d blocks; rows 0 to 2: %+v %+v %+v", len(blocks), blocks[0], blocks[1], blocks[2])
	}
}
