package vsd

import (
	"strconv"
	"sync/atomic"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// A Visio drawing describes every shape by a sheet of cells, as a
// spreadsheet would: single cells (PinX, Width, HideText), and sections of
// rows of cells (the Character section's rows hold the formats of the
// text's runs, the Property section's rows the shape's data). A shape that
// is an instance of a master says only what differs from the master's
// shape; every cell, row and text it does not set, it takes from there.
// The value of each cell is stored as Visio last worked it out (V), so
// nothing has to be calculated.

// cellID names the single cells that are read.
type cellID uint8

const (
	cPinX cellID = iota
	cPinY
	cWidth
	cHeight
	cLocPinX
	cLocPinY
	cAngle
	cFlipX
	cFlipY
	cBeginX
	cBeginY
	cEndX
	cEndY
	cHideText
	cLayerMember
	cPageWidth
	cPageHeight
	numCells
)

var cellIDs = map[string]cellID{
	"PinX": cPinX, "PinY": cPinY, "Width": cWidth, "Height": cHeight,
	"LocPinX": cLocPinX, "LocPinY": cLocPinY, "Angle": cAngle,
	"FlipX": cFlipX, "FlipY": cFlipY,
	"BeginX": cBeginX, "BeginY": cBeginY, "EndX": cEndX, "EndY": cEndY,
	"HideText": cHideText, "LayerMember": cLayerMember,
	"PageWidth": cPageWidth, "PageHeight": cPageHeight,
}

// cells holds the single cells a sheet sets.
type cells struct {
	v   [numCells]string
	set uint32
}

func (c *cells) put(id cellID, v string) {
	c.v[id] = v
	c.set |= 1 << id
}

func (c *cells) get(id cellID) (string, bool) {
	return c.v[id], c.set&(1<<id) != 0
}

// secID names the sections that are read.
type secID uint8

const (
	sChar      secID = iota // Character: the formats of the text's runs, by IX
	sPara                   // Paragraph: the formats of its paragraphs, by IX
	sField                  // Field: the values of its fields, by IX
	sProperty               // Property: the shape's data, by name
	sHyperlink              // Hyperlink: its links, by name
	sLayer                  // Layer, of a page: its layers, by IX
	numSections
)

var secIDs = map[string]secID{
	"Character": sChar, "Paragraph": sPara, "Field": sField,
	"Property": sProperty, "Hyperlink": sHyperlink, "Layer": sLayer,
}

// kept lists the cells of each section that are read; the others are
// passed over.
var kept = [numSections]map[string]bool{
	sChar:      {"Style": true, "Pos": true, "Strikethru": true, "DoubleUnderline": true, "ColorTrans": true},
	sPara:      {"Bullet": true, "BulletStr": true},
	sField:     {"Value": true},
	sProperty:  {"Label": true, "Value": true, "Invisible": true},
	sHyperlink: {"Address": true, "SubAddress": true, "Default": true},
	sLayer:     {"Visible": true, "Name": true},
}

// noFormula is the formula Visio saves for a cell that holds nothing.
const noFormula = "No Formula"

// row is a row of a section. A row of a section indexed by number has
// ix; one of a section indexed by name has name.
type row struct {
	name  string
	ix    int32 // -1 if the row has no IX
	del   bool  // Del: the row is taken away from what the master gives
	cells map[string]string
}

func (r *row) cell(name string) (string, bool) {
	v, ok := r.cells[name]
	return v, ok
}

// section is a section of a sheet.
type section struct {
	del  bool // Del: the whole section is taken away
	rows []row
}

// byIX returns the row with the given index, or nil.
func (s *section) byIX(ix int32) *row {
	if s == nil {
		return nil
	}
	for i := range s.rows {
		if s.rows[i].ix == ix {
			return &s.rows[i]
		}
	}
	return nil
}

// tokKind is a kind of piece of a shape's text.
type tokKind uint8

const (
	tText  tokKind = iota // characters
	tChar                 // cp: the runs from here take the format of a Character row
	tPara                 // pp: the paragraphs from here take the format of a Paragraph row
	tField                // fld: a field, whose value is that of a Field row
)

// tok is a piece of a shape's text.
type tok struct {
	kind tokKind
	ix   int32
	text string // the characters; for a field, what the text holds of it
}

// shape is a shape sheet: a shape on a page or a master, or a style.
type shape struct {
	id          int64
	master      int64 // Master: the master the shape is an instance of; -1 if none
	masterShape int64 // MasterShape: the shape of that master it takes after; -1 if none
	textStyle   int64 // TextStyle: the style its text takes after; -1 if not said
	typ         string
	name        string
	del         bool // Del: a shape of the master the instance does not have

	// A shape in groups nested more than maxDepth deep is read without
	// recursion (reader.flat): it and the shapes it holds, at any depth,
	// are children of the group maxDepth deep, it first and they after it.
	// flat says it is one of those; holds is how many of the children
	// after it it holds; ctx is the master it takes after, that of the
	// nearest group around it that is an instance of a master, when that
	// group is read flat too, and -1 when none is: then it takes after
	// the master of the group maxDepth deep, as a child of it does.
	flat  bool
	holds int32
	ctx   int64

	cells    cells
	sections [numSections]*section
	text     []tok
	hasText  bool // the sheet has a Text element, so does not take the master's

	foreign, foreignType string // ForeignData: its relationship and kind (a picture, an object)

	children []*shape
}

func newShape() *shape { return &shape{id: -1, master: -1, masterShape: -1, textStyle: -1, ctx: -1} }

// Bounds of what a sheet may hold. They bound the work and memory a
// hostile file can ask for; drawings of any ordinary size are far below.
const (
	maxShapes    = warn.MaxShapes     // shapes of a page or master, groups and all
	maxDepth     = warn.MaxShapeDepth // groups in groups
	maxRows      = warn.MaxShapeRows  // rows of a section of one sheet
	maxTokens    = warn.MaxShapeText  // pieces of one shape's text
	maxBackPages = warn.MaxBackPages  // background pages behind a page, in turn
	maxStyleHops = 16                 // styles a style may take after in turn
)

// reader reads shape sheets from a scanner.
type reader struct {
	s     *xmlscan.Scanner
	count int // shapes read so far from the part
	lost  *warn.Lost
	over  bool // a bound left shapes or rows out
	// each, if set, is given each shape of the top level as soon as it
	// is read, in place of shapes returning them all.
	each func(*shape)
	// hold, if set, bounds the shapes held while they are read by the
	// limit on text; cut says it left shapes out.
	hold  *hold
	cut   bool
	bytes int64 // what the sheets read take besides BlockCost, not yet counted in hold (heldCost)
}

// hold counts what the shapes held take, each as if it were a block of its
// text and a table of its rows (gofastcore.BlockCost and CellCost, and
// their bytes), and stops the reading of more once that is past the limit
// on text (Limits.MaxTextBytes). A page holds the shapes of a group, a
// master all its shapes, read whole before they are shown; the limit, not
// the fixed bound on shapes, is what bounds them. The whole limit is
// compared, not what is left of it, so that where shapes are left out
// does not depend on the order pages are read in.
type hold struct {
	limit int64
	held  atomic.Int64
}

// full reports whether the shapes held take more than the limit.
func (h *hold) full() bool { return h.held.Load() > h.limit }

// heldCost is what a shape read takes (hold), without the shapes it
// holds, which count for themselves. The reader counts the same as it
// reads (reader.bytes).
func heldCost(sh *shape) int64 {
	n := int64(gofastcore.BlockCost)
	for _, t := range sh.text {
		n += int64(len(t.text))
	}
	for _, sec := range sh.sections {
		if sec == nil {
			continue
		}
		for _, rw := range sec.rows {
			n += int64(gofastcore.CellCost + len(rw.name))
			for k, v := range rw.cells {
				n += int64(gofastcore.CellCost + len(k) + len(v))
			}
		}
	}
	return n
}

// shapes reads a Shapes element, whose Start token is current, and
// returns its shapes. The Shapes element of a group maxDepth deep is read
// without recursion (flat).
func (r *reader) shapes(depth int) []*shape {
	if depth >= maxDepth {
		return r.flat()
	}
	s := r.s
	var out []*shape
	d := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= d {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if !s.Is(ns.Visio, "Shape") {
			s.Skip()
			continue
		}
		if !r.room() {
			s.Skip()
			continue
		}
		r.count++
		sh := r.head()
		r.body(sh, depth)
		r.held()
		if depth == 0 && r.each != nil {
			r.each(sh)
		} else {
			out = append(out, sh)
		}
	}
	return out
}

// room reports whether a Shape element, whose Start token is current, is
// read: whether the bound on shapes and the limit on text leave room for
// it. If not, it says so; the caller passes over the element.
func (r *reader) room() bool {
	if r.count >= maxShapes {
		r.over = true
		r.lost.Add(warn.CapShapes, 1)
		return false
	}
	if r.hold != nil && r.hold.full() {
		r.cut = true
		return false
	}
	return true
}

// held counts what the shape just read takes in hold.
func (r *reader) held() {
	if r.hold != nil {
		r.hold.held.Add(gofastcore.BlockCost + r.bytes)
	}
	r.bytes = 0
}

// flat reads the Shapes element of a group maxDepth deep, whose Start
// token is current, to its end without recursion, and returns every shape
// in it, at any depth, in the order of the part: each shape before the
// shapes it holds. Each shape is read as shapes reads it; what a group in
// it holds is counted in its holds, and the master it is in an instance
// of kept in its ctx, so that a shape of an instance takes after the
// shape of the right master however deep it is. The shapes open are kept
// on a stack, each by its index in what is returned, four bytes for each
// group open; the shapes the bound on them (maxShapes) lets in are all
// that grows with the depth. The shapes in groups nested in it are
// counted (CapShapeDepth).
func (r *reader) flat() []*shape {
	s := r.s
	var out []*shape
	var open []int32 // the shapes open, by index in out; the Shape element of open[i] is at depth d+1+2i
	var deep int64
	d := s.Depth()
	// enter reads the shape open[n-1] from the token after the current
	// one, at the depth of its element: to a Shapes element in it, whose
	// shapes are read next, or to its end, where it is shut.
	enter := func(n int) {
		at := open[n-1]
		if r.members(out[at], d+2*n-1) {
			return
		}
		out[at].holds = int32(len(out)) - 1 - at
		r.held()
		open = open[:n-1]
	}
	// The tokens read here are in a Shapes element: the one read, or one
	// of the shape open last.
	for {
		k := s.Next()
		if k == xmlscan.EOF {
			break
		}
		n := len(open)
		if k == xmlscan.End {
			if n == 0 {
				break // the end of the Shapes element read
			}
			enter(n) // the end of a Shapes element of the shape open last
			continue
		}
		if k != xmlscan.Start {
			continue
		}
		if !s.Is(ns.Visio, "Shape") || !r.room() {
			s.Skip()
			continue
		}
		ctx := int64(-1)
		if n > 0 {
			top := out[open[n-1]]
			ctx = top.ctx
			if top.master >= 0 {
				ctx = top.master
			}
			deep++
		}
		r.count++
		sh := r.head()
		sh.flat, sh.ctx = true, ctx
		open = append(grow(open), int32(len(out)))
		out = append(grow(out), sh)
		enter(n + 1)
	}
	for n := len(open); n > 0; n-- { // the part ends inside them
		at := open[n-1]
		out[at].holds = int32(len(out)) - 1 - at
		r.held()
	}
	r.lost.Add(warn.CapShapeDepth, deep)
	return out
}

// grow makes room in s for one more element, doubling it when it is full,
// so that what a long list takes as it grows is at most twice its size
// (append grows large slices by a quarter, and takes five times theirs).
func grow[T any](s []T) []T {
	if len(s) < cap(s) {
		return s
	}
	n := make([]T, len(s), max(16, 2*cap(s)))
	copy(n, s)
	return n
}

// head reads the attributes of a Shape element, whose Start token is
// current, into a new shape.
func (r *reader) head() *shape {
	s := r.s
	sh := newShape()
	sh.id = intAttr(s, "ID", -1)
	sh.master = intAttr(s, "Master", -1)
	sh.masterShape = intAttr(s, "MasterShape", -1)
	sh.textStyle = intAttr(s, "TextStyle", -1)
	if v, ok := s.Attr(xmlscan.NoSpace, "Type"); ok {
		sh.typ = string(v)
	}
	if v, ok := s.Attr(xmlscan.NoSpace, "Name"); ok && len(v) > 0 {
		sh.name = string(v)
	} else if v, ok := s.Attr(xmlscan.NoSpace, "NameU"); ok {
		sh.name = string(v)
	}
	if v, ok := s.Attr(xmlscan.NoSpace, "Del"); ok {
		sh.del = isTrue(v)
	}
	return sh
}

// body reads the content of a sheet element (Shape, StyleSheet,
// PageSheet) whose Start token is current: its cells, sections, text,
// foreign data and the shapes of a group.
func (r *reader) body(sh *shape, depth int) {
	d := r.s.Depth()
	for r.members(sh, d) {
		if list := r.shapes(depth + 1); sh.children == nil {
			sh.children = list
		} else {
			sh.children = append(sh.children, list...)
		}
	}
}

// members reads the content of a sheet element at depth d into sh, from
// the token after the current one: its cells, sections, text and foreign
// data, to the element's end, where it returns false, or to a Shapes
// element in it, the shapes of a group, whose Start token it leaves
// current and returns true. Read on from the end of that Shapes element,
// it reads the rest.
func (r *reader) members(sh *shape, d int) bool {
	s := r.s
	for s.Next() != xmlscan.EOF && s.Depth() >= d {
		if s.Kind() != xmlscan.Start || s.Depth() != d+1 || s.Space() != ns.Visio {
			if s.Kind() == xmlscan.Start {
				s.Skip()
			}
			continue
		}
		switch string(s.Local()) {
		case "Cell":
			n, _ := s.Attr(xmlscan.NoSpace, "N")
			if id, ok := cellIDs[string(n)]; ok {
				v, _ := s.Attr(xmlscan.NoSpace, "V")
				sh.cells.put(id, string(v))
			}
			s.Skip()
		case "Section":
			n, _ := s.Attr(xmlscan.NoSpace, "N")
			id, ok := secIDs[string(n)]
			if !ok {
				s.Skip()
				continue
			}
			sec := sh.sections[id]
			if sec == nil {
				sec = &section{}
				sh.sections[id] = sec
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "Del"); ok && isTrue(v) {
				sec.del = true
			}
			r.section(sec, id)
		case "Text":
			sh.hasText = true
			r.text(sh)
		case "ForeignData":
			if v, ok := s.Attr(xmlscan.NoSpace, "ForeignType"); ok {
				sh.foreignType = string(v)
			}
			fd := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= fd {
				if s.Kind() == xmlscan.Start && s.Is(ns.Visio, "Rel") {
					if id, ok := s.Attr(ns.Rel, "id"); ok && sh.foreign == "" {
						sh.foreign = string(id)
					}
				}
			}
		case "Shapes":
			return true
		default:
			s.Skip()
		}
	}
	return false
}

// section reads the rows of a Section element whose Start token is
// current.
func (r *reader) section(sec *section, id secID) {
	s := r.s
	d := s.Depth()
	want := kept[id]
	for s.Next() != xmlscan.EOF && s.Depth() >= d {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if !s.Is(ns.Visio, "Row") || s.Depth() != d+1 {
			s.Skip()
			continue
		}
		if len(sec.rows) >= maxRows {
			r.over = true
			r.lost.Add(warn.CapShapeRows, 1)
			s.Skip()
			continue
		}
		rw := row{ix: int32(intAttr(s, "IX", -1))}
		if v, ok := s.Attr(xmlscan.NoSpace, "N"); ok {
			rw.name = string(v)
		}
		if v, ok := s.Attr(xmlscan.NoSpace, "Del"); ok {
			rw.del = isTrue(v)
		}
		rd := s.Depth()
		for s.Next() != xmlscan.EOF && s.Depth() >= rd {
			if s.Kind() != xmlscan.Start {
				continue
			}
			if s.Is(ns.Visio, "Cell") {
				n, _ := s.Attr(xmlscan.NoSpace, "N")
				if want[string(n)] {
					v, _ := s.Attr(xmlscan.NoSpace, "V")
					if id == sProperty && string(n) == "Value" {
						// A shape data item with no value: Visio saves
						// "No Formula" as its formula, and a zero as the
						// value.
						if f, _ := s.Attr(xmlscan.NoSpace, "F"); string(f) == noFormula {
							v = nil
						}
					}
					if rw.cells == nil {
						rw.cells = map[string]string{}
					}
					rw.cells[string(n)] = string(v)
					r.bytes += int64(gofastcore.CellCost + len(n) + len(v))
				}
			}
			s.Skip()
		}
		sec.rows = append(sec.rows, rw)
		r.bytes += int64(gofastcore.CellCost + len(rw.name))
	}
}

// text reads a Text element whose Start token is current.
func (r *reader) text(sh *shape) {
	s := r.s
	d := s.Depth()
	add := func(t tok) {
		if len(sh.text) < maxTokens {
			sh.text = append(sh.text, t)
			r.bytes += int64(len(t.text))
		} else {
			r.over = true
			r.lost.Add(warn.CapShapeText, 1)
		}
	}
	for s.Next() != xmlscan.EOF && s.Depth() >= d {
		switch s.Kind() {
		case xmlscan.Text:
			if s.Depth() == d {
				add(tok{kind: tText, text: string(s.Text())})
			}
		case xmlscan.Start:
			if s.Space() != ns.Visio || s.Depth() != d+1 {
				s.Skip()
				continue
			}
			ix := int32(intAttr(s, "IX", 0))
			switch string(s.Local()) {
			case "cp":
				add(tok{kind: tChar, ix: ix})
				s.Skip()
			case "pp":
				add(tok{kind: tPara, ix: ix})
				s.Skip()
			case "fld":
				var held []byte
				fd := s.Depth()
				for s.Next() != xmlscan.EOF && s.Depth() >= fd {
					if s.Kind() == xmlscan.Text {
						held = append(held, s.Text()...)
					}
				}
				add(tok{kind: tField, ix: ix, text: string(held)})
			default:
				s.Skip()
			}
		}
	}
}

// intAttr returns the value of an attribute that holds a whole number,
// or def if it does not.
func intAttr(s *xmlscan.Scanner, name string, def int64) int64 {
	v, ok := s.Attr(xmlscan.NoSpace, name)
	if !ok || len(v) == 0 || len(v) > 15 {
		return def
	}
	n, err := strconv.ParseInt(string(v), 10, 64)
	if err != nil {
		return def
	}
	return n
}

func isTrue(v []byte) bool { return string(v) == "1" || string(v) == "true" }
