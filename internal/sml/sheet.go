package sml

import (
	"bytes"
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/numfmt"
	"github.com/go-fast-docs/go-fast-core/symbol"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/dml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/outside"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
	"github.com/go-fast-docs/go-fast-ooxml/internal/xlsb"
)

// The size of a sheet: 1,048,576 rows and 16,384 columns. A cell placed
// outside it is not a cell.
const (
	maxRows = warn.MaxRows
	maxCols = warn.MaxCols
)

// cell is one cell that shows something. Empty cells are not kept.
type cell struct {
	text   string
	row    int32 // from 0
	col    int32
	hidden gofastcore.Display // what the file declares about its display, where the cell itself is the reason
}

// rect is a rectangle of cells, both corners included.
type rect struct{ r0, c0, r1, c1 int32 }

// span is a run of rows or columns, both ends included.
type span struct{ lo, hi int32 }

// sheet reads one worksheet. Each sheet is read by one goroutine and
// shares nothing that changes with the others, apart from the workbook's
// budgets.
type sheet struct {
	wb   *workbook
	ctx  context.Context
	part gofastcore.Part
	name string // the worksheet's part
	rels map[string]opc.Rel
	list []opc.Rel
	// partSize is the size the archive declares for the sheet's part, if
	// it is read whole as XML, for foreseeing its cells (grow); else 0.
	partSize int64

	s          xmlscan.Scanner
	bin        bool      // the sheet's part is records (binary.go), not XML
	preserve   bool      // xml:space="preserve" is in force in the worksheet's root
	lost       warn.Lost // what the fixed bounds left out of the sheet
	capped     bool      // and some was
	cells      []cell
	unsorted   bool
	nextRow    int32 // the row after the last one read: a row before it is out of order
	hiddenRows []int32
	hiddenCols []span
	merges     []rect
	tables     []string       // parts of the tables the sheet declares
	charts     []opc.Rel      // what the charts read embed: their workbooks
	external   int            // places of what is drawn on the sheet that refer outside the file
	actions    int            // actions of its drawings that start a program, open a file or run a macro
	places     outside.Places // places of the sheet's own part that do
	chartSheet bool           // a sheet that is one chart
	lists      []choiceList
	messages   []validationMessage // the text the validations show
	pageTexts  []pageText          // its page headers and footers
	// cellPictures are the pictures placed in its cells.
	cellPictures []cellPicture
	listRanges   int // the ranges of all of them
	drawings     []string
	controls     []control // the form controls the sheet names
	// controlSeen holds the shape ids of the controls read: a control
	// given in two forms is read once.
	controlSeen map[string]bool

	text   arena
	shapes dml.Text // reads the text of the shapes on the sheet
	// room is what the document may still hold of text: the cells' and
	// the shapes' (gofastcore.Limits.MaxTextBytes).
	room     *gofastcore.TextBudget
	raw, out []byte
	// numbers remembers what the formats made of the sheet's numbers of
	// late: sheets repeat them.
	numbers *numfmt.Cache

	noValue  int           // formulas stored without a result
	removed  int           // control characters taken out
	unmapped int           // codes of symbol fonts with no character
	runs     []fontRun     // the runs of the cell's inline string being read
	strRuns  []xlsb.StrRun // those of a binary workbook, as the record gives them
	pending  int64         // text of the cells read and not yet in tables

	// What cells hold besides their text (details.go).
	details         []detail // in the order of the cells, once sortDetails has run
	detailsUnsorted bool
	shared          map[int]sharedFormula
	formulasAt      map[pos]binFormula // the shared formulas of a binary sheet, by their first cell
	pend            *pendingFormula    // a binary sheet's cell waiting for its shared formula
	linkAt          map[pos]string     // links of single cells and small ranges
	links           []link             // links of large ranges
	isDate          bool               // the value just read was shown as a date
	fbuf            []byte             // for reading a formula
	symbols         []byte             // for translating text in a symbol font
	split           int                // regions too sparse to be a grid
	unread          map[string]int     // content of kinds that are not read
	damaged         []string           // parts that could not be read to their end
	cut             string             // why reading stopped early, if it did
	ssNotes         []ssNote           // the comments of a SpreadsheetML 2003 sheet, read with its cells

	// Reading a band of rows at a time (see Rows).
	pass   int                // which of the two passes over the part this is
	band   int                // rows to a band; zero when the sheet is read whole
	inBand int                // rows with cells read since the last band
	emit   func() (more bool) // hands the band on
	budget bool               // the decompression budget ran out
	macros bool               // the sheet is a sheet of macros
}

// arena holds the text of a sheet's cells in pieces, so that a cell costs
// no allocation of its own. A piece is never moved once text has been cut
// from it. The first piece is small and each is twice the one before, up
// to arenaPiece, so a sheet of a few cells does not take a large piece.
type arena struct {
	b    strings.Builder
	next int // the size of the next piece; 0 before the first
}

const (
	arenaFirst = 4 << 10
	arenaPiece = 256 << 10
)

func (a *arena) put(p []byte) string {
	if a.b.Cap()-a.b.Len() < len(p) {
		if a.next == 0 {
			a.next = arenaFirst
		}
		a.b = strings.Builder{}
		a.b.Grow(max(a.next, len(p)))
		a.next = min(2*a.next, arenaPiece)
	}
	start := a.b.Len()
	a.b.Write(p)
	return a.b.String()[start:]
}

// The passes over a worksheet's part when it is read a band at a time.
const (
	passWhole  = iota // the one pass of reading a sheet whole
	passAround        // everything but the rows: hidden columns, merged cells
	passRows          // the rows
)

// read reads the worksheet part.
func (sh *sheet) read() {
	s := &sh.s
	sh.preserve = false
	for s.Next() != xmlscan.EOF {
		if s.Kind() == xmlscan.Start && s.Depth() == 1 {
			sh.preserve = spacePreserved(s, false)
			continue
		}
		if s.Kind() != xmlscan.Start || s.Depth() != 2 {
			continue
		}
		if s.Is(ns.MC, "AlternateContent") && sh.pass == passWhole {
			// Excel 2010 writes the form controls in a form for programs
			// that know them (mc:Choice Requires="x14").
			sh.alternateControls(s)
			continue
		}
		if s.Space() != ns.Sheet {
			s.Skip()
			continue
		}
		if sh.pass == passRows && string(s.Local()) != "sheetData" {
			s.Skip() // read by the pass before
			continue
		}
		switch string(s.Local()) {
		case "sheetData":
			if sh.pass == passAround {
				s.Skip()
				continue
			}
			sh.readData()
			if sh.cut != "" {
				return
			}
		case "cols":
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() != xmlscan.Start || !s.Is(ns.Sheet, "col") {
					continue
				}
				// A hidden column, or one of no width.
				hidden := false
				if v, ok := s.Attr(xmlscan.NoSpace, "hidden"); ok && isTrue(v) {
					hidden = true
				} else if v, ok := s.Attr(xmlscan.NoSpace, "width"); ok && isZero(v) {
					hidden = true
				}
				lo, ok1 := intAttr(s, "min")
				hi, ok2 := intAttr(s, "max")
				if hidden && ok1 && ok2 && lo >= 1 && hi >= lo && len(sh.hiddenCols) < maxCols {
					sh.hiddenCols = append(sh.hiddenCols, span{int32(min(lo, maxCols) - 1), int32(min(hi, maxCols) - 1)})
				}
			}
		case "mergeCells":
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() != xmlscan.Start || !s.Is(ns.Sheet, "mergeCell") {
					continue
				}
				if len(sh.merges) >= maxMerges {
					sh.lost.Add(warn.CapMerges, 1)
					continue
				}
				if v, ok := s.Attr(xmlscan.NoSpace, "ref"); ok {
					if r, ok := parseRange(v); ok && (r.r1 > r.r0 || r.c1 > r.c0) {
						sh.merges = append(sh.merges, r)
					}
				}
			}
		case "extLst":
			// Newer data validations are kept here, whose lists are read.
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() != xmlscan.Start {
					continue
				}
				switch string(s.Local()) {
				case "dataValidation":
					if sh.pass == passWhole {
						sh.readValidation(s)
					} else {
						s.Skip()
					}
				}
			}
		case "dataValidations":
			// Drop-down lists; reading by bands leaves them out, as it
			// does comments.
			if sh.pass != passWhole {
				s.Skip()
				continue
			}
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() == xmlscan.Start && s.Is(ns.Sheet, "dataValidation") {
					sh.readValidation(s)
				}
			}
		case "hyperlinks":
			if sh.wb.opts.Spans {
				sh.readLinks(s)
			} else {
				s.Skip()
			}
		case "tableParts":
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() == xmlscan.Start && s.Is(ns.Sheet, "tablePart") {
					sh.addTable(sh.target(ns.RelTable))
				}
			}
		case "drawing":
			sh.addDrawing(sh.target(ns.RelDrawing))
			s.Skip()
		case "headerFooter":
			if sh.pass == passWhole {
				sh.readHeaderFooter(s)
			} else {
				s.Skip()
			}
		case "controls":
			if sh.pass == passWhole {
				sh.readControls(s)
			} else {
				s.Skip()
			}
		case "oleObjects":
			sh.objects()
		case "picture":
			// The sheet's background: a picture linked to a file is a
			// place.
			id, _ := s.Attr(ns.Rel, "id")
			sh.places.Use(sh.rels, id)
			s.Skip()
		default:
			s.Skip()
		}
	}
}

// objects reads oleObjects: each object, embedded or linked to a file
// outside (r:id), is one place if it is linked, however many of its
// elements name the link. The fallback of alternate content holds the
// same objects again, and does not count them again.
func (sh *sheet) objects() {
	s := &sh.s
	mark, held, holding := 0, outside.Hold{}, false
	object := 0 // the depth of the object being read, if one is
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() == xmlscan.End {
			switch {
			case s.Is(ns.Sheet, "oleObject"):
				object = 0
			case holding && s.Is(ns.MC, "Fallback"):
				sh.places.Restore(held)
				holding = false
			}
			continue
		}
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.MC, "Choice"):
			mark = sh.places.Mark()
		case s.Is(ns.MC, "Fallback"):
			if !holding {
				held, holding = sh.places.Again(mark), true
			}
		case s.Is(ns.Sheet, "oleObject"):
			id, _ := s.Attr(ns.Rel, "id")
			sh.places.Use(sh.rels, id)
			object = s.Depth()
		case object > 0 && s.Depth() > object:
			// The object's picture (objectPr r:id): the same place.
			id, _ := s.Attr(ns.Rel, "id")
			sh.places.Named(sh.rels, id)
		}
	}
	if holding {
		sh.places.Restore(held)
	}
}

const (
	maxMerges  = warn.MaxMerges
	maxTables  = warn.MaxTables
	maxVarying = 1 << 12
)

// addTable keeps the part of a declared table of the sheet, if ok.
func (sh *sheet) addTable(target string, ok bool) {
	switch {
	case !ok:
	case len(sh.tables) < maxTables:
		sh.tables = append(sh.tables, target)
	default:
		sh.lost.Add(warn.CapTableParts, 1)
	}
}

// addDrawing keeps the drawing part of the sheet, if ok.
func (sh *sheet) addDrawing(target string, ok bool) {
	switch {
	case !ok:
	case len(sh.drawings) < warn.MaxDrawingParts:
		sh.drawings = append(sh.drawings, target)
	default:
		sh.lost.Add(warn.CapDrawingParts, 1)
	}
}

// target returns the part that the current element's r:id names, if the
// relationship is of the given kind and stays inside the package.
func (sh *sheet) target(kind string) (string, bool) {
	id, ok := sh.s.Attr(ns.Rel, "id")
	if !ok {
		return "", false
	}
	rel, found := sh.rels[string(id)]
	if !found || rel.External || !ns.IsRel(rel.Type, kind) {
		return "", false
	}
	return rel.Target, true
}

func isZero(v []byte) bool {
	f, err := strconv.ParseFloat(string(v), 64)
	return err == nil && f == 0
}

// readData reads sheetData: the rows and their cells.
func (sh *sheet) readData() {
	s := &sh.s
	depth := s.Depth()
	row := int32(-1)
	data := spacePreserved(s, sh.preserve)
	for n := 0; s.Next() != xmlscan.EOF && s.Depth() >= depth; n++ {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Depth() != depth+1 || !s.Is(ns.Sheet, "row") {
			s.Skip()
			continue
		}
		if n&1023 == 0 && sh.ctx.Err() != nil {
			sh.cut = "cancelled"
			return
		}
		// A row says its number; one that does not follows the row before.
		row++
		if v, ok := s.Attr(xmlscan.NoSpace, "r"); ok {
			if r, ok := atoi(v); ok && r >= 1 {
				row = int32(min(r, maxRows+1) - 1)
			}
		}
		if row >= maxRows {
			sh.lost.Add(warn.CapSheetRows, 1)
			s.Skip()
			continue
		}
		if row < sh.nextRow {
			sh.unsorted = true // a row before the last, or the last again
		}
		sh.nextRow = row + 1
		hidden := false
		if v, ok := s.Attr(xmlscan.NoSpace, "hidden"); ok && isTrue(v) {
			hidden = true
		} else if v, ok := s.Attr(xmlscan.NoSpace, "ht"); ok && isZero(v) {
			hidden = true // a row of no height
		}
		first := len(sh.cells)
		bytesBefore := sh.readRow(row, spacePreserved(s, data))
		if !sh.rowDone(first, row, hidden, bytesBefore) {
			return
		}
	}
}

// rowDone accounts for a row just read, whose cells begin at
// sh.cells[first] and hold textBytes of text: it hands on a band when one
// is full, and charges what is kept to the document's budgets. It
// reports false if reading is to stop, sh.cut saying why.
func (sh *sheet) rowDone(first int, row int32, hidden bool, textBytes int64) bool {
	n := len(sh.cells) - first
	if n == 0 {
		return true
	}
	if hidden {
		sh.hiddenRows = append(sh.hiddenRows, row)
	}
	if sh.band > 0 {
		// A band is handed on and forgotten: what is kept does not grow
		// with the sheet, and is not counted.
		if sh.inBand++; sh.inBand >= sh.band {
			sh.inBand = 0
			if !sh.emit() {
				sh.cut = "stopped"
				return false
			}
		}
		return true
	}
	// What is kept is charged to the document's budgets, a row at a time.
	if sh.wb.cells.Add(-int64(n)) < 0 {
		sh.cells = sh.cells[:first]
		sh.cut = "the limit on the number of cells was reached"
		return false
	}
	// The text is taken from the budget when the tables are made, with
	// what their blocks and cells take; reading stops here once there
	// could be no room for it. What is counted while reading is no more
	// than the tables will take: each cell's CellCost and text, and what
	// keepDetail counted of its formula and value.
	if sh.pending += textBytes + gofastcore.CellCost*int64(n); sh.pending > sh.room.Left() {
		sh.cells = sh.cells[:first]
		sh.cut = gofastcore.TextLimitMessage("")
		return false
	}
	return true
}

// readRow reads the cells of the row whose Start token is current, and
// returns the number of bytes of text they hold. preserve says whether
// xml:space="preserve" is in force in the row.
func (sh *sheet) readRow(row int32, preserve bool) (textBytes int64) {
	s := &sh.s
	depth := s.Depth()
	col := int32(-1)
	kept := int32(-1) // the column of the last cell kept: one at or before it is out of order
	ordered := true
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Depth() != depth+1 || !s.Is(ns.Sheet, "c") {
			s.Skip()
			continue
		}
		// A cell says where it is; one that does not follows the cell
		// before. Its row is the row it is written in.
		col++
		v, hasRef := s.Attr(xmlscan.NoSpace, "r")
		if hasRef {
			if c, _, ok := parseRef(v); ok {
				col = c
			}
		}
		typ := byte('n')
		if v, ok := s.Attr(xmlscan.NoSpace, "t"); ok && len(v) > 0 {
			switch string(v) {
			case "s":
				typ = 's'
			case "inlineStr":
				typ = 'i'
			case "str":
				typ = 't'
			case "b":
				typ = 'b'
			case "e":
				typ = 'e'
			case "d":
				typ = 'd'
			}
		}
		if sh.wb.cellImages != nil && sh.pass == passWhole {
			// A picture placed in the cell (vm).
			if v, ok := s.Attr(xmlscan.NoSpace, "vm"); ok {
				if n, ok := atoi(v); ok && n <= maxRichValues {
					if img, ok := sh.wb.cellImages[int32(n)]; ok && col < maxCols {
						sh.cellPictures = append(sh.cellPictures, cellPicture{row: row, col: col, img: img})
					}
				}
			}
		}
		style := &plainStyle
		v, hasStyle := s.Attr(xmlscan.NoSpace, "s")
		if hasStyle {
			if i, ok := atoi(v); ok {
				style = sh.wb.styles.style(i)
			}
		}
		// Whether xml:space="preserve" is in force in the cell of an
		// inline string or of a formula's text result: looked up only for
		// such a cell, and only where it has attributes besides r, t and s
		// (Excel writes no other on one).
		inCell := preserve
		if (typ == 'i' || typ == 't') && s.NumAttr() > known(hasRef, hasStyle) {
			inCell = spacePreserved(s, preserve)
		}
		// The value: v, or an inline string; the formula with
		// Options.Cells.
		raw := sh.raw[:0]
		sh.runs = sh.runs[:0]
		formula, value := false, false
		f := ""
		cellDepth := s.Depth()
		for s.Next() != xmlscan.EOF && s.Depth() >= cellDepth {
			if s.Kind() != xmlscan.Start {
				continue
			}
			switch {
			case s.Is(ns.Sheet, "v"):
				if typ == 't' {
					raw = textResult(s, raw, inCell)
				} else {
					raw = s.AppendText(raw)
				}
				value = true
			case s.Is(ns.Sheet, "is"):
				raw, sh.runs = readRuns(s, raw, sh.runs[:0], inCell)
				value = true
			case s.Is(ns.Sheet, "f"):
				formula = true
				if sh.wb.opts.Cells {
					f = sh.formulaOf(s, row, col)
				} else {
					s.Skip()
				}
			default:
				s.Skip()
			}
		}
		sh.raw = raw
		if s.Err() != nil {
			// The file broke off inside this cell: what was read of its
			// value may be part of it, and part of a number is another
			// number.
			break
		}
		if col >= maxCols {
			if value && len(raw) > 0 {
				sh.lost.Add(warn.CapSheetCols, 1)
			}
			continue
		}
		if !value || len(raw) == 0 {
			// A formula of text whose result is the empty string has a
			// result; any other with none is stored without one.
			if formula && !(value && typ == 't') {
				sh.noValue++
			}
			continue
		}
		sh.isDate = false
		text, hidden := sh.value(typ, style, raw)
		if text == "" {
			continue
		}
		if col <= kept {
			ordered = false
		}
		kept = col
		textBytes += int64(len(text))
		if len(sh.cells) == cap(sh.cells) {
			sh.grow()
		}
		sh.cells = append(sh.cells, cell{text: text, row: row, col: col, hidden: hidden})
		if sh.wb.opts.Cells {
			sh.keepDetail(&sh.cells[len(sh.cells)-1], typ, raw, f, sh.isDate)
		}
	}
	if !ordered {
		sh.unsorted = true
	}
	return textBytes
}

// grow makes room for more cells than the sheet has read, before the
// next is kept. A long slice that append grows is copied each time it is
// a quarter longer, and the copies left behind come to several times the
// cells. Past growFrom cells, the cells the sheet holds are foreseen from
// how many were read in the bytes of its part read so far, so that they
// are copied once or twice: bounded by what the rest of the part could
// hold (a cell is at least minCellBytes of its XML), of which no more
// than the decompression budget left can be read; by the cells the
// workbook may still keep; and by the cells the text budget has room for
// (each takes CellCost and a byte of text at least, see rowDone). The
// size the archive declares for the part is only what it says: the
// limits bound what is reserved. A guess too small is made again at the
// next growth.
func (sh *sheet) grow() {
	n := int64(len(sh.cells))
	want := n + n/4 + 256
	if at := sh.s.Offset(); sh.partSize > 0 && n >= growFrom && at > 0 && at < sh.partSize {
		guess := n * sh.partSize / at
		guess += guess / 16
		rest := min(sh.partSize-at, sh.wb.pkg.Remaining())
		room := max(sh.room.Left()-sh.pending, 0) / (gofastcore.CellCost + 1)
		guess = min(guess, n+rest/minCellBytes, n+max(sh.wb.cells.Load(), 0), n+room)
		want = max(want, guess)
	}
	cells := make([]cell, n, want)
	copy(cells, sh.cells)
	sh.cells = cells
}

// Bounds on grow: the fewest cells read before the rest are foreseen,
// and the fewest bytes of XML a cell that shows something takes
// (<c><v>1</v></c>).
const (
	growFrom     = 4096
	minCellBytes = 15
)

var (
	textTrue  = "TRUE"
	textFalse = "FALSE"
)

// symbolText returns text in a cell whose font is a symbol font: each
// character is a code of the font ("ü" in Wingdings is a check mark).
func (sh *sheet) symbolText(f symbol.Font, text []byte) string {
	var missing int
	sh.symbols, missing = f.Translate(sh.symbols[:0], text)
	sh.unmapped += missing
	return string(sh.symbols)
}

// textResult appends the text of a formula's text result, the v whose
// Start token is current. The white space at its ends is the result's
// where xml:space="preserve" is in force there, as in a t ([MS-OI29500]
// 2.1.660 c): on the v, or around it (preserve says whether it is in
// force in the cell).
func textResult(s *xmlscan.Scanner, raw []byte, preserve bool) []byte {
	if s.NumAttr() != 0 {
		preserve = spacePreserved(s, preserve)
	}
	from := len(raw)
	raw = s.AppendText(raw)
	if !preserve && len(raw) > from && (isXMLSpace(raw[from]) || isXMLSpace(raw[len(raw)-1])) {
		raw = trimSpaceFrom(raw, from)
	}
	return raw
}

// known counts a cell's attributes among r, t and s: an inline string's
// cell has t, and r and s as found.
func known(hasRef, hasStyle bool) int {
	n := 1
	if hasRef {
		n++
	}
	if hasStyle {
		n++
	}
	return n
}

// value returns what a cell shows, given what it holds.
func (sh *sheet) value(typ byte, style *cellStyle, raw []byte) (string, gofastcore.Display) {
	switch typ {
	case 's':
		i, ok := atoi(bytes.TrimSpace(raw))
		if !ok {
			return "", 0
		}
		text, _ := sh.wb.strings.at(i)
		if runs := sh.wb.strings.runs(i); runs != nil {
			var missing int
			sh.symbols, missing = fontsOf(sh.symbols[:0], text, runs, style.symbol)
			sh.unmapped += missing
			text = sh.text.put(sh.symbols)
		} else if style.symbol != symbol.None && text != "" {
			text = sh.symbolText(style.symbol, []byte(text))
		}
		if text == "" || style.format.PlainText() {
			return text, 0
		}
		out, result := style.format.TextKept(sh.out[:0], text)
		sh.out = out
		return sh.text.put(out), blank(result)
	case 'i', 't', 'e', 'd':
		if typ == 'e' || typ == 'd' {
			// An error's code and a date are not text: white space
			// around them is not the cell's.
			raw = bytes.TrimSpace(raw)
		}
		var out []byte
		if typ == 'i' && fontsMatter(sh.runs, sh.wb.styles.hasSymbolFont()) {
			// A string of runs whose fonts matter: each run in its font.
			var removed, missing int
			sh.symbols, removed = cleanRuns(sh.symbols[:0], raw, sh.runs, !sh.bin)
			sh.removed += removed
			out, missing = fontsOf(sh.out[:0], string(sh.symbols), sh.runs, style.symbol)
			sh.unmapped += missing
		} else {
			var removed int
			out, removed = sh.textOf(sh.out[:0], raw)
			sh.removed += removed
			if style.symbol != symbol.None && (typ == 'i' || typ == 't') && len(out) > 0 {
				out = append(out[:0], sh.symbolText(style.symbol, out)...)
			}
		}
		var hidden gofastcore.Display
		if (typ == 'i' || typ == 't') && len(out) > 0 && !style.format.PlainText() {
			var result numfmt.Result
			raw = append(raw[:0], out...)
			out, result = style.format.TextKept(out[:0], string(raw))
			hidden = blank(result)
		}
		sh.out = out
		return sh.text.put(out), hidden
	case 'b':
		if v := bytes.TrimSpace(raw); len(v) == 1 && v[0] == '0' || string(v) == "false" {
			return textFalse, 0
		}
		return textTrue, 0
	}
	// A number.
	raw = bytes.TrimSpace(raw)
	if style.general && plainNumber(raw) {
		return sh.text.put(raw), 0
	}
	v, err := strconv.ParseFloat(string(raw), 64)
	if err != nil {
		// Not a number, whatever the cell says: its text.
		out, removed := sh.textOf(sh.out[:0], raw)
		sh.removed += removed
		sh.out = out
		return sh.text.put(out), 0
	}
	out, result := sh.numbers.Number(style.format, sh.out[:0], v, sh.wb.date1904)
	sh.isDate = result == numfmt.Date
	sh.out = out
	return sh.text.put(out), blank(result)
}

// blank is the display reason of a value that its format displays as
// nothing.
func blank(r numfmt.Result) gofastcore.Display {
	if r == numfmt.Blank {
		return gofastcore.DisplayHidden
	}
	return 0
}

// plainNumber reports whether a number is written in the file exactly as
// the General format shows it, which most are: digits, with at most a
// minus sign in front and one point inside, no more than fifteen of them,
// and no zeros that the format would drop.
func plainNumber(b []byte) bool {
	if len(b) == 0 || len(b) > 17 {
		return false
	}
	i := 0
	if b[0] == '-' {
		i = 1
	}
	start, point, digits, zeros := i, -1, 0, 0
	nonZero := false
	for ; i < len(b); i++ {
		switch c := b[i]; {
		case c >= '0' && c <= '9':
			digits++
			if c != '0' {
				nonZero = true
			} else if point >= 0 && !nonZero {
				zeros++ // a zero between the point and the first digit that counts
			}
		case c == '.' && point < 0:
			point = i
		default:
			return false
		}
	}
	switch {
	case digits == 0 || digits > 15:
		return false
	case point < 0:
		// Whole: no leading zero, and not minus zero.
		return b[start] != '0' || len(b) == 1
	case point == start || point == len(b)-1 || b[len(b)-1] == '0':
		return false // ".5", "5." and "5.50" are shown otherwise
	case b[start] == '0' && point != start+1:
		return false // "007.5"
	case !nonZero || zeros >= 9:
		return false // zero, or small enough for scientific notation
	}
	return true
}

// parseRef reads a cell reference such as "B12" or "$B$12": column and
// row, from 0.
func parseRef(b []byte) (col, row int32, ok bool) {
	i := 0
	if i < len(b) && b[i] == '$' {
		i++
	}
	c := 0
	letters := 0
	for ; i < len(b) && letters < 4; i++ {
		ch := b[i] | 0x20
		if ch < 'a' || ch > 'z' {
			break
		}
		c = c*26 + int(ch-'a') + 1
		letters++
	}
	if letters == 0 || letters > 3 {
		return 0, 0, false
	}
	if i < len(b) && b[i] == '$' {
		i++
	}
	r := 0
	digits := 0
	for ; i < len(b); i++ {
		if b[i] < '0' || b[i] > '9' || digits >= 8 {
			return 0, 0, false
		}
		r = r*10 + int(b[i]-'0')
		digits++
	}
	if digits == 0 || r < 1 || r > maxRows || c > maxCols {
		return 0, 0, false
	}
	return int32(c - 1), int32(r - 1), true
}

// parseRange reads a range such as "A1:C4", or a single cell.
func parseRange(b []byte) (rect, bool) {
	first, second, two := bytes.Cut(b, []byte(":"))
	c0, r0, ok := parseRef(first)
	if !ok {
		return rect{}, false
	}
	c1, r1 := c0, r0
	if two {
		if c1, r1, ok = parseRef(second); !ok {
			return rect{}, false
		}
	}
	return rect{min(r0, r1), min(c0, c1), max(r0, r1), max(c0, c1)}, true
}

// refName writes a cell's place as a reference: column letters and row
// number.
func refName(dst []byte, row, col int32) []byte {
	var letters [3]byte
	n := 0
	for c := col + 1; c > 0; c = (c - 1) / 26 {
		letters[n] = byte('A' + (c-1)%26)
		n++
	}
	for n > 0 {
		n--
		dst = append(dst, letters[n])
	}
	return strconv.AppendInt(dst, int64(row)+1, 10)
}

func rangeName(r rect) string {
	var buf [24]byte
	b := refName(buf[:0], r.r0, r.c0)
	b = append(b, ':')
	b = refName(b, r.r1, r.c1)
	return string(b)
}

func cellName(row, col int32) string {
	var buf [12]byte
	return string(refName(buf[:0], row, col))
}

// order puts the cells in reading order, by row and then by column, if
// the file did not, and keeps the first of two cells written for one
// place. It also puts the hidden columns in order, as runs that do not
// touch.
func (sh *sheet) order() {
	if len(sh.hiddenCols) > 1 {
		sort.Slice(sh.hiddenCols, func(i, j int) bool { return sh.hiddenCols[i].lo < sh.hiddenCols[j].lo })
		kept := sh.hiddenCols[:1]
		for _, c := range sh.hiddenCols[1:] {
			if last := &kept[len(kept)-1]; c.lo <= last.hi+1 {
				last.hi = max(last.hi, c.hi)
			} else {
				kept = append(kept, c)
			}
		}
		sh.hiddenCols = kept
	}
	if !sh.unsorted {
		return
	}
	sort.SliceStable(sh.cells, func(i, j int) bool {
		a, b := &sh.cells[i], &sh.cells[j]
		return a.row < b.row || a.row == b.row && a.col < b.col
	})
	kept := sh.cells[:0]
	for i := range sh.cells {
		if n := len(kept); n > 0 && kept[n-1].row == sh.cells[i].row && kept[n-1].col == sh.cells[i].col {
			continue
		}
		kept = append(kept, sh.cells[i])
	}
	sh.cells = kept
	sort.Slice(sh.hiddenRows, func(i, j int) bool { return sh.hiddenRows[i] < sh.hiddenRows[j] })
	rows := sh.hiddenRows[:0]
	for i, r := range sh.hiddenRows {
		if i == 0 || r != sh.hiddenRows[i-1] {
			rows = append(rows, r)
		}
	}
	sh.hiddenRows = rows
}

// count notes n pieces of content of a kind that is not read.
func (sh *sheet) count(kind string, n int) {
	if n <= 0 {
		return
	}
	if sh.unread == nil {
		sh.unread = map[string]int{}
	}
	sh.unread[kind] += n
}
