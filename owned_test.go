package gofastooxml_test

import (
	"bytes"
	"context"
	"io"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastooxml "github.com/go-fast-docs/go-fast-ooxml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// TestOwnedChild: an embedded file is handed to the child extractor as
// bytes it may keep (gofastcore.OwnedBytes), so that go-fast-pdf reads an
// embedded PDF without a second copy.
func TestOwnedChild(t *testing.T) {
	inner := []byte("%PDF-1.7 an embedded file")
	pkg := ooxmltest.Docx(`<w:p><w:r><w:t>x</w:t></w:r></w:p>`)
	pkg.Rel("word/document.xml", ooxmltest.RelPackage, "embeddings/file.pdf")
	pkg.AddBytes("word/embeddings/file.pdf", "application/pdf", inner)
	data := pkg.Bytes()
	var got [][]byte
	opts := &gofastcore.Options{Child: func(_ context.Context, _, _ string, r io.ReaderAt, size int64, _ *gofastcore.Options) (*gofastcore.Document, error) {
		b, ok := gofastcore.BytesOf(r, size)
		if !ok {
			t.Error("the embedded file is not handed over as owned bytes")
		}
		got = append(got, b)
		return gofastcore.New("pdf"), nil
	}}
	if _, err := gofastooxml.Extract(context.Background(), bytes.NewReader(data), int64(len(data)), opts); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !bytes.Equal(got[0], inner) {
		t.Fatalf("children handed over: %q", got)
	}
}
