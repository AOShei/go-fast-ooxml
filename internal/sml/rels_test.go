package sml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
)

// The tables of a binary workbook, read when a formula first names one
// (binaryTables), are found through the relationships of each sheet: one
// whose relationships break off is said to be damaged in the workbook's
// warnings, also when that sheet is not read.
func TestBinaryTablesDamagedRels(t *testing.T) {
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "S", Data: `<row r="1"><c r="A1" t="inlineStr"><is><t>a</t></is></c></row>`})
	pkg.Rel("xl/worksheets/sheet1.xml", ooxmltest.RelTable, "../tables/table1.bin")
	pkg.CutRels("xl/worksheets/sheet1.xml")
	data := pkg.Bytes()
	p, err := opc.Open(bytes.NewReader(data), int64(len(data)), opc.Limits{MaxDecodedBytes: 1 << 20, MaxMembers: 100})
	if err != nil {
		t.Fatal(err)
	}
	b := Open(p, "xl/workbook.xml", &gofastcore.Options{}, Config{})
	b.binaryTables()
	var got []string
	for _, w := range b.Summary(nil) {
		if w.Code == gofastcore.WarnInputStreamDamaged {
			got = append(got, w.Message)
		}
	}
	if len(got) != 1 || strings.Count(got[0], "xl/worksheets/_rels/sheet1.xml.rels") != 1 {
		t.Errorf("input.stream_damaged: %q", got)
	}
}
