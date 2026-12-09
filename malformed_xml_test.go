package gofastooxml_test

import (
	"archive/zip"
	"bytes"
	"io"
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

// rezip returns the archive data with the member called name changed by
// edit.
func rezip(t *testing.T, data []byte, name string, edit func(string) string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	found := false
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == name {
			b, found = []byte(edit(string(b))), true
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(b)
	}
	if err := zw.Close(); err != nil || !found {
		t.Fatalf("%s: %v, found %v", name, err, found)
	}
	return buf.Bytes()
}

// The table of content types and the relationships parts, which
// go-fast-core's package reads itself, are counted too: each part once,
// however often it is read.
func TestMalformedXMLIsSaidPackage(t *testing.T) {
	data := ooxmltest.Docx(ooxmltest.Para("x")).Bytes()
	data = rezip(t, data, "[Content_Types].xml", func(s string) string {
		return strings.Replace(s, `<Default Extension="rels"`, `<Default Extension="rels" Extension="rels"`, 1)
	})
	data = rezip(t, data, "_rels/.rels", func(s string) string {
		return strings.Replace(s, `</Relationships>`, `]]></Relationships>`, 1)
	})
	doc := capsExtract(t, data)
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning,
		`2 places break the rules of XML, read as written: 1 "]]>" in text, 1 attribute given twice in one tag`)
	if !strings.Contains(doc.Text(), "x") {
		t.Errorf("text %q", doc.Text())
	}
}

// Of a file that is one XML file, what the index of its elements reads
// itself (the prolog, the tags of the elements it goes into and what is
// between them) is counted, and where it reads leniently is said; the
// parts in it are counted by their own scanners, once.
func TestMalformedXMLIsSaidIndex(t *testing.T) {
	flat, ok := ooxmltest.FlatOPC(ooxmltest.Docx(ooxmltest.Para("x & y")).Bytes())
	if !ok {
		t.Fatal("no Flat OPC")
	}
	s := strings.Replace(string(flat), `<pkg:part `, `<pkg:part a="1" a="2" `, 1)
	s = strings.Replace(s, `</pkg:package>`, `</pkg:nothing></pkg:package>`, 1)
	s = strings.Replace(s, `x &amp; y`, `x & y`, 1)
	doc := capsExtract(t, []byte(s))
	expectWarning(t, doc, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning,
		`1 place where the markup around the parts is not well formed read leniently (for example, an end tag that does not match the element open); `+
			`2 places break the rules of XML, read as written: 1 "&" that starts no reference, 1 attribute given twice in one tag`)
	if !strings.Contains(doc.Text(), "x & y") {
		t.Errorf("text %q", doc.Text())
	}

	word := capsExtract(t, []byte(strings.Replace(string(wordDoc("", `<w:p><w:r><w:t>g</w:t></w:r></w:p>`)), `xml:space="preserve">`, `xml:space="preserve" xml:space="default">`, 1)))
	expectWarning(t, word, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning,
		`1 place breaks the rules of XML, read as written: 1 attribute given twice in one tag`)

	book := capsExtract(t, ssBook(`]]><Worksheet ss:Name="A"><Table><Row><Cell><Data ss:Type="String">v</Data></Cell></Row></Table></Worksheet>`))
	expectWarning(t, book, gofastcore.WarnInputRepaired, gofastcore.SeverityWarning,
		`1 place breaks the rules of XML, read as written: 1 "]]>" in text`)
	if !strings.Contains(book.Text(), "v") {
		t.Errorf("text %q", book.Text())
	}
}
