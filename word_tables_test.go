package gofastooxml_test

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"

	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// oracleTable is one table as testdata/gen/tools.py's python-docx-tables
// reads it: the tables of python-docx's Document.tables, with merged
// cells resolved on python-docx's grid.
type oracleTable struct {
	// Ordinal is the table's index among all w:tbl elements of the main
	// document part, in document order.
	Ordinal int `json:"ordinal"`
	Rows    int `json:"rows"`
	Cols    int `json:"cols"`
	// Cells holds one region per entry: row, col, row span, col span,
	// text, and whether python-docx's cell text reads all it holds.
	Cells [][]any `json:"cells"`
	// Partial: python-docx does not see all the table's rows and cells
	// (some are in a content control); the table is counted, not scored.
	Partial bool   `json:"partial"`
	Error   string `json:"error"`
}

// tableScore counts how this library's tables agree with python-docx's.
// Every count is of the tables python-docx lists in Document.tables: the
// tables directly in the body.
type tableScore struct {
	files, tables, pythonFailed int
	// partial: tables python-docx does not see whole; unlaid: tables
	// python-docx cannot lay out on a grid. Neither is scored.
	partial, unlaid int
	// matched: tables this library gives as a table at the same place;
	// shaped: of those, with the same number of rows and columns.
	matched, shaped int
	// merges: python-docx's merged regions (a span over 1), and how many
	// this library gives with the same row, column and spans; extraMerges
	// are this library's merges python-docx does not have.
	merges, mergesFound, extraMerges int
	// Cells, in four counts by whether the table has merged cells and
	// whether the cell is plain: one whose content python-docx's cell
	// text reads in full. exact counts those with the same text after
	// white space is collapsed.
	cells, exact [2][2]int
}

func (s *tableScore) add(o tableScore) {
	s.files += o.files
	s.tables += o.tables
	s.pythonFailed += o.pythonFailed
	s.partial += o.partial
	s.unlaid += o.unlaid
	s.matched += o.matched
	s.shaped += o.shaped
	s.merges += o.merges
	s.mergesFound += o.mergesFound
	s.extraMerges += o.extraMerges
	for i := range 2 {
		for j := range 2 {
			s.cells[i][j] += o.cells[i][j]
			s.exact[i][j] += o.exact[i][j]
		}
	}
}

// Indexes into tableScore.cells: [merged][plainCell].
const (
	noMerges, withMerges = 0, 1
	otherCell, plainCell = 0, 1
)

// scores returns the figures TestWordTableCorpus reports and holds to
// floors.
func (s *tableScore) scores() []struct {
	what      string
	got       float64
	of, total int
} {
	sum := func(a [2][2]int, merged, isPlain int) int {
		n := 0
		for m := range 2 {
			for p := range 2 {
				if (merged < 0 || m == merged) && (isPlain < 0 || p == isPlain) {
					n += a[m][p]
				}
			}
		}
		return n
	}
	type figure = struct {
		what      string
		got       float64
		of, total int
	}
	f := func(what string, of, total int) figure { return figure{what, ratio(of, total), of, total} }
	return []figure{
		f("tables read as a table of the same shape", s.shaped, s.tables-s.partial-s.unlaid),
		f("merged regions found", s.mergesFound, s.merges),
		f("plain cells exact, tables without merges", s.exact[noMerges][plainCell], s.cells[noMerges][plainCell]),
		f("plain cells exact, tables with merges", s.exact[withMerges][plainCell], s.cells[withMerges][plainCell]),
		f("plain cells exact, all tables", sum(s.exact, -1, plainCell), sum(s.cells, -1, plainCell)),
	}
}

func (s *tableScore) log(t *testing.T, set string) {
	t.Helper()
	t.Logf("%s: %d files, %d tables (not scored: %d python-docx does not see whole, %d it cannot lay out; %d files python-docx fails on); %d read as a table at the same place, %d of the same shape; merged regions %d of %d found, %d more here; cells not plain (not scored): %d of %d exact",
		set, s.files, s.tables, s.partial, s.unlaid, s.pythonFailed, s.matched, s.shaped, s.mergesFound, s.merges, s.extraMerges,
		s.exact[noMerges][otherCell]+s.exact[withMerges][otherCell], s.cells[noMerges][otherCell]+s.cells[withMerges][otherCell])
	for _, c := range s.scores() {
		t.Logf("%s: %s: %d of %d (%.4f)", set, c.what, c.of, c.total, c.got)
	}
}

// tableFloors are the scores TestWordTableCorpus holds the dev set to, in
// the order of tableScore.scores. Every one measured 1 when they were set
// (128 tables, 266 merged regions, 2,756 and 3,122 plain cells, 5,878 in
// all). The margins: one table, two merged regions, and two, three and
// five cells may differ before a floor fails. See bench/README.md.
var tableFloors = []float64{0.99, 0.99, 0.999, 0.999, 0.999}

// TestWordTableCorpus scores the tables of every sound Word file in the
// corpus against python-docx. python-docx gives a merged cell once for
// every grid position it covers, so it is no oracle for merges as it
// stands: testdata/gen/tools.py's python-docx-tables reads the grid
// from python-docx's own model of the XML instead (each cell's grid
// column and span, a vertical merge down to its last row), and gives each
// merged region once, with the text of its first cell and of those merged
// into it. What is scored:
//
//   - each table python-docx lists (Document.tables: the tables directly
//     in the body), matched with this library's table at the same w:tbl;
//   - its shape (rows and columns) and its merged regions;
//   - the text of each cell python-docx reads in full as Word shows it
//     ("plain": only paragraphs of runs and hyperlinks, with no numbering,
//     field, content control, nested table, tracked change, text box,
//     symbol, note reference, soft or non-breaking hyphen, page or column
//     break, or white space Word drops; see _plain in tools.py), with white
//     space collapsed. Other cells are counted, not scored.
//
// The corpus (testdata/corpus.json) is the dev set and is held to floors.
// The held-out set, the Word files of the shared Common Crawl sample
// (GOFASTOOXML_HELDOUT_DOCX, else
// ../.testdata/bench/ooxml/manifest-docx-heldout.tsv), is scored and
// reported as totals: its files are never named.
func TestWordTableCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("reads the whole corpus")
	}
	if _, ok := ooxmltest.PythonBin(t); !ok {
		t.Skip("the Python comparison environment is not set up")
	}
	var names []string
	var contents [][]byte
	for _, f := range ooxmltest.LoadManifest(t, "corpus.json") {
		if f.Format != "docx" || f.Note != "" {
			continue
		}
		if data, err := os.ReadFile(f.AbsPath(t)); err == nil {
			names, contents = append(names, f.Name), append(contents, data)
		}
	}
	if len(names) == 0 {
		t.Skip("no corpus files downloaded")
	}
	dev := scoreTables(t, names, contents, true)
	dev.log(t, "dev")
	for i, c := range dev.scores() {
		if c.got < tableFloors[i] {
			t.Errorf("dev: %s is %.4f, below the floor of %.4f", c.what, c.got, tableFloors[i])
		}
	}

	manifest := os.Getenv("GOFASTOOXML_HELDOUT_DOCX")
	if manifest == "" {
		manifest = filepath.Join(ooxmltest.Root(t), "..", ".testdata", "bench", "ooxml", "manifest-docx-heldout.tsv")
	}
	held, missing := heldOutFiles(t, manifest)
	if len(held) == 0 {
		t.Logf("held-out: no files (%s)", manifest)
		return
	}
	if missing > 0 {
		t.Errorf("held-out: %d files of the manifest are missing", missing)
	}
	labels := make([]string, len(held))
	for i := range held {
		labels[i] = fmt.Sprintf("held-out file %d", i)
	}
	h := scoreTables(t, labels, held, false)
	h.log(t, "held-out")
}

// heldOutFiles reads the files a held-out manifest lists (a header line,
// then the path relative to the manifest and its SHA-256, tab-separated)
// and counts those missing. It says nothing about any one of them.
func heldOutFiles(t *testing.T, manifest string) (files [][]byte, missing int) {
	t.Helper()
	f, err := os.Open(manifest)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		path, _, _ := strings.Cut(sc.Text(), "\t")
		data, err := os.ReadFile(filepath.Join(filepath.Dir(manifest), filepath.FromSlash(path)))
		if err != nil {
			missing++
			continue
		}
		files = append(files, data)
	}
	if sc.Err() != nil {
		t.Fatalf("held-out manifest: %v", sc.Err())
	}
	return files, missing
}

// scoreTables scores the files' tables. Files whose name may be shown
// (dev) are named in the log where a table differs; the others only
// counted.
func scoreTables(t *testing.T, names []string, contents [][]byte, show bool) tableScore {
	t.Helper()
	ooxmltest.WarmPython(t, "python-docx-tables", "docx", contents)
	var total tableScore
	failed := 0
	for i, data := range contents {
		doc, err := extract(t, data, nil)
		if err != nil {
			// The corpus files listed without a note are sound
			// packages; TestWordCorpus holds them to that.
			failed++
			continue
		}
		if warned(doc, gofastcore.WarnInputAmbiguous) || cutOff(doc) {
			continue // as in TestWordCorpus: not a reading to score
		}
		py, ok := ooxmltest.PythonOK(t, "python-docx-tables", data, "docx")
		total.files++
		if !ok || py.Error != "" {
			total.pythonFailed++
			continue
		}
		var tables []oracleTable
		if err := json.Unmarshal([]byte(py.Text), &tables); err != nil {
			t.Fatalf("python-docx-tables output: %v", err)
		}
		s, diffs := compareTables(doc, data, tables)
		total.add(s)
		if show && len(diffs) > 0 {
			t.Logf("%s: %s", names[i], strings.Join(diffs, "; "))
		}
	}
	if failed > 0 {
		t.Errorf("%d files could not be read", failed)
	}
	return total
}

// compareTables scores one file's tables and says how they differ.
func compareTables(doc *gofastcore.Document, data []byte, tables []oracleTable) (s tableScore, diffs []string) {
	body := doc.Parts[0]
	starts := tableStarts(data, body.Path)
	ours := map[int]*gofastcore.Table{}
	for i := range body.Blocks {
		b := &body.Blocks[i]
		if b.Table == nil || b.Loc.Path != "" {
			continue
		}
		if n, ok := starts[b.Loc.Offset]; ok {
			ours[n] = b.Table
		}
	}
	for _, o := range tables {
		s.tables++
		switch {
		case o.Partial:
			s.partial++
			continue
		case o.Error != "":
			s.unlaid++
			continue
		}
		mine := ours[o.Ordinal]
		if mine == nil {
			diffs = append(diffs, fmt.Sprintf("table %d not read as a table", o.Ordinal))
			continue
		}
		s.matched++
		cols := 0
		if len(mine.Rows) > 0 {
			cols = len(mine.Rows[0])
		}
		if len(mine.Rows) == o.Rows && cols == o.Cols {
			s.shaped++
		} else {
			diffs = append(diffs, fmt.Sprintf("table %d is %dx%d, python-docx %dx%d", o.Ordinal, len(mine.Rows), cols, o.Rows, o.Cols))
		}
		merged := noMerges
		want := map[gofastcore.Merge]bool{}
		for _, c := range o.Cells {
			m := gofastcore.Merge{Row: int(c[0].(float64)), Col: int(c[1].(float64)), RowSpan: int(c[2].(float64)), ColSpan: int(c[3].(float64))}
			if m.RowSpan > 1 || m.ColSpan > 1 {
				want[m] = true
				merged = withMerges
			}
		}
		s.merges += len(want)
		for _, m := range mine.Merges {
			if want[m] {
				s.mergesFound++
				delete(want, m)
			} else {
				s.extraMerges++
				diffs = append(diffs, fmt.Sprintf("table %d: merge %+v not python-docx's", o.Ordinal, m))
			}
		}
		for m := range want {
			diffs = append(diffs, fmt.Sprintf("table %d: python-docx's merge %+v not found", o.Ordinal, m))
		}
		for _, c := range o.Cells {
			r, col, isPlain := int(c[0].(float64)), int(c[1].(float64)), c[5].(bool)
			// Every go-fast library writes the ligatures U+FB00 to U+FB06
			// as their letters (gofastcore.ExpandLigatures).
			text := gofastcore.ExpandLigatures(c[4].(string))
			p := otherCell
			if isPlain {
				p = plainCell
			}
			s.cells[merged][p]++
			got := ""
			if r < len(mine.Rows) && col < len(mine.Rows[r]) {
				got = mine.Rows[r][col]
			}
			if collapse(got) == collapse(text) {
				s.exact[merged][p]++
			} else if isPlain {
				diffs = append(diffs, fmt.Sprintf("table %d cell %d,%d: %q, python-docx %q", o.Ordinal, r, col, clipText(collapse(got)), clipText(collapse(text))))
			}
		}
	}
	return s, diffs
}

// wordNS is the WordprocessingML namespace python-docx reads.
const wordNS = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func clipText(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "..."
	}
	return s
}

// tableStarts maps the byte offset of each w:tbl start tag in a package's
// member to its index among them, in document order. It reads the member
// with encoding/xml, not this library's scanner.
func tableStarts(pkg []byte, member string) map[int64]int {
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		return nil
	}
	for _, f := range zr.File {
		if f.Name != member {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil
		}
		defer rc.Close()
		d := xml.NewDecoder(io.LimitReader(rc, 1<<30))
		d.Strict = false
		starts := map[int64]int{}
		for {
			at := d.InputOffset()
			tok, err := d.Token()
			if err != nil {
				return starts
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "tbl" && se.Name.Space == wordNS {
				starts[at] = len(starts)
			}
		}
	}
	return nil
}

// The score sees what it is meant to: on the tables fixture, as this
// library and LibreOffice save it (a merge down two rows, one across two
// columns), every table, merge and cell agrees; a cell with other text, a
// merge that is not python-docx's and one not found each count against
// it.
func TestWordTableScore(t *testing.T) {
	if _, ok := ooxmltest.PythonBin(t); !ok {
		t.Skip("the Python comparison environment is not set up")
	}
	for _, f := range ooxmltest.LoadManifest(t, "fixtures.json") {
		if f.Name != "tables" && f.Name != "tables.lo" {
			continue
		}
		t.Run(f.Name, func(t *testing.T) {
			data := f.Read(t, false)
			doc, err := extract(t, data, nil)
			if err != nil {
				t.Fatal(err)
			}
			py := ooxmltest.Python(t, "python-docx-tables", data, "docx")
			if py.Error != "" {
				t.Fatal(py.Error)
			}
			var tables []oracleTable
			if err := json.Unmarshal([]byte(py.Text), &tables); err != nil {
				t.Fatal(err)
			}
			s, diffs := compareTables(doc, data, tables)
			if s.tables != 1 || s.shaped != 1 || s.merges != 2 || s.mergesFound != 2 || s.extraMerges != 0 ||
				s.cells[withMerges][plainCell] != 10 || s.exact[withMerges][plainCell] != 10 || len(diffs) != 0 {
				t.Fatalf("as read: %+v %q", s, diffs)
			}

			var tbl *gofastcore.Table
			for _, b := range doc.Parts[0].Blocks {
				if b.Table != nil {
					tbl = b.Table
				}
			}
			tbl.Rows[1][1] = "changed"
			tbl.Merges[0].RowSpan = 1
			s, diffs = compareTables(doc, data, tables)
			if s.exact[withMerges][plainCell] != 9 || s.mergesFound != 1 || s.extraMerges != 1 || len(diffs) != 3 {
				t.Fatalf("changed: %+v %q", s, diffs)
			}
		})
	}
}
