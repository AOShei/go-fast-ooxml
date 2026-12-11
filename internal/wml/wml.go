// Package wml reads WordprocessingML, the format of Word documents, into
// the blocks of the shared document model.
package wml

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/numbering"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/dml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/media"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/outside"
	"github.com/go-fast-docs/go-fast-ooxml/internal/stored"
	"github.com/go-fast-docs/go-fast-ooxml/internal/theme"
	"github.com/go-fast-docs/go-fast-ooxml/internal/unit"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// Warning codes raised by this package beyond the shared ones in
// gofastcore. Each states a fact.
const (
	// WarnTableFlattened: a table whose declared grid is far larger than
	// the cells it holds was written as lines of text, cells separated by
	// tabs, instead of as a table.
	WarnTableFlattened = warn.TableFlattened
)

// scanOptions give elements nested deeper than the scanner's bound as
// tokens with their names, their end tags counted and not matched to their
// start tags, counted in the warning of what the scanners' bounds cut
// (xmlscan's DeepNames): the reader reads them as any other, and the text
// in them with them.
var scanOptions = &xmlscan.Options{Spaces: ns.Spaces, DeepNames: true}

// note is a footnote, endnote or comment read ahead of the body.
type note struct {
	text   string
	spans  []gofastcore.Span
	hidden gofastcore.Display
	author string
	date   string
	rest   []gofastcore.Block  // pictures and notes inside it, given after it
	loc    gofastcore.Location // its element's bytes in its part
}

// furnitureRef is a header or footer part, as a section names it or, with
// named false, as the document's relationships list it.
type furnitureRef struct {
	name   string
	header bool
	// named says a section names it. shown says some section displays it:
	// it is the section's ordinary header, or its first-page header and
	// the section has a different first page. even marks an even-page
	// header, which is shown only if the document has different odd and
	// even pages.
	named, shown, even bool
}

// reader holds what is shared while one Word document is read.
type reader struct {
	ctx  context.Context
	pkg  *opc.Package
	main string // the main part
	opts *gofastcore.Options
	doc  *gofastcore.Document
	part *gofastcore.Part
	lost warn.Lost // what the fixed bounds left out of the document
	// Parts that could not be read to their end, and charts and diagrams
	// named by a relationship the part does not have: each said once,
	// however often it is met.
	damaged, missing warn.Names
	damagedList      []string // the damaged parts, each once, in order

	styles    *styles
	numbering *numbering.Lists
	num       numbering.Counter
	footnotes map[int]note
	endnotes  map[int]note
	comments  map[int]note

	// How footnotes [0] and endnotes [1] are numbered: as the settings
	// say, then as each section says, in order. A note's number is known
	// only when its section has ended, because a section's properties
	// come after its text; noteMarks holds what is needed until then.
	noteProps [2]notePr
	sections  [][2]notePr
	noteMarks []noteMark
	usedNotes map[string]bool // notes already emitted: each appears once
	// The body's pages as Word last laid it out (Location.Page): the page
	// being read, how many of Word's marks of where it broke pages
	// (w:lastRenderedPageBreak) were met, and whether an explicit page
	// break has just begun a page with no text since, which Word's mark
	// that follows it does not begin again.
	page, rendered int
	explicitPage   bool
	furniture      []furnitureRef // headers and footers named by sections, in order
	firstPage      [2]int         // the latest first-page footer and header named: index in furniture, plus one
	evenAndOdd     bool           // the document has different odd and even pages
	drawn          dml.Palette    // resolves the colours of drawings
	seenFurniture  map[string]bool
	images         map[string]*gofastcore.Image // by part name, to share one read
	delivered      map[string]bool              // image data already given once
	children       map[string]bool              // embedded parts already handed on

	inserted, deleted int  // tracked changes seen
	removed           int  // control characters removed
	unmapped          int  // symbol-font characters with no known Unicode equivalent
	flattened         int  // tables written as text
	clamped           int  // headings deeper than six levels
	sawImage          bool // the body has a picture, whether or not pictures are extracted
	external          int
	active            int                    // DDE fields, which ask another program for data
	actions           int                    // actions of drawings that start a program, open a file or run a macro
	formMacros        int                    // macros form fields run on entry or exit
	buttons           int                    // MACROBUTTON fields, which run a macro when clicked
	scripts           int                    // HYPERLINK fields whose address runs a script
	prints            int                    // PRINT fields, which send code to the printer
	budget            bool                   // the decompression budget ran out
	text              *gofastcore.TextBudget // what the document may still hold of text
	charts            []opc.Rel              // what the charts read embed: their workbooks
	textCut           bool                   // the text budget ran out
	unread            map[string]int         // content of kinds that are not read
}

// Extract reads the Word document whose main part is named main into doc:
// it appends one body part, and puts the warnings about the document and
// the files it embeds on doc. It returns what the document holds of
// kinds that are not read, by kind, for input.unread_content, and its
// DDE fields (active), MACROBUTTON fields (buttons), HYPERLINK fields
// whose address runs a script (scripts) and PRINT fields (prints), for
// input.active_content.
//
// It does not return an error for a damaged or over-budget document: what
// could be read is in the part, and warnings say what could not.
func Extract(ctx context.Context, pkg *opc.Package, main string, opts *gofastcore.Options, doc *gofastcore.Document) (unread map[string]int, active Active, damaged []string) {
	return extract(ctx, pkg, main, opts, doc, 0)
}

// extract is Extract, with the page count the document's extended
// properties give (0 for none), which the pages of Word's last layout must
// agree with to be given (Location.Page).
func extract(ctx context.Context, pkg *opc.Package, main string, opts *gofastcore.Options, doc *gofastcore.Document, pages int) (unread map[string]int, active Active, damaged []string) {
	r := &reader{drawn: dml.Palette{Map: dml.DefaultMap},
		ctx: ctx, pkg: pkg, main: main, opts: opts, doc: doc, text: gofastcore.TextBudgetFrom(ctx),
		part:          &gofastcore.Part{Kind: gofastcore.PartBody, Number: 1, Path: partPath(pkg, main)},
		seenFurniture: map[string]bool{},
		usedNotes:     map[string]bool{},
		page:          1,
		images:        map[string]*gofastcore.Image{},
		delivered:     map[string]bool{},
		children:      map[string]bool{},
	}
	rels, err := pkg.Rels(main)
	r.noteErr(opc.RelsName(main), err)
	byID := make(map[string]opc.Rel, len(rels))
	stylesPart := ""
	// The theme first: styles name its colours.
	for _, rel := range rels {
		if !rel.External && ns.IsRel(rel.Type, ns.RelTheme) {
			r.load(rel.Target, func(s *xmlscan.Scanner) { r.drawn.Theme = theme.Read(s) })
		}
	}
	for _, rel := range rels {
		byID[rel.ID] = rel
		switch {
		case rel.External:
			// Counted with the places of the body (outside.Places).
		case ns.IsRel(rel.Type, ns.RelStyles):
			stylesPart = rel.Target
		case ns.IsRel(rel.Type, ns.RelNumbering):
			r.load(rel.Target, func(s *xmlscan.Scanner) {
				var cut int
				r.numbering, cut = readNumbering(s)
				r.lost.Add(warn.CapListLabel, int64(cut))
			})
		}
	}
	if stylesPart != "" {
		r.load(stylesPart, func(s *xmlscan.Scanner) { r.styles = readStyles(s) })
	}
	// Notes are read after styles and numbering, which their paragraphs use.
	for _, rel := range rels {
		switch {
		case rel.External:
		case ns.IsRel(rel.Type, ns.RelFootnotes):
			r.footnotes = r.readNotes(rel.Target, "footnote")
		case ns.IsRel(rel.Type, ns.RelEndnotes):
			r.endnotes = r.readNotes(rel.Target, "endnote")
		case ns.IsRel(rel.Type, ns.RelComments):
			r.comments = r.readNotes(rel.Target, "comment")
		case ns.IsRel(rel.Type, ns.RelSettings):
			r.load(rel.Target, func(s *xmlscan.Scanner) {
				for s.Next() != xmlscan.EOF {
					if s.Kind() == xmlscan.Start && s.Depth() == 2 {
						switch {
						case s.Is(ns.Word, "evenAndOddHeaders"):
							r.evenAndOdd = onOff(s)
						case s.Is(ns.Word, "footnotePr"):
							r.noteProps[0] = readNotePr(s)
							continue
						case s.Is(ns.Word, "endnotePr"):
							r.noteProps[1] = readNotePr(s)
							continue
						}
						s.Skip()
					}
				}
			})
			// A template attached by address is the usual remote
			// reference, a mail merge's data source another: each is a
			// reference of the document itself, counted once.
			settings, err := pkg.Rels(rel.Target)
			r.noteErr(opc.RelsName(rel.Target), err)
			r.external += outside.Rels(settings)
		}
	}

	p := r.newParser(main, byID)
	p.body = true
	var body []gofastcore.Block
	if c, err := pkg.ScanPart(main, &p.s, bodyOptions, opc.Spare(r.opts.Workers)); err != nil {
		r.noteErr(main, err)
		r.part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, "the main part could not be opened")
	} else {
		var list blockList
		p.document(&list)
		for pkg.Again(c) {
			p.document(&list)
		}
		body = list.blocks()
		c.Close()
		if err := p.s.Err(); err != nil {
			r.bodyErr(err)
		}
		if r.rendered == 0 || r.page != pages {
			// Word's last layout is not recorded, or not wholly: its marks
			// of where it broke pages give a page count other than the
			// one it stored (it writes no mark where a page breaks
			// between the rows of a table, for one). No page is known,
			// the first's included.
			for i := range body {
				body[i].Loc.Page = 0
				if t := body[i].Table; t != nil {
					for j := range t.RowLocs {
						t.RowLocs[j].Page = 0
					}
				}
			}
		}
	}
	r.external += p.places.Total(byID)

	// A header or footer part that no section names is in the file and
	// used by nothing. It is read all the same, with no reason: nothing in
	// the file switches it off.
	for _, rel := range rels {
		header := ns.IsRel(rel.Type, ns.RelHeader)
		if rel.External || !header && !ns.IsRel(rel.Type, ns.RelFooter) {
			continue
		}
		r.furniture = append(r.furniture, furnitureRef{name: rel.Target, header: header})
	}
	// A part is switched off if sections name it and none shows it: a
	// first-page one where no section has a different first page, an
	// even-page one where the document does not have different odd and
	// even pages.
	named, shown := map[string]bool{}, map[string]bool{}
	for _, f := range r.furniture {
		if f.named {
			named[f.name] = true
		}
		if f.shown && (!f.even || r.evenAndOdd) {
			shown[f.name] = true
		}
	}
	off := func(name string) bool { return named[name] && !shown[name] }
	// Running headers go first and footers last, each distinct one once:
	// a part read once, and a header or footer whose text is that of one
	// given and shown not again, as go-fast-msbin and go-fast-odf give
	// them (each section of a document may have parts of its own that say
	// the same).
	given := map[string]bool{} // the texts given, by kind, and whether shown
	once := func(blocks []gofastcore.Block, kind gofastcore.Kind) []gofastcore.Block {
		var key strings.Builder
		key.WriteString(kind.String())
		hidden := len(blocks) > 0
		for i := range blocks {
			key.WriteByte(0)
			key.WriteString(blocks[i].Text)
			hidden = hidden && blocks[i].Display&gofastcore.DisplayHidden != 0
		}
		k := key.String()
		switch {
		case len(blocks) == 0:
		case given[k+"\x00shown"]:
			return nil // the same text, shown already
		case hidden && given[k+"\x00hidden"]:
			return nil
		case hidden:
			given[k+"\x00hidden"] = true
		default:
			given[k+"\x00shown"] = true
		}
		return blocks
	}
	for _, f := range r.furniture {
		if f.header {
			r.part.Blocks = append(r.part.Blocks, once(r.readFurniture(f.name, gofastcore.KindHeader, off(f.name)), gofastcore.KindHeader)...)
		}
	}
	if len(r.part.Blocks) == 0 {
		r.part.Blocks = body // nothing before it: no copy
	} else {
		r.part.Blocks = append(r.part.Blocks, body...)
	}
	for _, f := range r.furniture {
		if !f.header {
			r.part.Blocks = append(r.part.Blocks, once(r.readFurniture(f.name, gofastcore.KindFooter, off(f.name)), gofastcore.KindFooter)...)
		}
	}
	// The workbooks the charts embed are files the document embeds.
	r.embedded(append(rels[:len(rels):len(rels)], r.charts...))
	r.finish()
	return r.unread, Active{DDE: r.active, Actions: r.actions, FormMacros: r.formMacros, MacroButtons: r.buttons, ScriptLinks: r.scripts, PrintFields: r.prints}, r.damagedList
}

// Active counts a Word document's active content by kind: DDE fields,
// actions of its drawings that start a program, open a file or run a
// macro, the macros its form fields run, MACROBUTTON fields, HYPERLINK
// fields whose address runs a script, and PRINT fields.
type Active struct{ DDE, Actions, FormMacros, MacroButtons, ScriptLinks, PrintFields int }

// count notes n pieces of content of a kind that is not read.
func (r *reader) count(kind string, n int) {
	if n <= 0 {
		return
	}
	if r.unread == nil {
		r.unread = map[string]int{}
	}
	r.unread[kind] += n
}

// load reads a supporting part. Damage to it is reported and what was read
// before the damage is used.
func (r *reader) load(name string, read func(*xmlscan.Scanner)) {
	if r.budget || !r.pkg.Has(name) {
		return
	}
	var s xmlscan.Scanner
	c, err := r.pkg.Scan(name, &s, scanOptions)
	if err != nil {
		r.noteErr(name, err)
		return
	}
	read(&s)
	for r.pkg.Again(c) {
		read(&s)
	}
	c.Close()
	r.noteErr(name, s.Err())
}

// noteErr records a failure to read a supporting part.
func (r *reader) noteErr(name string, err error) {
	switch {
	case err == nil:
	case errors.Is(err, opc.ErrBudget):
		r.budget = true
	case errors.Is(err, warn.ErrText):
		r.textCut = true
	default:
		r.damage(name)
	}
}

// damage notes a part that could not be read to its end, once.
func (r *reader) damage(name string) {
	name = clean.Label(name)
	before := r.damaged.Len()
	r.damaged.AddOnce(name)
	if r.damaged.Len() > before {
		r.damagedList = append(r.damagedList, name)
	}
}

// bodyErr records why the body ended early. The blocks read before that
// point are kept.
func (r *reader) bodyErr(err error) {
	switch {
	case errors.Is(err, opc.ErrBudget):
		r.budget = true
	case errors.Is(err, warn.ErrText):
		r.textCut = true
	case errors.Is(err, xmlscan.ErrDepth):
		r.part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, "the document body is cut off: "+clean.Label(err.Error()))
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// The caller is told by Extract's return value.
	default:
		r.part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, "the document body is cut off: "+clean.Label(err.Error()))
	}
}

// readNotes reads a footnotes, endnotes or comments part into a table by
// id. Each note's paragraphs are joined with line feeds.
func (r *reader) readNotes(name, element string) map[int]note {
	notes := map[int]note{}
	rels, err := r.pkg.Rels(name)
	r.noteErr(opc.RelsName(name), err)
	byID := make(map[string]opc.Rel, len(rels))
	for _, rel := range rels {
		byID[rel.ID] = rel
	}
	p := r.newParser(name, byID)
	r.loadWith(name, &p.s, func() {
		s := &p.s
		for {
			at := s.Offset()
			k := s.Next()
			if isMarkup(k) {
				k = p.pastMarkup(k)
			}
			if k == xmlscan.EOF {
				break
			}
			if s.Kind() != xmlscan.Start || s.Depth() != 2 {
				continue
			}
			if !s.Is(ns.Word, element) {
				s.Skip()
				continue
			}
			id, ok := intAttr(s, "id")
			typ, _ := s.Attr(ns.Word, "type")
			if !ok || len(typ) > 0 && string(typ) != "normal" {
				s.Skip() // separators are layout, not notes
				continue
			}
			var n note
			if element == "comment" {
				author, _ := s.Attr(ns.Word, "author")
				date, _ := s.Attr(ns.Word, "date")
				n.author, n.date = p.clean(author, clean.Prose), p.clean(date, clean.Trim)
			}
			// Its paragraphs and tables are its text. A picture in it,
			// and a note of its own (text a tracked change removed, a
			// field's code), are blocks of their own after it, as in a
			// header: they are not lines of its text.
			var blocks []gofastcore.Block
			p.container(func(b gofastcore.Block) {
				switch b.Kind {
				case gofastcore.KindImage, gofastcore.KindNote, gofastcore.KindFootnote:
					n.rest = append(n.rest, b)
				default:
					blocks = append(blocks, b)
				}
			})
			n.text, n.spans, n.hidden = join(blocks)
			n.loc = p.loc(at)
			p.after = p.after[:0]
			notes[id] = n
		}
	})
	r.external += p.places.Total(byID)
	return notes
}

func (r *reader) loadWith(name string, s *xmlscan.Scanner, read func()) {
	if r.budget || !r.pkg.Has(name) {
		return
	}
	c, err := r.pkg.Scan(name, s, bodyOptions)
	if err != nil {
		r.noteErr(name, err)
		return
	}
	read()
	for r.pkg.Again(c) {
		read()
	}
	c.Close()
	r.noteErr(name, s.Err())
}

// readFurniture reads a header or footer part into blocks of the given
// kind: one per paragraph, with a table flattened to text. off says the
// document's own settings switch it off, and its blocks are hidden.
func (r *reader) readFurniture(name string, kind gofastcore.Kind, off bool) []gofastcore.Block {
	if r.seenFurniture[name] {
		return nil
	}
	r.seenFurniture[name] = true
	rels, err := r.pkg.Rels(name)
	r.noteErr(opc.RelsName(name), err)
	byID := make(map[string]opc.Rel, len(rels))
	for _, rel := range rels {
		byID[rel.ID] = rel
	}
	p := r.newParser(name, byID)
	var out []gofastcore.Block
	add := func(b gofastcore.Block) {
		// Pictures stay pictures, notes (the code of a field, a
		// deletion, a comment) notes, and a footnote or endnote the
		// header refers to a footnote block, as in the body.
		if b.Kind == gofastcore.KindImage || b.Kind == gofastcore.KindNote || b.Kind == gofastcore.KindFootnote {
			out = append(out, b)
			return
		}
		text, spans, hidden := join([]gofastcore.Block{b})
		if text == "" {
			return
		}
		out = append(out, gofastcore.Block{Kind: kind, Text: text, Spans: spans, Display: hidden, Loc: b.Loc})
	}
	r.loadWith(name, &p.s, func() {
		// Up to the root element; a line end after the XML declaration
		// comes first as text.
		for k := p.s.Next(); k != xmlscan.Start; k = p.s.Next() {
			if k == xmlscan.EOF {
				return
			}
		}
		p.container(add)
		for _, b := range p.after {
			add(b)
		}
	})
	r.external += p.places.Total(byID)
	if off {
		for i := range out {
			out[i].SetDisplayWhole(gofastcore.DisplayHidden)
		}
	}
	return out
}

// join gives the text of blocks as it is written into a note or a header,
// with core's joiner: their spans are moved to their place in the joined
// text, and a reason that held for one whole block covers its line, and
// the line break that sets it apart.
//
// The blocks are a note's or a header's own paragraphs and tables, and
// nothing else (core's rule 8). Its callers keep the rest out and give it
// as blocks of its own after the note or header: readNotes puts pictures,
// text a tracked change removed, field codes and notes inside the note in
// note.rest; readFurniture's add emits pictures, notes and footnotes as
// they come.
func join(blocks []gofastcore.Block) (string, []gofastcore.Span, gofastcore.Display) {
	if len(blocks) == 1 && blocks[0].Table == nil && blocks[0].Marker == "" && blocks[0].Kind != gofastcore.KindImage {
		return blocks[0].Text, blocks[0].Spans, blocks[0].Display
	}
	var l blocktext.Lines
	for i := range blocks {
		b := &blocks[i]
		switch {
		case b.Kind == gofastcore.KindImage:
			// Not reached: the callers give a picture as a block of its
			// own (see above). Were one passed, it would have no line.
		case b.Table != nil:
			// What is said of the table's cells is said of their text.
			l.AddTable(b.Table, b.DisplayWhole())
		case b.Marker != "" && b.Kind != gofastcore.KindFootnote:
			l.Add(b.Marker, b.Text, b.Spans, b.DisplayWhole())
		default:
			l.Add("", b.Text, b.Spans, b.DisplayWhole())
		}
	}
	return l.Finish()
}

// flatten gives the text of blocks as it is written into a table cell:
// paragraphs on lines of their own, list labels in front, a table's cells
// separated by tabs, without spans (a cell is text without parts).
//
// The blocks are the cell's own paragraphs and tables (core's rule 8).
// Pictures, text a tracked change removed, field codes and notes in a
// cell never reach it: they wait in parser.after while a table is open
// (flush emits nothing then) and follow the outermost table.
func flatten(blocks []gofastcore.Block) string {
	if len(blocks) == 1 && blocks[0].Table == nil && blocks[0].Marker == "" {
		return blocks[0].Text
	}
	var sb strings.Builder
	for i := range blocks {
		b := &blocks[i]
		var text string
		switch {
		case b.Table != nil:
			// A cell is text without parts: the table's lines, without
			// their spans.
			var l blocktext.Lines
			l.AddTable(b.Table, 0)
			text, _, _ = l.Finish()
		case b.Kind == gofastcore.KindImage:
			// Not reached (see above). Were one passed, it would have no
			// line.
			continue
		case b.Marker != "" && b.Kind != gofastcore.KindFootnote && b.Text == "":
			text = b.Marker // a numbered paragraph with nothing else
		case b.Marker != "" && b.Kind != gofastcore.KindFootnote:
			text = b.Marker + " " + b.Text
		default:
			text = b.Text
		}
		if text == "" {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(text)
	}
	return sb.String()
}

// image returns the description of an image part, reading its size, and
// its bytes if asked for, the first time the part is seen.
func (r *reader) image(name string) *gofastcore.Image {
	if img, ok := r.images[name]; ok {
		return img
	}
	var img *gofastcore.Image
	if r.budget {
		img = &gofastcore.Image{ID: r.pkg.Label(r.pkg.Written(name)), MIME: r.pkg.Label(r.pkg.ContentType(name))}
	} else {
		var err error
		img, err = media.Image(r.pkg, name, r.opts.Images)
		r.noteErr(name, err)
	}
	r.images[name] = img
	return img
}

// imageBlock makes the block for one use of an image. The bytes go with
// the first use only.
func (r *reader) imageBlock(name, alt string) gofastcore.Block {
	img := *r.image(name)
	if r.delivered[name] {
		img.Data = nil
	}
	r.delivered[name] = true
	return gofastcore.Block{Kind: gofastcore.KindImage, Text: alt, Image: &img}
}

// embedded hands the files embedded in the document to the caller's child
// extractor: other Office files, and objects inserted from other programs.
func (r *reader) embedded(rels []opc.Rel) {
	// With no text left to take, the embedded files are listed, not read.
	children, damaged, equations, err := media.Embedded(r.ctx, r.pkg, r.opts, rels, r.children, !r.budget && !r.text.Spent())
	number := map[string]int{} // a member's number among the children
	for i, c := range children {
		if o := c.Source.Origin; o != nil {
			if o.Part == 0 {
				o.Part = r.part.Number // the body
			}
			number[o.Loc.Path] = len(r.doc.Children) + i + 1
		}
	}
	r.doc.Children = append(r.doc.Children, children...)
	// An object's picture names its document; the mark it held goes.
	for i := range r.part.Blocks {
		b := &r.part.Blocks[i]
		target, ok := b.Attrs[objectAttr]
		if !ok {
			continue
		}
		delete(b.Attrs, objectAttr)
		if n := number[r.pkg.Written(target)]; n > 0 {
			b.Attrs[gofastcore.AttrChild] = strconv.Itoa(n)
		}
		if len(b.Attrs) == 0 {
			b.Attrs = nil
		}
	}
	r.count(warn.UnreadEquation, equations)
	for _, name := range damaged {
		r.damage(name)
	}
	r.noteErr("", err)
}

// finish adds the warnings that describe the document as a whole.
func (r *reader) finish() {
	part := r.part
	r.numberNotes(part.Blocks)
	hasText, hasImage := false, false
	for i := range part.Blocks {
		switch b := &part.Blocks[i]; {
		case b.Kind == gofastcore.KindImage:
			hasImage = true
		case b.Text != "" || b.Table != nil:
			hasText = true
		}
	}
	if r.budget {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("the document is cut off there"))
	}
	if r.textCut {
		part.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.TextLimitMessage("the document is cut off there"))
	}
	r.lost.Say(part)
	// The parts that could not be read to their end are said with those
	// of the stored part, in one warning (Body.Summary).
	if msg := r.missing.Message("drawing names a chart or diagram the document does not have", "drawings name a chart or diagram the document does not have"); msg != "" {
		r.doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged, msg)
	}
	if !hasText && !part.Has(gofastcore.WarnPartFailed) {
		switch {
		case hasImage || r.sawImage:
			part.Warn(gofastcore.SeverityWarning, gofastcore.WarnPartImageOnly, "")
		case r.budget:
			part.Warn(gofastcore.SeverityError, gofastcore.WarnPartFailed, "nothing was read before the limit")
		default:
			part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "")
		}
	}
	if r.inserted+r.deleted > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextTrackedChanges,
			warn.TrackedChanges(r.inserted, r.deleted))
	}
	if r.removed > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, strconv.Itoa(r.removed))
	}
	if r.unmapped > 0 {
		part.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs,
			warn.Unmapped(r.unmapped))
	}
	if r.clamped > 0 {
		part.Warn(gofastcore.SeverityInfo, gofastcore.WarnHeadingLevelClamped, strconv.Itoa(r.clamped)+" headings deeper than level 6")
	}
	if r.flattened > 0 {
		part.Warn(gofastcore.SeverityWarning, WarnTableFlattened, strconv.Itoa(r.flattened))
	}
	if r.external > 0 {
		r.doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference, gofastcore.ExternalReferenceMessage(r.external, ""))
	}
	part.Finish()
	r.doc.Parts = append(r.doc.Parts, *part)
}

// Body is a Word document opened for reading. It has one part, the body,
// which is read whole.
type Body struct {
	pkg   *opc.Package
	main  string
	opts  *gofastcore.Options
	after int64 // the decompression budget when it was opened

	settings string        // the settings part, if it has document variables
	extra    stored.Source // the VBA project and custom XML data
	glossary string        // the glossary document, if a building block has text
	relsErr  error         // what stopped the main part's relationships being read to their end
	// Pages is the page count the extended properties give (props.Result),
	// which the pages of Word's last layout must agree with to be given.
	Pages int
	// UnreadVBA counts the VBA projects of a WordprocessingML 2003
	// document that could not be read (wordml.Result.UnreadVBA): active
	// content, and content not read.
	UnreadVBA int
}

// Open prepares the Word document whose main part is named main. Only
// what says whether the document has a stored part is read until Read.
func Open(pkg *opc.Package, main string, opts *gofastcore.Options) *Body {
	b := &Body{pkg: pkg, main: main, opts: opts}
	b.settings, b.extra, b.glossary, b.relsErr = findStored(pkg, main)
	b.after = pkg.Budget()
	return b
}

// Len returns the number of parts: the body, and the stored part if the
// document has one.
func (b *Body) Len() int {
	if b.Stored() < 0 {
		return 1
	}
	return 2
}

// Stored returns the index of the stored part, which is 1, or -1 if the
// document has nothing for one.
func (b *Body) Stored() int {
	if b.settings == "" && b.glossary == "" && b.extra.Empty() {
		return -1
	}
	return 1
}

// Noun names the parts of a Word document.
func (b *Body) Noun() string { return "parts" }

// Begin starts a pass over the document: the limits count from here.
func (b *Body) Begin() { b.pkg.Restore(b.after) }

// Limited reports whether a limit has cut short something parts share;
// there is one part, and nothing shared.
func (b *Body) Limited() bool { return false }

// Read reads the body, or the stored part. The warnings about the document and the files
// embedded in it come with the result.
func (b *Body) Read(ctx context.Context, index int) *unit.Result {
	if index == 1 {
		return b.readStored(ctx)
	}
	doc := &gofastcore.Document{}
	unread, active, damaged := extract(ctx, b.pkg, b.main, b.opts, doc, b.Pages)
	res := &unit.Result{Part: doc.Parts[0]}
	res.Unread, res.Programs, res.Actions, res.FormMacros, res.Damaged = unread, active.DDE, active.Actions, active.FormMacros, damaged
	res.MacroButtons, res.ScriptLinks, res.PrintFields = active.MacroButtons, active.ScriptLinks, active.PrintFields
	res.Warnings, res.Children = doc.Warnings, doc.Children
	res.Limited = res.Part.Has(gofastcore.WarnLimitExceeded)
	return res
}

// Summary returns the warnings about the document, which the reading of
// the body made, and names the parts the stored part could not read.
func (b *Body) Summary(tallies []*unit.Tally) []gofastcore.Warning {
	var out []gofastcore.Warning
	var damaged warn.Names
	unread := map[string]int{}
	active, actions, formMacros, buttons, scripts, prints := 0, 0, 0, 0, 0, 0
	if b.UnreadVBA > 0 {
		unread[warn.UnreadVBA] += b.UnreadVBA
	}
	for _, t := range tallies {
		actions += t.Actions
		formMacros += t.FormMacros
		out = append(out, t.Warnings...)
		for _, name := range t.Damaged {
			damaged.AddOnce(clean.Label(name))
		}
		for kind, n := range t.Unread {
			unread[kind] += n
		}
		active += t.Programs
		buttons += t.MacroButtons
		scripts += t.ScriptLinks
		prints += t.PrintFields
	}
	// A form field that runs a macro and a MACROBUTTON field are each a
	// field that runs a macro. The w:hyperlink elements to a script are
	// counted by their relationships (opc.Package.ScriptLinks), the
	// fields by their code.
	counts := append([]warn.ActiveCount{{Kind: warn.ActiveDDE, N: active}}, warn.Actions(actions, unread[warn.UnreadActions])...)
	counts = append(counts, warn.ActiveCount{Kind: warn.ActiveMacroField, N: formMacros + buttons}, warn.ActiveCount{Kind: warn.ActiveVBANotRead, N: b.UnreadVBA},
		warn.ActiveCount{Kind: warn.ActiveScriptLink, N: scripts + b.pkg.ScriptLinks()}, warn.ActiveCount{Kind: warn.ActivePrintField, N: prints},
		warn.ActiveCount{Kind: warn.ActiveXControl, N: b.pkg.Controls()})
	if w, ok := warn.Active(b.pkg.HasContentType(warn.VBAContentType), counts...); ok {
		out = append(out, w)
	}
	if msg := warn.Unread(unread); msg != "" {
		out = append(out, gofastcore.Warning{Code: gofastcore.WarnInputUnreadContent, Severity: gofastcore.SeverityWarning, Message: msg})
	}
	if msg := damaged.Message(warn.DamagedOne, warn.DamagedMany); msg != "" {
		out = append(out, gofastcore.Warning{Code: gofastcore.WarnInputStreamDamaged, Severity: gofastcore.SeverityWarning, Message: msg})
	}
	return append(out, warn.Package(b.pkg)...)
}

// partPath is the body's Part.Path: the main part's name, whose bytes its
// blocks' offsets are in; "" for a file that is no archive (Flat OPC,
// Office 2003), whose places are in the file itself or name their part.
func partPath(pkg *opc.Package, main string) string {
	if pkg.OneFile() || !gofastcore.PathOK(main) {
		// A main part whose name is no path: its blocks have no place
		// (parser.loc).
		return ""
	}
	// As the archive writes it, with its own capitals, so that a reader
	// can open it by that name.
	return pkg.Written(main)
}
