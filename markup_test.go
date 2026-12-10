package gofastooxml_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	gofastooxml "github.com/go-fast-docs/go-fast-ooxml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
)

// markupOptions are the options the readings of markupSame are made
// with: everything a reader gives.
var markupOptions = &gofastcore.Options{Spans: true, Cells: true}

// markupSame reads data as it is read, and with every part read with
// xmlscan's Markup from its start, as a part with a document type
// declaration is read again (opc.MarkupAlways), and returns the JSON of
// the two documents, or the errors. It must not run beside another test:
// the setting is the package's.
func markupSame(data []byte) (plain, markup string) {
	read := func(on bool) string {
		defer opc.MarkupAlways(opc.MarkupAlways(on))
		doc, err := gofastooxml.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), markupOptions)
		if err != nil {
			return "error: " + err.Error()
		}
		b, _ := json.Marshal(doc)
		return string(b)
	}
	return read(false), read(true)
}

// withMarkup returns the archive data with a comment and a processing
// instruction between every two tags of its XML members, whose readers
// then meet them as tokens when they read with Markup; or nil if data is
// not an archive.
func withMarkup(data []byte) []byte {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil
		}
		switch strings.ToLower(filepath.Ext(f.Name)) {
		case ".xml", ".rels", ".vml":
			b = bytes.ReplaceAll(b, []byte("><"), []byte("><!-- c --><?p q?><"))
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			return nil
		}
		w.Write(b)
	}
	if zw.Close() != nil {
		return nil
	}
	return buf.Bytes()
}

// The readers pass over the Comment, PI and Doctype tokens a reading
// with Markup gives: a part with no document type declaration that
// declares anything reads the same with Markup as without it. Each
// fixture, each file of the fuzz corpora, and each fixture with a comment
// and a processing instruction between every two tags, is read both
// ways.
func TestMarkupReadsTheSame(t *testing.T) {
	type input struct {
		name string
		data []byte
	}
	var inputs []input
	for _, file := range ooxmltest.LoadManifest(t, "fixtures.json") {
		data := file.Read(t, false)
		inputs = append(inputs, input{file.Name, data})
		if marked := withMarkup(data); marked != nil {
			inputs = append(inputs, input{file.Name + " with markup", marked})
		}
	}
	for _, sample := range []*ooxmltest.Package{
		ooxmltest.Docx(`<w:p><w:r><w:t>a</w:t></w:r><!-- c --><w:r><w:t xml:space="preserve"> <?p q?>b</w:t></w:r></w:p>`),
		ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: `<row r="1"><c r="A1" t="inlineStr"><is><t>a<!-- c -->b</t></is></c><c r="B1"><v>4<?p q?>2</v></c></row>`}),
		ooxmltest.Pptx(ooxmltest.Slide{Shapes: ooxmltest.TextShape(2, 0, 0, 100, 20, "seed")}),
	} {
		data := sample.Bytes()
		inputs = append(inputs, input{"sample", data}, input{"sample with markup", withMarkup(data)})
	}
	dirs, _ := filepath.Glob(filepath.Join(ooxmltest.Root(t), "testdata", "fuzz", "*", "*"))
	for _, path := range dirs {
		// Each value of the entry is read as a file, and each is put in
		// a package of the target's format as its main part.
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			quoted, ok := strings.CutPrefix(line, "[]byte(")
			if !ok {
				continue
			}
			v, err := strconv.Unquote(strings.TrimSuffix(quoted, ")"))
			if err != nil {
				continue
			}
			name := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
			inputs = append(inputs, input{name, []byte(v)})
			pkg := ooxmltest.Docx("")
			pkg.Add("word/document.xml", ooxmltest.CTDocument, v)
			inputs = append(inputs, input{name + " as a document body", pkg.Bytes()})
			pkg = ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S"})
			pkg.Add("xl/worksheets/sheet1.xml", ooxmltest.CTWorksheet, v)
			inputs = append(inputs, input{name + " as a sheet", pkg.Bytes()})
		}
	}
	for _, in := range inputs {
		if plain, markup := markupSame(in.data); plain != markup {
			t.Errorf("%s: read with Markup and without, from byte %d of their JSON:\n%s\n%s", in.name, firstDiff(markup, plain), around(markup, plain), around(plain, markup))
		}
	}
}

// firstDiff is where a and b first differ.
func firstDiff(a, b string) int {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i
}

// around is a's text about where it first differs from b.
func around(a, b string) string {
	i := firstDiff(a, b)
	return a[max(i-120, 0):min(i+120, len(a))]
}
