// Package chart reads a chart part: the classic charts of DrawingML (c:)
// and the kinds Office added in 2016 (cx:), as Word, Excel and PowerPoint
// all store them.
//
// What a chart shows is its data: the names of its series, its categories
// and its values, as the chart's cache holds them. They are given as a
// table, with the chart's title as a caption before it and its type and
// the titles of its axes as attributes (gofastcore.RoleChart). The values
// are written through their number formats, as the chart labels them.
//
// The cache is what the chart was drawn from when it was saved; the
// workbook it was taken from may say something else now, and is not
// consulted. A series the chart's filter leaves out is declared not
// drawn, and its table is marked hidden.
package chart

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/numfmt"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/outside"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// Limits on what a chart part may make the reader hold. The text the
// chart becomes is bounded by the document's text budget; these bound the
// work done before it is charged.
const (
	maxSeries = warn.MaxChartSeries
	maxPoints = warn.MaxChartPoints // points of one series or one level of categories
	maxLevels = warn.MaxChartLevels // levels of categories
	maxKinds  = warn.MaxChartAxes
	maxAxes   = warn.MaxChartAxes
	maxValues = warn.MaxChartValues // sets of values of one series
	maxTexts  = warn.MaxChartTexts  // data labels and text boxes of one chart
	maxTitle  = warn.MaxChartTitle  // bytes of a title, of a series' name
	// The points of all the series of a chart, and the cells of all its
	// tables: what is held before any of it is charged to the budget.
	maxTotal = warn.MaxChartTotal
)

// Chart is what a chart part says.
type Chart struct {
	// Kinds are the types of the chart's plots, lowercase as the source
	// names them ("bar", "line", "pie", "waterfall"), in order, each once.
	Kinds []string
	// Title is the chart's title as shown; AxisX and AxisY are the titles
	// of its horizontal and vertical axes.
	Title, AxisX, AxisY string
	// Tables are the chart's data: one for each set of series that share
	// their categories.
	Tables []Table
	// Rels are the chart part's relationships, among them the workbook a
	// chart in a document or presentation embeds; RelsErr is what stopped
	// them being read to their end (those read before it are kept), for
	// the caller to note under opc.RelsName of the chart part.
	Rels    []opc.Rel
	RelsErr error
	// Removed counts control characters taken out of its text.
	Removed int
	// Lost counts what the reader's fixed bounds left out.
	Lost warn.Lost
	// Unread counts what the chart holds of kinds that are not read, by
	// kind.
	Unread map[string]int
	// Texts are the text the chart shows that is neither its title nor
	// its data: its data labels with text of their own (c:dLbl/c:tx/c:rich,
	// not the value or category the chart labels a point with), then the
	// text boxes drawn on it (c:userShapes), a paragraph each, its lines a
	// line break apart. They follow its tables.
	Texts []string
	// Shapes is the part of the shapes drawn on the chart, if it has
	// one, and ShapesErr what stopped it being read to its end;
	// ShapesRelsErr is what stopped its relationships being read to
	// their end (opc.RelsName of Shapes), those read before it kept.
	Shapes        string
	ShapesErr     error
	ShapesRelsErr error
	// External counts the places of the chart that refer outside the
	// document, for input.external_reference: in the chart part and the
	// part of its shapes, each element that names a relationship that
	// counts (outside.Counts), the workbook of a chart linked to one
	// (c:externalData) or a picture that fills a part of it, and each
	// such relationship that nothing read names, once.
	External int
	// Data is the member of the workbook embedded with a chart of a
	// document or presentation (c:externalData), whose cells its series
	// name; DataOutside says the workbook is outside the file. InWorkbook
	// is set by the caller for a chart of a workbook, whose series name
	// the workbook's own cells (Blocks).
	Data        string
	DataOutside bool
	InWorkbook  bool
}

// Table is a table of a chart's data: a header row with the names of the
// series, a column for each level of categories, outermost first, and a
// column of values for each series.
type Table struct {
	Rows [][]string
	// Refs are the cells each column's data is taken from, as the file
	// writes them ("Sheet1!$B$2:$B$5"): the categories' for each column
	// of categories, the series' values for each other; "" where none is
	// given.
	Refs []string
	// Filtered: the file declares the series filtered out of the chart.
	Filtered bool
}

// dim is the data of one dimension of a series: its categories (several
// levels, innermost first) or its values (one level).
type dim struct {
	levels [][]string
	ref    string // the cells it is taken from (c:f), as written
}

func (d *dim) len() int {
	n := 0
	for _, l := range d.levels {
		n = max(n, len(l))
	}
	return n
}

func (d *dim) equal(o *dim) bool {
	if len(d.levels) != len(o.levels) {
		return false
	}
	for i := range d.levels {
		a, b := d.levels[i], o.levels[i]
		if len(a) != len(b) {
			return false
		}
		for j := range a {
			if a[j] != b[j] {
				return false
			}
		}
	}
	return true
}

type series struct {
	name   string
	cats   dim
	vals   []dim // one for most kinds; a bubble chart's sizes, and the dimensions of a chart of the newer kind, are more
	hidden bool
}

// reader holds what is shared while one part is read.
type reader struct {
	s        xmlscan.Scanner
	date1904 bool
	removed  int
	buf      []byte
	formats  map[string]*numfmt.Format
	total    int  // points held so far
	cut      bool // points were left out
	lost     *warn.Lost
	labels   []string // data labels with text of their own
	// The places of the part that refer outside the document, and its
	// relationships by id if any of them counts (nil if none does).
	places outside.Places
	rels   map[string]opc.Rel
	// all are the part's relationships, and data what c:externalData
	// names: the target of the workbook embedded with the chart, or
	// dataOut for one outside the file (Chart.Data).
	all     []opc.Rel
	data    string
	dataOut bool
}

// relsByID returns rels by id if any of them counts (outside.Counts),
// and nil if none does: nothing in the part is then a place.
func relsByID(rels []opc.Rel) map[string]opc.Rel {
	if outside.Rels(rels) == 0 {
		return nil
	}
	m := make(map[string]opc.Rel, len(rels))
	for _, rel := range rels {
		m[rel.ID] = rel
	}
	return m
}

// skip reads to the end of the current element, counting the pictures
// in it that fill a part of the chart (outside.Places.Skip).
func (r *reader) skip() { r.places.Skip(&r.s, r.rels) }

// external reads c:externalData or cx:externalData, the workbook of the
// chart's data, which is a place if it is outside the file.
func (r *reader) external() {
	id, _ := r.s.Attr(ns.Rel, "id")
	r.places.Use(r.rels, id)
	for _, rel := range r.all {
		if rel.ID == string(id) {
			if rel.External {
				r.dataOut = true
			} else {
				r.data = rel.Target
			}
		}
	}
	r.s.Skip()
}

// scanOptions give elements nested deeper than the scanner's bound as
// tokens with their names, their end tags counted and not matched to their
// start tags, counted in the warning of what the scanners' bounds cut
// (xmlscan's DeepNames): the reader reads them as any other, and the text
// in them with them.
var scanOptions = &xmlscan.Options{Spaces: ns.Spaces, DeepNames: true}

// Read reads the chart part name of pkg, of either kind.
func Read(pkg *opc.Package, name string) (*Chart, error) {
	c := &Chart{}
	c.Rels, c.RelsErr = pkg.Rels(name)
	r := &reader{formats: map[string]*numfmt.Format{}, lost: &c.Lost, rels: relsByID(c.Rels), all: c.Rels}
	closer, err := pkg.Scan(name, &r.s, scanOptions)
	if err != nil {
		return nil, err
	}
	defer closer.Close()
	var list []series
	shapes := ""
	for {
		for r.s.Next() != xmlscan.EOF {
			if r.s.Kind() != xmlscan.Start {
				continue
			}
			switch {
			case r.s.Is(ns.Chart, "chartSpace"):
				list, shapes = r.classic(c)
			case r.s.Is(ns.ChartEx, "chartSpace"):
				list = r.newer(c)
			default:
				r.skip()
			}
		}
		if !pkg.Again(closer) {
			break
		}
	}
	c.Removed = r.removed
	c.External = r.places.Total(r.rels)
	if r.data != "" {
		c.Data = pkg.Written(r.data) // as the file names it
	}
	c.DataOutside = r.dataOut
	c.Texts = r.labels
	c.userShapes(pkg, shapes)
	c.Tables = tables(list, &r.cut)
	if r.cut {
		c.Lost.Add(warn.CapChartTotal, 1)
	}
	if err := r.s.Err(); err != nil {
		return c, err
	}
	return c, nil
}

// kind adds a type of plot to the chart, once.
func (c *Chart) kind(k string) {
	k = strings.ToLower(c.Lost.Label(k))
	if k == "" {
		return
	}
	for _, have := range c.Kinds {
		if have == k {
			return
		}
	}
	if len(c.Kinds) >= maxKinds {
		c.Lost.Add(warn.CapChartAxes, 1)
		return
	}
	c.Kinds = append(c.Kinds, k)
}

// value writes a value of a point through its number format.
func (r *reader) value(raw, code string) string {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		t, n := clean.String([]byte(raw), clean.Prose)
		r.removed += n
		return t
	}
	f := numfmt.General()
	if code != "" && !strings.EqualFold(code, "General") {
		var ok bool
		if f, ok = r.formats[code]; !ok {
			if len(r.formats) < 256 {
				f = numfmt.Parse(code)
				r.formats[code] = f
			} else {
				f = numfmt.Parse(code)
			}
		}
	}
	r.buf, _ = f.Number(r.buf[:0], v, r.date1904)
	t, _ := clean.String(r.buf, clean.Prose)
	return t
}

// points reads the points of a cache or a literal (c:strCache, c:numCache,
// c:lvl, c:strLit, c:numLit; cx:lvl), whose Start token is current, into
// one level. numeric says the values are numbers, to be formatted.
func (r *reader) points(space xmlscan.Space, numeric bool, code string) []string {
	s := &r.s
	count := -1
	if v, ok := s.Attr(xmlscan.NoSpace, "ptCount"); ok {
		count = atoi(v)
	}
	if v, ok := s.Attr(xmlscan.NoSpace, "formatCode"); ok {
		code = string(v)
	}
	var idx []int
	var vals []string
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(space, "ptCount"):
			if v, ok := s.Attr(xmlscan.NoSpace, "val"); ok {
				count = atoi(v)
			}
		case s.Is(space, "formatCode"):
			r.buf = s.AppendText(r.buf[:0])
			code = string(bytes.TrimSpace(r.buf))
		case s.Is(space, "pt"):
			i := -1
			if v, ok := s.Attr(xmlscan.NoSpace, "idx"); ok {
				i = atoi(v)
			}
			own := code
			if v, ok := s.Attr(xmlscan.NoSpace, "formatCode"); ok {
				own = string(v)
			}
			var raw string
			if space == ns.ChartEx {
				raw = r.textRaw()
			} else {
				pd := s.Depth()
				for s.Next() != xmlscan.EOF && s.Depth() >= pd {
					if s.Kind() == xmlscan.Start && s.Is(space, "v") {
						raw = r.textRaw()
					}
				}
			}
			if i >= maxPoints {
				r.lost.Add(warn.CapChartPoints, 1)
				continue
			}
			if i < 0 {
				continue
			}
			if numeric {
				raw = r.value(raw, own)
			} else {
				t, n := clean.String([]byte(raw), clean.Prose)
				r.removed += n
				raw = t
			}
			idx, vals = append(idx, i), append(vals, raw)
		default:
			s.Skip()
		}
	}
	// Points the cache counts and does not hold are empty: gaps in the
	// data. Every point held, empty or not, counts towards the chart's
	// total.
	n := max(count, 0) // -1 when the cache gives no count
	for _, i := range idx {
		n = max(n, i+1)
	}
	n = min(n, maxPoints)
	if r.total+n > maxTotal {
		n, r.cut = max(maxTotal-r.total, 0), true
	}
	r.total += n
	out := make([]string, n)
	for k, i := range idx {
		if i < n {
			out[i] = vals[k]
		}
	}
	return out
}

// textRaw returns the text of the current element as it is.
func (r *reader) textRaw() string {
	r.buf = r.s.AppendText(r.buf[:0])
	return string(r.buf)
}

func atoi(b []byte) int {
	n, err := strconv.Atoi(string(bytes.TrimSpace(b)))
	if err != nil || n < 0 {
		return -1
	}
	return n
}

// tables groups the series by their categories: series that share them
// share a table. Series filtered out of the chart go to tables of their
// own, after the others.
func tables(list []series, cut *bool) []Table {
	var out []Table
	for _, hidden := range []bool{false, true} {
		done := make([]bool, len(list))
		for i := range list {
			if done[i] || list[i].hidden != hidden {
				continue
			}
			group := []*series{&list[i]}
			for j := i + 1; j < len(list); j++ {
				if !done[j] && list[j].hidden == hidden && list[j].cats.equal(&list[i].cats) {
					group = append(group, &list[j])
					done[j] = true
				}
			}
			out = append(out, table(group, hidden, cut))
		}
	}
	return out
}

func table(group []*series, hidden bool, cut *bool) Table {
	cats := &group[0].cats
	levels := len(cats.levels)
	n := cats.len()
	cols := levels
	for _, s := range group {
		for k := range s.vals {
			n = max(n, s.vals[k].len())
			cols++
		}
	}
	if cols > 0 && (n+1)*cols > maxTotal {
		n, *cut = maxTotal/cols-1, true
	}
	rows := make([][]string, 0, n+1)
	head := make([]string, cols)
	c := levels
	for _, s := range group {
		for range s.vals {
			head[c] = s.name
			c++
		}
	}
	rows = append(rows, head)
	for i := 0; i < n; i++ {
		row := make([]string, cols)
		for l := 0; l < levels; l++ {
			level := cats.levels[levels-1-l] // outermost first
			if i < len(level) {
				row[l] = level[i]
			}
		}
		c := levels
		for _, s := range group {
			for k := range s.vals {
				if v := s.vals[k].levels; len(v) > 0 && i < len(v[0]) {
					row[c] = v[0][i]
				}
				c++
			}
		}
		rows = append(rows, row)
	}
	refs := make([]string, cols)
	for l := 0; l < levels; l++ {
		refs[l] = cats.ref
	}
	c = levels
	for _, s := range group {
		for k := range s.vals {
			refs[c] = s.vals[k].ref
			c++
		}
	}
	return Table{Rows: rows, Refs: refs, Filtered: hidden}
}

// Blocks returns the chart as blocks: a caption with its title, if it has
// one, and a table block for each of its tables, with name (the name the
// source gives the chart, if any), the chart's type and its axes' titles.
// What they hold is taken from budget: the caption and each table are
// blocks, each cell takes gofastcore.CellCost, and the text its bytes. A
// table there is no room for in full keeps the rows that fit; cut reports
// that the budget ran out. taken is what was taken.
func (c *Chart) Blocks(budget *gofastcore.TextBudget, name string) (blocks []gofastcore.Block, taken int64, cut bool) {
	if c.Title != "" {
		n := gofastcore.BlockCost + len(c.Title)
		if !budget.Take(n) {
			return nil, taken, true
		}
		taken += int64(n)
		blocks = append(blocks, gofastcore.Block{Kind: gofastcore.KindCaption, Text: c.Title})
	}
	attrs := map[string]string{gofastcore.AttrRole: gofastcore.RoleChart}
	if len(c.Kinds) > 0 {
		attrs[gofastcore.AttrChart] = strings.Join(c.Kinds, " ")
	}
	if c.AxisX != "" {
		attrs[gofastcore.AttrAxisX] = c.AxisX
	}
	if c.AxisY != "" {
		attrs[gofastcore.AttrAxisY] = c.AxisY
	}
	if name != "" {
		attrs[gofastcore.AttrName] = name
	}
	// The attributes are text the file decides, given with every table.
	said := 0
	for _, v := range attrs {
		said += len(v)
	}
	for k := range c.Tables {
		t := &c.Tables[k]
		cols := 0
		if len(t.Rows) > 0 {
			cols = len(t.Rows[0])
		}
		if cols == 0 {
			continue
		}
		fit := warn.FitRows(budget, len(t.Rows), cols)
		if fit == 0 {
			return blocks, taken, true
		}
		taken += int64(gofastcore.BlockCost + gofastcore.CellCost*fit*cols)
		rows := t.Rows[:fit]
		cut = fit < len(t.Rows)
		for i, row := range rows {
			n := 0
			for _, cell := range row {
				n += len(cell)
			}
			if !budget.Take(n) {
				rows, cut = rows[:i], true
				break
			}
			taken += int64(n)
		}
		if len(rows) == 0 {
			return blocks, taken, true
		}
		if budget.Take(said) {
			taken += int64(said)
		} else {
			cut = true
		}
		b := gofastcore.Block{Kind: gofastcore.KindTable, Table: &gofastcore.Table{Rows: rows, HeaderRows: 1}, Attrs: make(map[string]string, len(attrs))}
		if locs, n := c.colLocs(t.Refs); locs != nil {
			if budget.Take(n) {
				taken += int64(n)
				b.Table.ColLocs = locs
			} else {
				cut = true
			}
		}
		for key, v := range attrs {
			b.Attrs[key] = v
		}
		if t.Filtered {
			b.SetDisplayWhole(gofastcore.DisplayHidden)
		}
		blocks = append(blocks, b)
		if cut {
			return blocks, taken, true
		}
	}
	// What else the chart shows: labels of its own, text boxes.
	for _, text := range c.Texts {
		n := gofastcore.BlockCost + len(text)
		if !budget.Take(n) {
			return blocks, taken, true
		}
		taken += int64(n)
		blocks = append(blocks, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text})
	}
	return blocks, taken, false
}

// userShapes counts the shapes with text drawn on the chart, in the part
// the chart's relationship id names (c:userShapes). A shape counts if
// any of its text is more than spaces.
func (c *Chart) userShapes(pkg *opc.Package, id string) {
	if id == "" {
		return
	}
	name := ""
	for _, rel := range c.Rels {
		if rel.ID == id && !rel.External && ns.IsRel(rel.Type, ns.RelChartUser) {
			name = rel.Target
			break
		}
	}
	if name == "" || !pkg.Has(name) {
		return
	}
	c.Shapes = name
	// The places of the shapes' part: the pictures among them, and
	// each of its relationships that counts and that none names.
	rels, err := pkg.Rels(name)
	c.ShapesRelsErr = err
	own := relsByID(rels)
	var places outside.Places
	defer func() { c.External += places.Total(own) }()
	var s xmlscan.Scanner
	closer, err := pkg.Scan(name, &s, scanOptions)
	if err != nil {
		c.ShapesErr = err
		return
	}
	defer closer.Close()
	var buf []byte
	for {
		for s.Next() != xmlscan.EOF {
			if s.Kind() != xmlscan.Start {
				continue
			}
			if !s.Is(ns.ChartDraw, "sp") {
				if own != nil {
					places.Picture(&s, own)
				}
				continue
			}
			var lines []string
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				switch {
				case s.Kind() != xmlscan.Start:
				case s.Is(ns.Draw, "p"):
					buf = buf[:0]
					pd := s.Depth()
					for s.Next() != xmlscan.EOF && s.Depth() >= pd {
						if s.Kind() == xmlscan.Start && s.Is(ns.Draw, "t") {
							buf = s.AppendText(buf)
						}
					}
					line, removed := clean.String(bytes.TrimSpace(buf), clean.Prose)
					c.Removed += removed
					if line != "" {
						lines = append(lines, line)
					}
				case own != nil:
					places.Picture(&s, own)
				}
			}
			if len(lines) > 0 && len(c.Texts) < maxTexts {
				c.Texts = append(c.Texts, strings.Join(lines, "\n"))
			} else if len(lines) > 0 {
				c.Lost.Add(warn.CapChartTexts, 1)
			}
		}
		if !pkg.Again(closer) {
			break
		}
	}
	c.ShapesErr = s.Err()
}

// colLocs returns the places of a table's columns (Table.ColLocs): the
// cells each is taken from, where they are cells of this file: of the
// workbook itself, for a chart of a workbook, or of the workbook
// embedded with the chart (Loc.Path). A reference that is not one range
// of cells of one sheet (a defined name, a union, a cell of another
// workbook) gives none. n is the bytes of text they hold, for the
// budget. Nil when no column has one.
func (c *Chart) colLocs(refs []string) (locs []gofastcore.Location, n int) {
	path := ""
	switch {
	case c.DataOutside:
		return nil, 0
	case c.Data != "" && !gofastcore.PathOK(c.Data):
		return nil, 0 // a workbook whose name is no path
	case c.Data != "":
		path = c.Data
	case !c.InWorkbook:
		return nil, 0 // the cells of no workbook in the file
	}
	for i, ref := range refs {
		if !isRange(ref) {
			continue
		}
		if locs == nil {
			locs = make([]gofastcore.Location, len(refs))
		}
		locs[i] = gofastcore.Location{Range: ref, Path: path}
		n += len(ref) + len(path)
	}
	return locs, n
}

// isRange reports whether a reference is one range of cells of a named
// sheet in A1 notation, as a chart's c:f writes it: "Sheet1!$B$2:$B$5",
// "'Q1 data'!A2", with or without the "$" of absolute references.
func isRange(ref string) bool {
	sheet, cells, ok := strings.Cut(ref, "!")
	if strings.HasPrefix(ref, "'") {
		// A quoted name, in which "''" is a quote and "!" may stand.
		i := 1
		for i < len(ref) {
			if ref[i] == '\'' {
				if i+1 < len(ref) && ref[i+1] == '\'' {
					i += 2
					continue
				}
				break
			}
			i++
		}
		if i >= len(ref) || i+1 >= len(ref) || ref[i+1] != '!' || i == 1 {
			return false
		}
		sheet, cells, ok = ref[1:i], ref[i+2:], true
	}
	if !ok || sheet == "" || strings.ContainsAny(sheet, "[]") {
		return false // no sheet, or another workbook's ([1]Sheet1)
	}
	from, to, two := strings.Cut(cells, ":")
	return isCell(from) && (!two || isCell(to))
}

// isCell reports an A1 cell reference: letters, then digits, each
// optionally after "$".
func isCell(s string) bool {
	s = strings.TrimPrefix(s, "$")
	i := 0
	for i < len(s) && i < 3 && (s[i] >= 'A' && s[i] <= 'Z' || s[i] >= 'a' && s[i] <= 'z') {
		i++
	}
	if i == 0 {
		return false
	}
	s = strings.TrimPrefix(s[i:], "$")
	if s == "" || len(s) > 7 || s[0] == '0' {
		return false
	}
	for j := 0; j < len(s); j++ {
		if s[j] < '0' || s[j] > '9' {
			return false
		}
	}
	return true
}
