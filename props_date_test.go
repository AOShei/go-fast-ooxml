package gofastooxml_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// A date of the document properties that is not a date that can be read
// is kept as written in Metadata.Extra, under the core property element's
// local name in lower case (in Office 2003's XML formats, the key of the
// core property it corresponds to), and said in a warning input.repaired
// at severity info; its field of the metadata stays empty. A date that
// can be read fills its field, as before.
func TestPropertyDateNotReadIsKept(t *testing.T) {
	pkg := ooxmltest.Docx(ooxmltest.Para("x")).
		WithCore(`<dcterms:created xsi:type="dcterms:W3CDTF">le 4 mars 2026</dcterms:created>` +
			`<dcterms:modified xsi:type="dcterms:W3CDTF">2026-03-05T16:45:10+01:00</dcterms:modified>`).Bytes()
	ss := ssBook(`<DocumentProperties xmlns="urn:schemas-microsoft-com:office:office"><Created>2026-03-04T09:30:00Z</Created>` +
		`<LastSaved>13/03/2026 10:00</LastSaved></DocumentProperties>` +
		`<Worksheet ss:Name="S"><Table><Row><Cell><Data ss:Type="String">x</Data></Cell></Row></Table></Worksheet>`)
	for _, c := range []struct {
		name             string
		data             []byte
		key, value, what string
		created, mod     time.Time
	}{
		{"docx", pkg, "created", "le 4 mars 2026", "the dcterms:created of the core properties",
			time.Time{}, time.Date(2026, 3, 5, 15, 45, 10, 0, time.UTC)},
		{"SpreadsheetML 2003", ss, "modified", "13/03/2026 10:00", "the o:LastSaved of the document properties",
			time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC), time.Time{}},
	} {
		doc, err := extract(t, c.data, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		ooxmltest.CheckDocument(t, doc)
		m := doc.Metadata
		if !m.Created.Equal(c.created) || !m.Modified.Equal(c.mod) {
			t.Errorf("%s: created %v, modified %v; want %v, %v", c.name, m.Created, m.Modified, c.created, c.mod)
		}
		if len(m.Extra) != 1 || m.Extra[c.key] != c.value {
			t.Errorf("%s: extra %q, want %s: %q", c.name, m.Extra, c.key, c.value)
		}
		msg := fmt.Sprintf("%s is not a date that can be read; it is kept as written in Metadata.Extra[%q]", c.what, c.key)
		n := 0
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnInputRepaired {
				n++
				if w.Severity != gofastcore.SeverityInfo || w.Message != msg {
					t.Errorf("%s: warning %+v, want %q at info", c.name, w, msg)
				}
			}
		}
		if n != 1 {
			t.Errorf("%s: %d input.repaired warnings, want 1: %+v", c.name, n, doc.Warnings)
		}
	}
}
