package gofastooxml

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// A small file that stands for far more than it is costs memory in
// proportion to the limit it is read under, not to what it stands for:
// a member that decompresses to gigabytes, one string that a million
// cells refer to, a master that every slide shows. Each case is read
// under the limit it is about, MaxDecodedBytes or MaxTextBytes, at two
// sizes, and must say that the limit was reached (limittest.Check). A
// case about MaxTextBytes sets MaxDecodedBytes to the same limit.
func TestAmplification(t *testing.T) {
	const enough int64 = limittest.Ratio * limittest.High // what each input must stand for, at least
	type input struct {
		name string
		// on is the limit the case is about: "decoded" for
		// MaxDecodedBytes, "text" for MaxTextBytes.
		on string
		// build makes the input, and says what it stands for.
		build func() (data []byte, stands int64)
		// opts, if set, gives the options besides the limit.
		opts func(l gofastcore.Limits) *gofastcore.Options
	}
	withChild := func(l gofastcore.Limits) *gofastcore.Options {
		return &gofastcore.Options{Limits: l, Child: extractChild}
	}
	deep := func(l gofastcore.Limits) *gofastcore.Options {
		l.MaxDepth = gofastcore.DefaultMaxDepth
		return &gofastcore.Options{Limits: l, Child: extractChild}
	}
	cases := []input{
		// The body of a document is a member that decompresses to 1.6 GB
		// of short paragraphs.
		{name: "document.xml bomb", on: "decoded", build: documentBomb},
		{name: "document.xml bomb", on: "text", build: documentBomb},

		// One string of a kilobyte in the shared-strings table, which
		// every cell of a sheet of 1.6 million cells refers to: the sheet
		// decompresses to some 35 MB, and shows 1.6 GB.
		{name: "shared string in every cell", on: "text", build: func() ([]byte, int64) {
			long := strings.Repeat("Lorem ipsum dolor sit amet. ", 37)[:1024]
			p := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "A"}).WithSharedStrings(long)
			rows := (enough+16*1024-1)/(16*1024) + 1
			return sheetBomb(p, `<row>`+strings.Repeat(`<c t="s"><v>0</v></c>`, 16)+`</row>`, rows), rows * 16 * 1024
		}},
		// The same in a binary workbook: a cell record that refers to the
		// one string, 1.6 million times.
		{name: "shared string in every cell, xlsb", on: "text", build: func() ([]byte, int64) {
			long := strings.Repeat("Lorem ipsum dolor sit amet. ", 37)[:1024]
			p := ooxmltest.Xlsb(nil, []string{long}, nil, ooxmltest.XlsbSheet{Name: "A"})
			body := ooxmltest.Join(ooxmltest.Row(0, 0, 0), ooxmltest.Cell(ooxmltest.XCellIsst, 0, 0, ooxmltest.U32(0)))
			count := enough/1024 + 1
			sheet := limittest.Repeat{
				Head:  ooxmltest.Join(ooxmltest.Rec(129), ooxmltest.Rec(145)),
				Body:  body,
				Tail:  ooxmltest.Join(ooxmltest.Rec(146), ooxmltest.Rec(130)),
				Count: count,
			}
			return pack(p, limittest.Member{Name: "xl/worksheets/sheet1.bin", Big: &sheet}), count * 1024
		}},
		// A sheet of cells of one digit each: what a cell costs besides
		// its text is what the sheet stands for. It decompresses to 1.6
		// GB; the limit on decompression cuts it, or the limit on text,
		// which counts what each cell takes (gofastcore.CellCost).
		{name: "sheet of one-digit cells", on: "decoded", build: digitSheet},
		{name: "sheet of one-digit cells", on: "text", build: digitSheet},
		// One formula of 8 KB (Excel's own limit) shared by every cell of
		// a sheet of 200,000 cells, read with Options.Cells: each cell's
		// formula is the shared one moved to the cell, 1.6 GB of formulas
		// from a sheet of a few megabytes.
		{name: "shared formula over a sheet", on: "text", build: sharedFormula,
			opts: func(l gofastcore.Limits) *gofastcore.Options { return &gofastcore.Options{Limits: l, Cells: true} }},

		// A paragraph style based on another, 20,000 deep, the first based
		// on the last, and two styles based on each other, defined again
		// and again: the styles part decompresses to 1.6 GB.
		{name: "styles: long basedOn chain and cycles", on: "decoded", build: func() ([]byte, int64) {
			p := ooxmltest.Docx(ooxmltest.StyledPara("s0", "chain") + ooxmltest.StyledPara("a", "cycle"))
			cycle := `<w:style w:type="paragraph" w:styleId="a"><w:name w:val="A"/><w:basedOn w:val="b"/><w:rPr><w:b/></w:rPr></w:style>` +
				`<w:style w:type="paragraph" w:styleId="b"><w:name w:val="B"/><w:basedOn w:val="a"/><w:rPr><w:i/></w:rPr></w:style>`
			styles := limittest.Repeat{Head: []byte(`<?xml version="1.0" encoding="UTF-8"?><w:styles` + ooxmltest.WordNS + `>` + styleChain(20_000)),
				Body: []byte(cycle), Tail: []byte(`</w:styles>`)}
			styles.Count = (enough-int64(len(styles.Head)))/int64(len(cycle)) + 1
			p.Rel("word/document.xml", ooxmltest.RelStyles, "styles.xml")
			p.AddBytes("word/styles.xml", ooxmltest.CTStyles, nil)
			return pack(p, limittest.Member{Name: "word/styles.xml", Big: &styles}), styles.Len()
		}},
		// The same chain and cycles, and a body of 1.6 GB of paragraphs
		// in the style at the end of the chain and in one of the cycle.
		{name: "styles: paragraphs at the end of a chain and in a cycle", on: "text", build: func() ([]byte, int64) {
			p := ooxmltest.Docx("")
			cycle := `<w:style w:type="paragraph" w:styleId="a"><w:name w:val="A"/><w:basedOn w:val="b"/></w:style>` +
				`<w:style w:type="paragraph" w:styleId="b"><w:name w:val="B"/><w:basedOn w:val="a"/></w:style>`
			p.WithStyles(styleChain(20_000) + cycle)
			body := ooxmltest.StyledPara("s0", "At the end of a chain of styles.") + ooxmltest.StyledPara("a", "In a cycle of styles.")
			doc := wordBody(body, enough)
			return pack(p, limittest.Member{Name: "word/document.xml", Big: &doc}), doc.Len()
		}},

		// A document that embeds a document that embeds another, eight
		// deep; the body of each decompresses to 256 MB. The limits are
		// the document's and its embedded files' together, so the first
		// body spends them.
		{name: "embedded documents eight deep", on: "decoded", build: nested, opts: withChild},
		{name: "embedded documents eight deep", on: "text", build: nested, opts: withChild},
		// The same depth, but each document has one paragraph, and embeds
		// besides the next document one whose single paragraph is 256 MB
		// of "a ": the documents are read to the depth allowed
		// (MaxDepth, set to the default, 4), where the first such
		// paragraph is read, with the documents around it open.
		{name: "embedded documents eight deep, each with a bomb beside", on: "decoded", build: nestedBesides, opts: deep},
		{name: "embedded documents eight deep, each with a bomb beside", on: "text", build: nestedBesides, opts: deep},
		// A document that embeds a package whose member, compressed, is
		// a document of stored members that holds 1.6 GB: reading the
		// embedded file decompresses it.
		{name: "embedded package that decompresses to 1.6 GB", on: "decoded", build: embeddedStored, opts: withChild},

		// A Flat OPC file (Word's XML) whose embedded document is a
		// base64 binary part, decoded as it is read and counted as
		// decompressed: a zip archive of 5.6 MB whose body decompresses
		// to 1.6 GB.
		{name: "Flat OPC with an embedded bomb", on: "decoded", build: flatEmbedded, opts: withChild},

		// A slide master that shows 1 MB of text on each of 1,700 slides.
		{name: "slide master on every slide", on: "text", build: func() ([]byte, int64) {
			paras := make([]string, 64)
			for i := range paras {
				paras[i] = strings.Repeat("Confidential: not for distribution outside the company. ", 300)[:16<<10]
			}
			const slides = 1700
			list := make([]ooxmltest.Slide, slides)
			for i := range list {
				list[i].Shapes = ooxmltest.TextShape(2, 10, 10, 100, 40, fmt.Sprintf("Slide %d", i+1))
			}
			p := ooxmltest.Pptx(list...).Master("", ooxmltest.TextShape(40, 10, 500, 700, 30, paras...), "", "")
			return p.Bytes(), slides << 20
		}},
		// A Visio master whose text, a kilobyte, each of 1.7 million
		// shapes on a page shows (a page keeps at most 262,144 shapes).
		{name: "Visio master on every shape", on: "text", build: visioMaster},
	}
	for _, c := range cases {
		t.Run(c.name+", limit on "+c.on, func(t *testing.T) {
			check(t, c.build, c.on, c.opts)
		})
	}
}

// TestTextLimitAlone reads the inputs whose cost the text limit bounds
// under MaxTextBytes alone, with the default limit on decompression,
// which TestAmplification sets to the text limit as well: what holds each
// is the text budget itself. A cell is counted with its CellCost as it is
// read, and its formula as it is kept; a text element is measured as it
// is read, not once it is whole; a page's shapes are turned into blocks
// as they are read and let go.
func TestTextLimitAlone(t *testing.T) {
	cells := func(l gofastcore.Limits) *gofastcore.Options { return &gofastcore.Options{Limits: l, Cells: true} }
	deep := func(l gofastcore.Limits) *gofastcore.Options {
		l.MaxDepth = gofastcore.DefaultMaxDepth
		return &gofastcore.Options{Limits: l, Child: extractChild}
	}
	cases := []struct {
		name  string
		build func() ([]byte, int64)
		opts  func(gofastcore.Limits) *gofastcore.Options
	}{
		{"sheet of one-digit cells", digitSheet, nil},
		{"shared formula over a sheet", sharedFormula, cells},
		{"embedded documents eight deep, each with a bomb beside", nestedBesides, deep},
		{"Visio master on every shape", visioMaster, nil},
		// The same shapes on a background page, behind a page.
		{"Visio master on every shape of a background page", visioBackground, nil},
		// The same shapes in one group.
		{"Visio master on every shape of a group", visioGroup, nil},
		// A master of 1.7 million shapes, a kilobyte of text each, of
		// which a page has an instance.
		{"Visio master of 1.7 million shapes", visioBigMaster, nil},
		// A field whose code is 1.6 GB (a field code is kept to 64 KiB).
		{"field code of 1.6 GB", fieldCode, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, stands := c.build()
			t.Logf("input %d KB, stands for %d MiB", len(data)>>10, stands>>20)
			limittest.Check(t, limittest.Case{Name: "limit on text alone", Stands: stands, Run: func(limit int64) error {
				l := gofastcore.Limits{MaxTextBytes: limit}
				o := &gofastcore.Options{Limits: l}
				if c.opts != nil {
					o = c.opts(l)
				}
				doc, err := (&Extractor{}).Extract(context.Background(), bytes.NewReader(data), int64(len(data)), o)
				if err != nil {
					return err
				}
				return limitReached(doc)
			}})
		})
	}
}

// TestVisioSharedSheets holds what a drawing reads once for all its
// pages, its style sheets and masters, to the limit on text, and says
// what the bound on their number leaves out. 300,000 style sheets of a
// few bytes each are 300,000 sheets held; under a limit of 4 MiB those
// past it are not read, and the document says so. A drawing lists
// 300,000 masters: those past 262,144 are said to be left out.
func TestVisioSharedSheets(t *testing.T) {
	const n = 300_000
	page := ooxmltest.VisioPage{Name: "P", Shapes: ooxmltest.VisioShape(1, 0, 0, 2, 1, ooxmltest.VisioText("A page."))}
	var styles strings.Builder
	for i := range n {
		fmt.Fprintf(&styles, `<StyleSheet ID="%d"/>`, i)
	}
	data := ooxmltest.Visio{Styles: styles.String(), Pages: []ooxmltest.VisioPage{page}}.Package().Bytes()
	read := func(l gofastcore.Limits) *gofastcore.Document {
		doc, err := (&Extractor{}).Extract(context.Background(), bytes.NewReader(data), int64(len(data)), &gofastcore.Options{Limits: l})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	said := func(doc *gofastcore.Document, want string) {
		t.Helper()
		for _, w := range doc.Warnings {
			if w.Code == gofastcore.WarnLimitExceeded && strings.Contains(w.Message, want) {
				return
			}
		}
		t.Errorf("no limit.exceeded saying %q: %v", want, doc.Warnings)
	}
	var doc *gofastcore.Document
	u := limittest.Measure(func() { doc = read(gofastcore.Limits{MaxTextBytes: limittest.Low}) })
	t.Logf("style sheets, limit on text 4 MiB: %v", u)
	if u.Peak > limittest.Ceiling(limittest.Low) {
		t.Errorf("held %d MiB, more than %d MiB", u.Peak>>20, limittest.Ceiling(limittest.Low)>>20)
	}
	said(doc, gofastcore.TextLimitMessage("the style sheets past it are not read"))
	said(read(gofastcore.Limits{}), "style sheets past 262144 were not read (37856 style sheets)")

	p := ooxmltest.Visio{Masters: []ooxmltest.VisioMaster{boxMaster()}, Pages: []ooxmltest.VisioPage{page}}.Package()
	b, err := p.Part("visio/masters/masters.xml")
	if err != nil {
		t.Fatal(err)
	}
	list := string(b)
	rel := list[strings.Index(list, `<Rel r:id="`):]
	rel = rel[:strings.Index(rel, "/>")+2]
	var masters strings.Builder
	masters.WriteString(list[:strings.Index(list, "<Master ")])
	for i := range n {
		fmt.Fprintf(&masters, `<Master ID="%d" Name="M">%s</Master>`, i+1, rel)
	}
	masters.WriteString(`</Masters>`)
	data = pack(p, limittest.Member{Name: "visio/masters/masters.xml", Data: []byte(masters.String())})
	said(read(gofastcore.Limits{}), "masters past 262144 were not read (37856 masters)")
}

// TestVisioMastersAnyWorkers reads a drawing whose masters together pass
// the limit on text with one worker and with eight, 20 times each, and
// requires the same document every time. Two pages each show a master of
// two shapes, a short one and one of 600 KB of text, A's short one first
// and B's last; the limit is 1 MiB. Read in order, A and then B, the
// limit is passed before B's short shape, which is left out and said to
// be; read with B first, it is passed only by A's last shape, and nothing
// is left out. Where the masters a drawing holds pass the limit, the
// drawing is read again in order, whatever was read first.
func TestVisioMastersAnyWorkers(t *testing.T) {
	big := ooxmltest.VisioShape(2, 0, 0, 2, 1, ooxmltest.VisioText(strings.Repeat("Lorem ipsum dolor sit amet. ", 600<<10/28)))
	small := ooxmltest.VisioShape(3, 0, 0, 2, 1, ooxmltest.VisioText("short"))
	instance := func(master int) string {
		return fmt.Sprintf(`<Shape ID="1000000" Type="Group" Master="%d"><Cell N="PinX" V="1"/><Cell N="PinY" V="1"/></Shape>`, master)
	}
	// The first page is long before it shows its master: the second is
	// read first by another worker, whose master is then read first.
	var long strings.Builder
	for i := range 50_000 {
		fmt.Fprintf(&long, `<Shape ID="%d" Type="Shape"><Cell N="PinX" V="1"/><Cell N="PinY" V="1"/></Shape>`, i+10)
	}
	data := ooxmltest.Visio{
		Masters: []ooxmltest.VisioMaster{{Name: "A", Shapes: small + big}, {Name: "B", Shapes: big + small}},
		Pages:   []ooxmltest.VisioPage{{Name: "P1", Shapes: long.String() + instance(1)}, {Name: "P2", Shapes: instance(2)}},
	}.Package().Bytes()
	t.Run("masters", func(t *testing.T) { sameAnyWorkers(t, data, 1<<20) })

	// Pages behind which stands a background page whose shapes show more
	// text than the limit: it is cut off at the same place, read once
	// whichever page asks for it first. What makes a difference is the
	// order, not the size: the limit is small, so that the repeated
	// readings cost little (the race detector multiplies their time).
	shapes := strings.Repeat(instanceShape, 1_250)
	v := ooxmltest.Visio{Masters: []ooxmltest.VisioMaster{boxMaster()}}
	for i := range 6 {
		v.Pages = append(v.Pages, ooxmltest.VisioPage{Name: fmt.Sprintf("P%d", i), Back: "6", Shapes: strings.Repeat(`<Shape ID="9" Type="Shape"><Cell N="PinX" V="1"/><Cell N="PinY" V="1"/></Shape>`, i*125) + instance(1)})
	}
	v.Pages = append(v.Pages, ooxmltest.VisioPage{Name: "B", Background: true, Shapes: shapes})
	t.Run("background page", func(t *testing.T) { sameAnyWorkers(t, v.Package().Bytes(), 256<<10) })

	// Style sheets past the limit, and pages.
	var styles strings.Builder
	for i := range 20_000 {
		fmt.Fprintf(&styles, `<StyleSheet ID="%d"/>`, i)
	}
	v.Styles = styles.String()
	t.Run("style sheets", func(t *testing.T) { sameAnyWorkers(t, v.Package().Bytes(), 256<<10) })
}

// sameAnyWorkers reads data under a limit on text with one worker and
// with eight, 20 times each, and requires the same document every time,
// one that says the limit was reached.
func sameAnyWorkers(t *testing.T, data []byte, limit int64) {
	read := func(workers int) string {
		o := &gofastcore.Options{Workers: workers, Limits: gofastcore.Limits{MaxTextBytes: limit}}
		doc, err := (&Extractor{}).Extract(context.Background(), bytes.NewReader(data), int64(len(data)), o)
		if err != nil {
			t.Fatal(err)
		}
		out, err := doc.AppendJSON(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	want := read(1)
	if !strings.Contains(want, "the limit on text (Limits.MaxTextBytes) was reached") {
		t.Fatalf("read in order, the limit is not said to be reached: %.2000s", want)
	}
	for i := range 20 {
		for _, workers := range []int{1, 8} {
			if got := read(workers); got != want {
				t.Fatalf("reading %d with %d workers gives another document than with one:\n%.3000s\nwant\n%.3000s", i, workers, got, want)
			}
		}
	}
}

// check builds an input and reads it under the limit on, at
// limittest.Low and limittest.High (limittest.Check).
func check(t *testing.T, build func() ([]byte, int64), on string, opts func(gofastcore.Limits) *gofastcore.Options) {
	data, stands := build()
	t.Logf("input %d KB, stands for %d MiB", len(data)>>10, stands>>20)
	limittest.Check(t, limittest.Case{Name: "limit on " + on, Stands: stands, Run: func(limit int64) error {
		l := gofastcore.Limits{MaxDecodedBytes: limit}
		if on == "text" {
			// A case about the text limit sets the decode limit to the
			// same bytes: the decode limit is the documented bound on
			// decompressed bytes held, and holding a child document
			// whole up to it is allowed.
			l = gofastcore.Limits{MaxTextBytes: limit, MaxDecodedBytes: limit}
		}
		o := &gofastcore.Options{Limits: l}
		if opts != nil {
			o = opts(l)
		}
		doc, err := (&Extractor{}).Extract(context.Background(), bytes.NewReader(data), int64(len(data)), o)
		if err != nil {
			return err
		}
		return limitReached(doc)
	}})
}

// extractChild reads an embedded file with this library.
func extractChild(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
	return Extract(ctx, r, size, o)
}

// limitReached returns an error unless the document, or one embedded in
// it, says a limit was reached, or if it is not valid.
func limitReached(doc *gofastcore.Document) error {
	found := false
	doc.Walk(func(d *gofastcore.Document, _ int) bool {
		for _, w := range d.AllWarnings() {
			found = found || w.Code == gofastcore.WarnLimitExceeded
		}
		return !found
	})
	if !found {
		return errors.New("no limit warning")
	}
	return doc.Validate()
}

// pack returns p as a zip archive with the big members, deflated without
// holding what they stand for, in place of the parts of p of the same
// name (added empty, for their content types and relationships).
func pack(p *ooxmltest.Package, big ...limittest.Member) []byte {
	data := p.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		panic(err)
	}
	var members []limittest.Member
	for _, f := range zr.File {
		replaced := false
		for _, b := range big {
			replaced = replaced || b.Name == f.Name
		}
		if replaced {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			panic(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			panic(err)
		}
		members = append(members, limittest.Member{Name: f.Name, Data: b})
	}
	return limittest.Zip(append(members, big...)...)
}

// wordBody is the body of a Word document: body repeated until it is at
// least n bytes.
func wordBody(body string, n int64) limittest.Repeat {
	return limittest.Repeat{
		Head:  []byte(`<?xml version="1.0" encoding="UTF-8"?><w:document` + ooxmltest.WordNS + `><w:body>`),
		Body:  []byte(body),
		Tail:  []byte(`</w:body></w:document>`),
		Count: n/int64(len(body)) + 1,
	}
}

// documentBomb is a document whose body decompresses to 1.6 GB of short
// paragraphs.
func documentBomb() ([]byte, int64) {
	body := wordBody("<w:p><w:r><w:t>Lorem ipsum dolor sit amet, consectetur adipiscing elit.</w:t></w:r></w:p>", limittest.Ratio*limittest.High)
	return pack(ooxmltest.Docx(""), limittest.Member{Name: "word/document.xml", Big: &body}), body.Len()
}

// sheetBomb returns the workbook p with its first sheet's data row
// repeated count times. Cells and rows do not say where they are, so each
// follows the one before.
func sheetBomb(p *ooxmltest.Package, row string, count int64) []byte {
	sheet := limittest.Repeat{
		Head:  []byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="` + ooxmltest.NSSheet + `"><sheetData>`),
		Body:  []byte(row),
		Tail:  []byte(`</sheetData></worksheet>`),
		Count: count,
	}
	return pack(p, limittest.Member{Name: "xl/worksheets/sheet1.xml", Big: &sheet})
}

// digitSheet is a sheet of 64 columns of one-digit numbers, 1.6 GB of
// XML.
func digitSheet() ([]byte, int64) {
	row := `<row>` + strings.Repeat(`<c><v>1</v></c>`, 64) + `</row>`
	count := limittest.Ratio*limittest.High/int64(len(row)) + 1
	return sheetBomb(ooxmltest.Xlsx(ooxmltest.Sheet{Name: "A"}), row, count), count * int64(len(row))
}

// sharedFormula is a sheet whose first cell holds a formula of 8 KB, a
// reference joined to a long string, shared by the cells of 12,800 rows
// of 16 columns below it, each of which holds the number 1.
func sharedFormula() ([]byte, int64) {
	f := `A1&"` + strings.Repeat("x", 8180) + `"`
	const cols = 16
	rows := limittest.Ratio*limittest.High/int64(cols*len(f)) + 1
	p := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "A"})
	sheet := limittest.Repeat{
		Head: []byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="` + ooxmltest.NSSheet + `"><sheetData>` +
			fmt.Sprintf(`<row><c><f t="shared" ref="A1:P%d" si="0">%s</f><v>1</v></c></row>`, rows+1, f)),
		Body:  []byte(`<row>` + strings.Repeat(`<c><f t="shared" si="0"/><v>1</v></c>`, cols) + `</row>`),
		Tail:  []byte(`</sheetData></worksheet>`),
		Count: rows,
	}
	return pack(p, limittest.Member{Name: "xl/worksheets/sheet1.xml", Big: &sheet}), rows * cols * int64(len(f))
}

// visioMaster is a drawing with a master whose text, a kilobyte, each of
// 1.7 million shapes on a page shows.
func visioMaster() ([]byte, int64) {
	long := strings.Repeat("Lorem ipsum dolor sit amet. ", 37)[:1024]
	v := ooxmltest.Visio{
		Masters: []ooxmltest.VisioMaster{{Name: "Box", Shapes: ooxmltest.VisioShape(5, 0, 0, 2, 1, ooxmltest.VisioText(long))}},
		Pages:   []ooxmltest.VisioPage{{Name: "P"}},
	}
	p := v.Package()
	page := limittest.Repeat{
		Head:  []byte(`<?xml version="1.0" encoding="UTF-8"?><PageContents xmlns="` + ooxmltest.NSVisio + `"><Shapes>`),
		Body:  []byte(`<Shape ID="1" Type="Shape" Master="1"><Cell N="PinX" V="1"/><Cell N="PinY" V="1"/></Shape>`),
		Tail:  []byte(`</Shapes></PageContents>`),
		Count: limittest.Ratio*limittest.High/1024 + 1,
	}
	return pack(p, limittest.Member{Name: "visio/pages/page1.xml", Big: &page}), page.Count * 1024
}

// visioShapes is the Shapes of a page or master: head, then body
// repeated until it stands for limittest.Ratio*limittest.High bytes at per
// bytes each, then tail.
func visioShapes(root, head, body, tail string, per int64) (limittest.Repeat, int64) {
	r := limittest.Repeat{
		Head:  []byte(`<?xml version="1.0" encoding="UTF-8"?><` + root + ` xmlns="` + ooxmltest.NSVisio + `">` + head),
		Body:  []byte(body),
		Tail:  []byte(tail + `</` + root + `>`),
		Count: limittest.Ratio*limittest.High/per + 1,
	}
	return r, r.Count * per
}

// boxMaster is a master whose one shape holds a kilobyte of text.
func boxMaster() ooxmltest.VisioMaster {
	long := strings.Repeat("Lorem ipsum dolor sit amet. ", 37)[:1024]
	return ooxmltest.VisioMaster{Name: "Box", Shapes: ooxmltest.VisioShape(5, 0, 0, 2, 1, ooxmltest.VisioText(long))}
}

const instanceShape = `<Shape ID="2" Type="Shape" Master="1"><Cell N="PinX" V="1"/><Cell N="PinY" V="1"/></Shape>`

// visioBackground is a drawing whose background page, behind its one
// page, has 1.7 million shapes that each show a master's kilobyte of
// text.
func visioBackground() ([]byte, int64) {
	v := ooxmltest.Visio{
		Masters: []ooxmltest.VisioMaster{boxMaster()},
		Pages:   []ooxmltest.VisioPage{{Name: "P", Back: "1"}, {Name: "B", Background: true}},
	}
	page, stands := visioShapes("PageContents", `<Shapes>`, instanceShape, `</Shapes>`, 1024)
	return pack(v.Package(), limittest.Member{Name: "visio/pages/page2.xml", Big: &page}), stands
}

// visioGroup is a drawing whose page has one group of 1.7 million
// shapes that each show a master's kilobyte of text.
func visioGroup() ([]byte, int64) {
	v := ooxmltest.Visio{Masters: []ooxmltest.VisioMaster{boxMaster()}, Pages: []ooxmltest.VisioPage{{Name: "P"}}}
	page, stands := visioShapes("PageContents", `<Shapes><Shape ID="1" Type="Group"><Cell N="PinX" V="1"/><Cell N="PinY" V="1"/><Shapes>`,
		instanceShape, `</Shapes></Shape></Shapes>`, 1024)
	return pack(v.Package(), limittest.Member{Name: "visio/pages/page1.xml", Big: &page}), stands
}

// visioBigMaster is a drawing whose page has an instance of a master of
// 1.7 million shapes, each with a kilobyte of text.
func visioBigMaster() ([]byte, int64) {
	long := strings.Repeat("Lorem ipsum dolor sit amet. ", 37)[:1024]
	v := ooxmltest.Visio{
		Masters: []ooxmltest.VisioMaster{{Name: "Big"}},
		Pages:   []ooxmltest.VisioPage{{Name: "P", Shapes: `<Shape ID="1" Type="Group" Master="1"><Cell N="PinX" V="1"/><Cell N="PinY" V="1"/></Shape>`}},
	}
	shape := ooxmltest.VisioShape(5, 0, 0, 2, 1, ooxmltest.VisioText(long))
	master, stands := visioShapes("MasterContents", `<Shapes>`, shape, `</Shapes>`, int64(len(shape)))
	return pack(v.Package(), limittest.Member{Name: "visio/masters/master1.xml", Big: &master}), stands
}

// fieldCode is a document with one field whose code is 1.6 GB of "a ".
func fieldCode() ([]byte, int64) {
	doc := limittest.Repeat{
		Head: []byte(`<?xml version="1.0" encoding="UTF-8"?><w:document` + ooxmltest.WordNS + `><w:body><w:p>` +
			`<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve">`),
		Body:  []byte("a "),
		Tail:  []byte(`</w:instrText></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p></w:body></w:document>`),
		Count: limittest.Ratio * limittest.High / 2,
	}
	return pack(ooxmltest.Docx(""), limittest.Member{Name: "word/document.xml", Big: &doc}), doc.Len()
}

// styleChain is n paragraph styles s0 to s(n-1), each based on the next,
// and the last on the first.
func styleChain(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `<w:style w:type="paragraph" w:styleId="s%d"><w:name w:val="Style %d"/><w:basedOn w:val="s%d"/><w:rPr><w:b/></w:rPr></w:style>`, i, i, (i+1)%n)
	}
	return b.String()
}

// nested is a document that embeds a document that embeds another, eight
// deep. The body of each decompresses to 256 MB.
func nested() ([]byte, int64) {
	const levels = 8
	var inner []byte
	var stands int64
	for level := levels; level >= 1; level-- {
		body := wordBody(fmt.Sprintf("<w:p><w:r><w:t>Level %d: lorem ipsum dolor sit amet, consectetur adipiscing elit.</w:t></w:r></w:p>", level), 256<<20)
		stands += body.Len()
		p := ooxmltest.Docx("")
		p.AddBytes("word/document.xml", ooxmltest.CTDocument, nil)
		if inner != nil {
			p.Rel("word/document.xml", ooxmltest.RelPackage, "embeddings/inner.docx")
			p.AddBytes("word/embeddings/inner.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", inner)
		}
		inner = pack(p, limittest.Member{Name: "word/document.xml", Big: &body})
	}
	return inner, stands
}

// nestedBesides is a document that embeds a document that embeds
// another, eight deep. Each has one paragraph, and embeds, after the next
// document, a document whose one paragraph is 256 MB of "a ".
func nestedBesides() ([]byte, int64) {
	const levels = 8
	big := limittest.Repeat{
		Head:  []byte(`<?xml version="1.0" encoding="UTF-8"?><w:document` + ooxmltest.WordNS + `><w:body><w:p><w:r><w:t>`),
		Body:  []byte("a "),
		Tail:  []byte(`</w:t></w:r></w:p></w:body></w:document>`),
		Count: 128 << 20,
	}
	bomb := pack(ooxmltest.Docx(""), limittest.Member{Name: "word/document.xml", Big: &big})
	const docx = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	var inner []byte
	for level := levels; level >= 1; level-- {
		p := ooxmltest.Docx(ooxmltest.Para(fmt.Sprintf("Level %d.", level)))
		if inner != nil {
			p.Rel("word/document.xml", ooxmltest.RelPackage, "embeddings/inner.docx")
			p.AddBytes("word/embeddings/inner.docx", docx, inner)
		}
		p.Rel("word/document.xml", ooxmltest.RelPackage, "embeddings/bomb.docx")
		p.AddBytes("word/embeddings/bomb.docx", docx, bomb)
		inner = p.Bytes()
	}
	return inner, levels * big.Len()
}

// embeddedStored is a document that embeds a package, compressed, that is
// a document whose members are stored: its body, 1.6 GB of paragraphs,
// is as it is in the embedded file, which reading decompresses whole.
func embeddedStored() ([]byte, int64) {
	inner := storedZip(ooxmltest.Docx(""), "word/document.xml",
		wordBody("<w:p><w:r><w:t>Lorem ipsum dolor sit amet, consectetur adipiscing elit.</w:t></w:r></w:p>", limittest.Ratio*limittest.High))
	p := ooxmltest.Docx(ooxmltest.Para("A document with a document in it."))
	p.Rel("word/document.xml", ooxmltest.RelPackage, "embeddings/inner.docx")
	p.AddBytes("word/embeddings/inner.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", nil)
	return pack(p, limittest.Member{Name: "word/embeddings/inner.docx", Big: &inner}), inner.Len()
}

// storedZip returns the package p, with big in place of its part name, as
// a zip archive whose members are stored, not compressed: a Repeat whose
// Body is big's, so that it is never held. The archive's directory is
// made by archive/zip, which is given the big member's bytes and only
// counts those of its Body.
func storedZip(p *ooxmltest.Package, name string, big limittest.Repeat) limittest.Repeat {
	data := pack(p) // the small parts, read back
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		panic(err)
	}
	var out countingWriter
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		if f.Name == name {
			continue
		}
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Store})
		w.Write(b)
	}
	n := uint64(big.Len())
	w, _ := zw.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Store, CRC32: big.CRC32(), CompressedSize64: n, UncompressedSize64: n})
	w.Write(big.Head)
	zw.Flush()
	head := bytes.Clone(out.Bytes())
	out.skip = true
	seg := bytes.Repeat(big.Body, 1024)
	left := big.Count
	for ; left >= 1024; left -= 1024 {
		w.Write(seg)
	}
	w.Write(seg[:left*int64(len(big.Body))])
	zw.Flush()
	out.skip = false
	out.Reset()
	w.Write(big.Tail)
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return limittest.Repeat{Head: head, Body: big.Body, Tail: bytes.Clone(out.Bytes()), Count: big.Count}
}

// countingWriter keeps what is written to it, except while skip is set.
type countingWriter struct {
	bytes.Buffer
	skip bool
}

func (w *countingWriter) Write(p []byte) (int, error) {
	if w.skip {
		return len(p), nil
	}
	return w.Buffer.Write(p)
}

// flatEmbedded is a Flat OPC document that embeds a document whose body
// decompresses to 1.6 GB.
func flatEmbedded() ([]byte, int64) {
	inner, stands := documentBomb()
	p := ooxmltest.Docx(ooxmltest.Para("A document with a document in it."))
	p.Rel("word/document.xml", ooxmltest.RelPackage, "embeddings/inner.docx")
	p.AddBytes("word/embeddings/inner.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", inner)
	flat, ok := ooxmltest.FlatOPC(p.Bytes())
	if !ok {
		panic("no Flat OPC")
	}
	return flat, stands
}
