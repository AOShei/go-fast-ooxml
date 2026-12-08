package gofastooxml_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastooxml "github.com/go-fast-docs/go-fast-ooxml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// Parts whose names hold a control character (C1, and U+0000 through a
// %00 in a relationship's target) are read, and give no path: the
// body's Part.Path, a footnote's Loc.Path, an embedded file's
// Source.Origin. go-fast-core's Validate allows no control character.
func TestPartNamesWithControls(t *testing.T) {
	for _, c := range []struct{ name, target string }{
		{"docu\u0080ment.xml", "docu\u0080ment.xml"},
		{"docu\x00ment.xml", "docu%00ment.xml"},
	} {
		main := "word/" + c.name
		pkg := ooxmltest.NewPackage()
		pkg.Rel("", ooxmltest.RelOfficeDoc, "word/"+c.target)
		pkg.Add(main, ooxmltest.CTDocument, `<w:document`+ooxmltest.WordNS+`><w:body>`+
			`<w:p><w:r><w:t>Body text.</w:t></w:r><w:r><w:footnoteReference w:id="1"/></w:r></w:p>`+
			`<w:sectPr/></w:body></w:document>`)
		pkg.Rel(main, ooxmltest.RelFootnotes, "foot"+c.target)
		pkg.Add("word/foot"+c.name, "application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml",
			`<w:footnotes`+ooxmltest.WordNS+`><w:footnote w:id="1"><w:p><w:r><w:t>A note.</w:t></w:r></w:p></w:footnote></w:footnotes>`)
		pkg.Rel(main, ooxmltest.RelPackage, "embeddings/f"+c.target+".pdf")
		pkg.AddBytes("word/embeddings/f"+c.name+".pdf", "application/pdf", []byte("%PDF-1.7"))
		data := pkg.Bytes()
		opts := &gofastcore.Options{Child: func(_ context.Context, _, _ string, _ io.ReaderAt, _ int64, _ *gofastcore.Options) (*gofastcore.Document, error) {
			return nil, gofastcore.ErrUnsupported
		}}
		doc, err := gofastooxml.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts)
		if err != nil {
			t.Fatalf("%q: %v", c.name, err)
		}
		if err := doc.Validate(); err != nil {
			t.Errorf("%q: %v", c.name, err)
		}
		var text []string
		for _, p := range doc.Parts {
			for _, b := range p.Blocks {
				text = append(text, b.Text)
			}
		}
		if got := strings.Join(text, "|"); !strings.Contains(got, "Body text.") || !strings.Contains(got, "A note.") {
			t.Errorf("%q: text %q", c.name, got)
		}
		if len(doc.Children) != 1 {
			t.Errorf("%q: %d children", c.name, len(doc.Children))
		}
	}
}
