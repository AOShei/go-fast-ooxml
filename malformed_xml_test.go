package gofastooxml_test

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// XML that breaks a rule of XML the scanner reads past is read as written
// and said with input.repaired at severity warning, once for the document,
// with go-fast-core's message (xmlscan's Malformed.Message): the counts
// of every part read, summed.
func TestMalformedXMLIsSaid(t *testing.T) {
	broken := capsExtract(t, ooxmltest.Docx(`<w:p><w:r><w:t xml:space="preserve"a="1">a &amp; b</w:t></w:r></w:p>`+
		`<w:p><w:r><w:t>c & d</w:t></w:r></w:p><w:p><w:r><w:t>e & f</w:t></w:r></w:p>`).Bytes())
	expectWarning(t, broken, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning,
		`3 places break the rules of XML, read as written: 2 "&" that start no reference, 1 attribute with no white space before it`)
	well := capsExtract(t, ooxmltest.Docx(`<w:p><w:r><w:t xml:space="preserve" a="1">a &amp; b</w:t></w:r></w:p>`+
		`<w:p><w:r><w:t>c &amp; d</w:t></w:r></w:p><w:p><w:r><w:t>e &amp; f</w:t></w:r></w:p>`).Bytes())
	if msgs, _ := warningsOf(well, gofastcore.WarnInputRepaired); len(msgs) != 0 {
		t.Errorf("well-formed: %q", msgs)
	}
	if broken.Text() != well.Text() {
		t.Errorf("text read as written:\n%q\nwant\n%q", broken.Text(), well.Text())
	}

	// Two parts, each with its own: summed.
	book := capsExtract(t, ooxmltest.Xlsx(
		ooxmltest.Sheet{Name: "A", Data: `<row r="1"><c r="A1" t="inlineStr"><is><t>x</t></is></c></row>`, Extra: `<!-- a -- b -->`},
		ooxmltest.Sheet{Name: "B", Data: `<row r="1"><c r="A1" t="inlineStr"><is><t>y &#x; z</t></is></c></row>`},
	).Bytes())
	expectWarning(t, book, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning,
		`2 places break the rules of XML, read as written: 1 character reference without its digits or ";", 1 comment holding "--"`)
	if !strings.Contains(book.Text(), "y &#x; z") {
		t.Errorf("text %q", book.Text())
	}
}

// A WordprocessingML 2003 document's body is read by the translation's
// scanners, whose counts are said in the same way.
func TestMalformedXMLIsSaidWordML(t *testing.T) {
	doc := capsExtract(t, wordDoc("", `<w:p><w:r><w:t>g & h</w:t></w:r></w:p>`))
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning,
		`1 place breaks the rules of XML, read as written: 1 "&" that starts no reference`)
	if !strings.Contains(doc.Text(), "g & h") {
		t.Errorf("text %q", doc.Text())
	}
}
