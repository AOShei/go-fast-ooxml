package main

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml"
)

// TestChildren: an embedded file that is not an Office file is listed
// with child.unsupported, whose message names gofast; a damaged Office
// file stays child.failed; an Office file is read.
func TestChildren(t *testing.T) {
	var plainZip bytes.Buffer
	zw := zip.NewWriter(&plainZip)
	w, _ := zw.Create("a.txt")
	w.Write([]byte("hello"))
	zw.Close()
	docx, err := os.ReadFile(fixture(t, "basic-docx.docx"))
	if err != nil {
		t.Fatal(err)
	}
	o := &gofastcore.Options{Child: gofastcore.PointToGofast(children(&gofastooxml.Extractor{}))}
	for _, c := range []struct {
		name, body, code string
		gofast           bool
	}{
		{"a.pdf", "%PDF-1.7\n1 0 obj<<>>endobj\n", gofastcore.WarnChildUnsupported, true},
		{"a.rtf", `{\rtf1 Hello}`, gofastcore.WarnChildUnsupported, true},
		{"a.png", "\x89PNG\r\n\x1a\n\x00\x00", gofastcore.WarnChildUnsupported, true},
		{"a.txt", "\xFF\xFEh\x00i\x00", gofastcore.WarnChildUnsupported, true},
		{"a.zip", plainZip.String(), gofastcore.WarnChildUnsupported, true},
		{"a.docx", "PK\x03\x04 damaged", gofastcore.WarnChildFailed, false},
		{"a.xml", `<?xml version="1.0"?><other/>`, gofastcore.WarnChildUnsupported, true},
	} {
		doc := o.ExtractChild(context.Background(), c.name, "", strings.NewReader(c.body), int64(len(c.body)))
		if len(doc.Warnings) != 1 || doc.Warnings[0].Code != c.code {
			t.Errorf("%s: %+v, want %s", c.name, doc.Warnings, c.code)
			continue
		}
		if got := strings.Contains(doc.Warnings[0].Message, "gofast of github.com/go-fast-docs/go-fast"); got != c.gofast {
			t.Errorf("%s: message %q", c.name, doc.Warnings[0].Message)
		}
	}
	doc := o.ExtractChild(context.Background(), "basic.docx", "", bytes.NewReader(docx), int64(len(docx)))
	if len(doc.Parts) == 0 || len(doc.Warnings) != 0 {
		t.Errorf("an embedded .docx: %d parts, warnings %+v", len(doc.Parts), doc.Warnings)
	}
}
