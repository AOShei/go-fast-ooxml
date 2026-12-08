package sml

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// A form control of a sheet (a check box, an option button, a list box, a
// combo box) is drawn by a stand-in shape, whose text is its label and is
// read with the drawing. What the control holds beside its label is in
// its properties (xl/ctrlProps/ctrlPropN.xml, formControlPr): whether a
// check box or option button is ticked, and the range of cells a list or
// combo box offers its entries from. They are given as go-fast-odf gives
// a form control's: a ticked one as a block "checked" at the control's
// cell, with its name in Attrs["field"] and its kind in Attrs["control"];
// a list's entries as a choices note there, one to a line.

// control is a form control the sheet names (controls/control).
type control struct {
	name     string
	props    string // its ctrlProp part
	row, col int32  // the cell it is anchored at
}

// maxControls bounds the controls read of one sheet.
const maxControls = warn.MaxControls

// readControls reads the sheet's controls element, whose Start is
// current. A control given in two forms (mc:AlternateContent) is read
// once, by its shape's id.
func (sh *sheet) readControls(s *xmlscan.Scanner) {
	if sh.controlSeen == nil {
		sh.controlSeen = map[string]bool{}
	}
	seen := sh.controlSeen
	var cur *control
	depth, from := s.Depth(), 0
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Sheet, "control"):
			cur = nil
			id, _ := s.Attr(xmlscan.NoSpace, "shapeId")
			if seen[string(id)] {
				continue
			}
			seen[string(id)] = true
			target, ok := sh.target(ns.RelCtrlProp)
			if !ok {
				continue
			}
			if len(sh.controls) >= maxControls {
				sh.lost.Add(warn.CapControls, 1)
				continue
			}
			name, _ := s.Attr(xmlscan.NoSpace, "name")
			sh.controls = append(sh.controls, control{name: sh.lost.Name(string(name)), props: target})
			cur = &sh.controls[len(sh.controls)-1]
		case cur != nil && s.Is(ns.Sheet, "from"):
			from = s.Depth()
		case cur != nil && from > 0 && s.Depth() == from+1 && s.Is(ns.SheetDraw, "col"):
			if n, ok := atoi(s.AppendText(nil)); ok {
				cur.col = int32(min(n, maxCols-1))
			}
		case cur != nil && from > 0 && s.Depth() == from+1 && s.Is(ns.SheetDraw, "row"):
			if n, ok := atoi(s.AppendText(nil)); ok {
				cur.row = int32(min(n, maxRows-1))
			}
		case s.Is(ns.Sheet, "to"):
			from = 0
		}
	}
}

// alternateControls reads mc:AlternateContent at the top of a sheet,
// whose Start is current: the controls element in any of its forms.
func (sh *sheet) alternateControls(s *xmlscan.Scanner) {
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() == xmlscan.Start && s.Is(ns.Sheet, "controls") {
			sh.readControls(s)
		}
	}
}

// controlBlocks returns the blocks of the sheet's controls: the state of a
// ticked check box or option button, the entries of a list or combo box
// whose range is on this sheet. The sheet's cells are read and in order.
func (sh *sheet) controlBlocks() []placed {
	var out []placed
	for _, c := range sh.controls {
		var kind, checked, rng string
		sh.load(c.props, func(s *xmlscan.Scanner) {
			for s.Next() != xmlscan.EOF {
				if s.Kind() == xmlscan.Start && s.Depth() == 1 {
					v, _ := s.Attr(xmlscan.NoSpace, "objectType")
					kind = string(v)
					v, _ = s.Attr(xmlscan.NoSpace, "checked")
					checked = string(v)
					v, _ = s.Attr(xmlscan.NoSpace, "fmlaRange")
					rng = string(v)
					return
				}
			}
		})
		var b gofastcore.Block
		switch {
		case (kind == "CheckBox" || kind == "Radio") && (checked == "Checked" || checked == "Mixed"):
			text := "checked"
			if checked == "Mixed" {
				text = "mixed"
			}
			control := "checkbox"
			if kind == "Radio" {
				control = "radio"
			}
			b = gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Attrs: map[string]string{"control": control}}
		case (kind == "List" || kind == "Drop") && rng != "":
			entries := sh.entries(rng)
			if len(entries) == 0 {
				continue
			}
			b = gofastcore.Block{Kind: gofastcore.KindNote, Text: strings.Join(entries, "\n"),
				Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteChoices}}
		default:
			continue
		}
		if c.name != "" {
			b.Attrs[gofastcore.AttrField] = c.name
		}
		if !sh.room.Take(gofastcore.BlockCost + len(b.Text)) {
			if sh.cut == "" {
				sh.cut = gofastcore.TextLimitMessage("")
			}
			break
		}
		b.Loc.Range = cellName(c.row, c.col)
		out = append(out, placed{row: c.row, col: c.col, block: b})
	}
	return out
}

// entries returns what the cells of a list's range show, row by row, a
// cell with nothing left out: a range on this sheet ("$H$1:$H$15", or
// with this sheet's name). A range on another sheet is not followed.
func (sh *sheet) entries(ref string) []string {
	if i := strings.LastIndexByte(ref, '!'); i >= 0 {
		if !strings.EqualFold(strings.Trim(ref[:i], "'"), sh.part.Name) {
			return nil
		}
		ref = ref[i+1:]
	}
	r, ok := parseRange([]byte(strings.ReplaceAll(ref, "$", "")))
	if !ok {
		return nil
	}
	var out []string
	for i := range sh.cells {
		c := &sh.cells[i]
		if c.row < r.r0 || c.row > r.r1 || c.col < r.c0 || c.col > r.c1 || c.text == "" {
			continue
		}
		if len(out) >= warn.MaxChoices {
			sh.lost.Add(warn.CapChoices, 1)
			continue
		}
		out = append(out, clean.Label(c.text))
	}
	return out
}
