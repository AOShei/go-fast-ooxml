package gofastooxml_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// A document type declaration that declares anything, in a part of the
// package, does not lose the part: it is passed over and the part read,
// nothing it declares read, no entity expanded but the five of XML and
// nothing fetched. A reference to an entity it declares is kept as
// written and counted as one to an entity not declared; the declaration
// is said with input.repaired, once for the document, in the words of
// xmlscan.InternalSubsetMessage. Up to v0.6.3 the part was lost
// (xmlscan.ErrDTD).

// subset declares entities, one of which the part uses, and one that
// would fetch a file were it read; its literals and a comment hold "]"
// and ">".
const subset = `<!DOCTYPE root [<!ENTITY e "expanded"><!ENTITY ext SYSTEM "file:///etc/passwd"><!-- ]> --><!ENTITY q ']>'>]>`

// entityRead is the input.repaired message of one declaration with an
// internal subset and one reference to an entity it declares.
var entityRead = xmlscan.InternalSubsetMessage(1) + `; 1 place breaks the rules of XML, read as written: 1 reference to an entity that is not declared`

func expectEntityKept(t *testing.T, doc *gofastcore.Document, want string) {
	t.Helper()
	if !contains(doc, want) || strings.Contains(doc.Text(), "expanded") || strings.Contains(doc.Text(), "root:") {
		t.Errorf("text %q, want %q", doc.Text(), want)
	}
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning, entityRead)
}

// declared reads the package build makes with subset before the root
// element of its part name, and checks that its text is that of the
// package without it, where the reference to an entity is kept as
// written too: the part is read once, whole.
func declared(t *testing.T, build func() *ooxmltest.Package, name string) *gofastcore.Document {
	t.Helper()
	without := capsExtract(t, build().Bytes())
	doc := capsExtract(t, build().Prolog(name, subset).Bytes())
	if doc.Text() != without.Text() {
		t.Errorf("text %q, without the declaration %q", doc.Text(), without.Text())
	}
	return doc
}

func TestDoctypeInWordBody(t *testing.T) {
	doc := declared(t, func() *ooxmltest.Package {
		return ooxmltest.Docx(`<w:p><w:r><w:t>before &e; after</w:t></w:r></w:p><w:p><w:r><w:t>second</w:t></w:r></w:p>`)
	}, "word/document.xml")
	expectEntityKept(t, doc, "before &e; after")
	if !contains(doc, "second") {
		t.Errorf("text %q", doc.Text())
	}
}

func TestDoctypeInSheet(t *testing.T) {
	doc := declared(t, func() *ooxmltest.Package {
		return ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, `<c r="A1" t="inlineStr"><is><t>before &e; after</t></is></c>`, xlNum("B1", "42"))})
	}, "xl/worksheets/sheet1.xml")
	expectEntityKept(t, doc, "before &e; after")
	if !contains(doc, "42") {
		t.Errorf("text %q", doc.Text())
	}
	// In the workbook part, which names the sheets: they are read.
	doc = declared(t, func() *ooxmltest.Package {
		return ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "in the sheet"))})
	}, "xl/workbook.xml")
	if !contains(doc, "in the sheet") {
		t.Errorf("text %q", doc.Text())
	}
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning, xmlscan.InternalSubsetMessage(1))
}

func TestDoctypeInSlide(t *testing.T) {
	doc := declared(t, func() *ooxmltest.Package {
		return deck(ooxmltest.Slide{Shapes: ooxmltest.Shape(2, ph("title", -1), "", ooxmltest.TextBody(dpara("", `<a:r><a:t>before &e; after</a:t></a:r>`))) +
			ooxmltest.Shape(3, ph("", 1), "", ooxmltest.TextBody(dpara("", plain("the body"))))})
	}, "ppt/slides/slide1.xml")
	expectEntityKept(t, doc, "before &e; after")
}

// Each part says its declarations once, however often it is read: the
// body of a document, read for its text and for its stored part, and
// two parts with one each.
func TestDoctypeCountedOncePerPart(t *testing.T) {
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "A", Data: xlRow(1, xlStr("A1", "a"))}, ooxmltest.Sheet{Name: "B", Data: xlRow(1, xlStr("A1", "b"))})
	pkg.Prolog("xl/worksheets/sheet1.xml", subset).Prolog("xl/worksheets/sheet2.xml", subset)
	doc := capsExtract(t, pkg.Bytes())
	if !contains(doc, "a") || !contains(doc, "b") {
		t.Errorf("text %q", doc.Text())
	}
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning, xmlscan.InternalSubsetMessage(2))
}

// A "<" in a literal of the declaration does not end it (go-fast-core
// v0.6.4). A declaration with no internal subset declares nothing and is
// not said.
func TestDoctypeLessThanInLiteral(t *testing.T) {
	for _, c := range []struct{ decl, repaired string }{
		{`<!DOCTYPE w:document SYSTEM "a<b.dtd">`, ""},
		{`<!DOCTYPE w:document SYSTEM "a<b.dtd" [<!ENTITY e '<'>]>`, xmlscan.InternalSubsetMessage(1)},
		// A public identifier may not hold "<": that is said too.
		{`<!DOCTYPE w:document PUBLIC "-//x<y//EN" "a<b.dtd" [<!ENTITY e '<'>]>`, xmlscan.InternalSubsetMessage(1) +
			"; 1 place breaks the rules of XML, read as written: 1 document type declaration not written as one must be"},
	} {
		pkg := ooxmltest.Docx(`<w:p><w:r><w:t>body text</w:t></w:r></w:p>`)
		pkg.Prolog("word/document.xml", c.decl)
		doc := capsExtract(t, pkg.Bytes())
		if !contains(doc, "body text") {
			t.Errorf("%s: text %q", c.decl, doc.Text())
		}
		expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning, c.repaired)
	}
}

// The files that are one XML file: a Flat OPC package, a SpreadsheetML
// 2003 workbook (TestSpreadsheetMLDoctype) and a WordprocessingML 2003
// document, each with a declaration before its root element.
func TestDoctypeInOneXMLFile(t *testing.T) {
	flat, ok := ooxmltest.FlatOPC(ooxmltest.Docx(`<w:p><w:r><w:t>flat text</w:t></w:r></w:p>`).Bytes())
	if !ok {
		t.Fatal("no Flat OPC")
	}
	s := string(flat)
	at := strings.Index(s, "<pkg:package")
	doc := capsExtract(t, []byte(s[:at]+subset+s[at:]))
	if !contains(doc, "flat text") {
		t.Errorf("Flat OPC: text %q", doc.Text())
	}
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning, xmlscan.InternalSubsetMessage(1))

	// One out of place, inside a part: counted once, by the part's
	// reader and not by the index too.
	inner := strings.Replace(string(flat), `<w:body>`, `<w:body>`+subset, 1)
	doc = capsExtract(t, []byte(inner))
	if !contains(doc, "flat text") {
		t.Errorf("Flat OPC, inside a part: text %q", doc.Text())
	}
	if msgs, _ := warningsOf(doc, gofastcore.WarnInputRepaired); len(msgs) != 1 || !strings.HasPrefix(msgs[0], xmlscan.InternalSubsetMessage(1)+";") {
		t.Errorf("Flat OPC, inside a part: input.repaired %q", msgs)
	}

	s = string(wordDoc("", `<w:p><w:r><w:t>word text</w:t></w:r></w:p>`))
	at = strings.Index(s, "<w:wordDocument")
	doc = capsExtract(t, []byte(s[:at]+subset+s[at:]))
	if !contains(doc, "word text") {
		t.Errorf("WordprocessingML 2003: text %q", doc.Text())
	}
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning, xmlscan.InternalSubsetMessage(1))
	doc = capsExtract(t, wordDoc("", `<w:p><w:r><w:t>word text</w:t></w:r></w:p>`+subset+`<w:p><w:r><w:t>after it</w:t></w:r></w:p>`))
	if !contains(doc, "after it") {
		t.Errorf("WordprocessingML 2003, inside the body: text %q", doc.Text())
	}
	if msgs, _ := warningsOf(doc, gofastcore.WarnInputRepaired); len(msgs) != 1 || !strings.HasPrefix(msgs[0], xmlscan.InternalSubsetMessage(1)+";") {
		t.Errorf("WordprocessingML 2003, inside the body: input.repaired %q", msgs)
	}
}

// The part read again is charged for once: the bytes the reading that
// stopped at the declaration took from the decompression budget are given
// back. A body of 2 MiB is read within a budget of what the package holds
// and 1 MiB more, as it is without the declaration.
func TestDoctypeReadAgainWithinBudget(t *testing.T) {
	text := strings.Repeat("word ", 400)
	body := strings.Repeat(`<w:p><w:r><w:t>`+text+`</w:t></w:r></w:p>`, (2<<20)/len(text))
	build := func(declared bool) []byte {
		pkg := ooxmltest.Docx(body + `<w:p><w:r><w:t>the last paragraph</w:t></w:r></w:p>`)
		if declared {
			pkg.Prolog("word/document.xml", subset)
		}
		return pkg.Bytes()
	}
	limit := int64(len(body)) + 1<<20
	for _, declared := range []bool{false, true} {
		doc, err := extract(t, build(declared), &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
		if err != nil {
			t.Fatal(err)
		}
		exceeded := warned(doc, gofastcore.WarnLimitExceeded)
		for i := range doc.Parts {
			exceeded = exceeded || doc.Parts[i].Has(gofastcore.WarnLimitExceeded)
		}
		if exceeded || !contains(doc, "the last paragraph") {
			t.Errorf("declared %v: limit.exceeded %v, the last paragraph read %v", declared, exceeded, contains(doc, "the last paragraph"))
		}
	}
}

// A declaration out of place, inside the body, a sheet or a slide, is
// passed over where it is (go-fast-core v0.6.4): the rest of the part is
// read, and the declaration said with input.repaired.
func TestDoctypeOutOfPlace(t *testing.T) {
	const late = `<!DOCTYPE x [<!ENTITY e "expanded">]>`
	check := func(name string, doc *gofastcore.Document) {
		t.Helper()
		if !contains(doc, "after it") {
			t.Errorf("%s: text %q", name, doc.Text())
		}
		if msgs, _ := warningsOf(doc, gofastcore.WarnInputRepaired); len(msgs) != 1 || !strings.Contains(msgs[0], "document type declaration") {
			t.Errorf("%s: input.repaired %q", name, msgs)
		}
	}
	check("body", capsExtract(t, ooxmltest.Docx(`<w:p><w:r><w:t>before it</w:t></w:r></w:p>`+late+`<w:p><w:r><w:t>after it</w:t></w:r></w:p>`).Bytes()))
	check("sheet", capsExtract(t, ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: xlRow(1, xlStr("A1", "before it")) + late + xlRow(2, xlStr("A2", "after it"))}).Bytes()))
	check("slide", capsExtract(t, deck(ooxmltest.Slide{Shapes: ooxmltest.Shape(2, ph("title", -1), "", ooxmltest.TextBody(dpara("", plain("before it")))) + late +
		ooxmltest.Shape(3, ph("", 1), "", ooxmltest.TextBody(dpara("", plain("after it"))))}).Bytes()))
}
