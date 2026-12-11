package wml

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/fieldcode"
	"github.com/go-fast-docs/go-fast-core/numbering"
	"github.com/go-fast-docs/go-fast-core/symbol"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/dml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/media"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/omml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/outside"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// parser reads the block-level content of one part: the document body, a
// footnotes part, a header. Text boxes and table cells nest, so its
// methods call each other; the depth is bounded by the tokenizer's limit
// on element nesting.
type parser struct {
	r    *reader
	s    xmlscan.Scanner
	name string // the part being read
	// written is its name as the archive writes it, with its own
	// capitals (opc.Package.Written): what Loc.Path gives, so that a
	// reader can open it by that name.
	written string
	rels    map[string]opc.Rel // its relationships, by id
	// at is where the element whose Start was just read begins in the
	// part (its '<'): the scanner's Offset before the Next that read it,
	// Word writing no white space between elements (white space it
	// writes is a Text token of its own, read before).
	at int64
	// elemAt is the same for an element read in a run (a field's mark).
	elemAt int64
	// paraPage is the page the paragraph being read begins on; firstPage
	// that of the first paragraph read since it was set to 0 (a table
	// row's first).
	paraPage, firstPage int

	// The text of a paragraph is built by core's builder, one for each
	// paragraph being read (a text box's paragraphs sit inside a run of
	// another) and for a tracked deletion's text. A piece of text is
	// cleaned once, here, and handed to the builder as clean text.
	bts     []*blocktext.Builder
	nest    int                // builders in use
	runs    []runState         // the runs being read, innermost last: a ruby's runs sit in a run
	cur     int                // the run being read, as its index in runs plus one; 0 outside one
	guide   *[]piece           // when set, text is recorded here, not written: a ruby's guide
	raw     []byte             // a piece of text as read
	scratch []byte             // for cleaning a piece of text
	symbols []byte             // for translating text in a symbol font
	para    paraState          // the paragraph being read
	after   []gofastcore.Block // blocks that follow the paragraph or table in progress

	// code holds the text of the block of code being joined by emitBody,
	// which is codeIn's block codeAt: each paragraph is appended, not the
	// whole block copied again.
	code   strings.Builder
	codeIn *blockList
	codeAt int

	href      string     // target of the hyperlink being read, when links are asked for
	hrefDepth int        // depth of its element
	fields    []field    // the fields being read, innermost last
	deep      int        // fields begun past maxFieldDepth and not yet ended
	fieldHref string     // target of the HYPERLINK field whose result is being read
	cell      *cellProps // properties of the table cell being read, if any
	row       *rowProps

	simple []simpleField // the simple fields (w:fldSimple) being read, innermost last

	tables   int  // tables being read; notes wait until the outermost is out
	boxes    int  // text boxes being read
	rubies   int  // rubies being read, one inside another
	body     bool // the parser reads the main body, where a horizontal line is a thematic break
	produced int  // text and images emitted so far, for alternate content
	alts     []alternate
	polls    int

	places outside.Places // the places of the part that refer outside the document
}

// field is a field being read: its code (the instruction, such as
// MERGEFIELD Name), then its result, which is what the document shows.
type field struct {
	from   int64 // where its begin mark (w:fldChar) begins in the part
	code   []byte
	inCode bool   // its separator, or its end, has not come yet
	nested bool   // it began in the code of the field around it
	href   string // where its result leads, for a HYPERLINK field
	cut    bool   // its code was longer than maxFieldCode
	linked linkedResult
	// typ is its type (fieldcode.Type), once its code has ended; typed
	// says it is known.
	typ   string
	typed bool
	// form is what a form field's data (w:ffData) says: its name and the
	// entries of a drop-down list.
	form formData
}

// formData is the data of a form field or a content control that a
// document gives beside what it shows: its name, the entries a drop-down
// list or combo box offers.
type formData struct {
	name    string
	choices []string
	// checkBox says it is a check box, and checked that it is ticked.
	checkBox, checked bool
	// entryMacro and exitMacro name the macros a legacy form field runs
	// when it is entered and when it is left (w:entryMacro,
	// w:exitMacro); their code is in the VBA project, if anywhere.
	entryMacro, exitMacro string
}

// Attributes of a form field's note that name the macros it runs, as
// go-fast-rtf names them.
const (
	attrEntryMacro = "entry_macro"
	attrExitMacro  = "exit_macro"
)

// macros counts the macros the form field names.
func (f *formData) macros() int {
	n := 0
	for _, m := range [...]string{f.entryMacro, f.exitMacro} {
		if m != "" {
			n++
		}
	}
	return n
}

// nameMacros gives the macros the form field names on its note's
// attributes.
func (f *formData) nameMacros(attrs map[string]string) {
	if f.entryMacro != "" {
		attrs[attrEntryMacro] = f.entryMacro
	}
	if f.exitMacro != "" {
		attrs[attrExitMacro] = f.exitMacro
	}
}

// formMacros counts a form field that runs macros as active content,
// once however many it names, and as content not read too where no note
// gives their names (given false: a field with no code, or one inside
// another's code).
func (p *parser) formMacros(f *formData, given bool) {
	if f.macros() == 0 {
		return
	}
	p.r.formMacros++
	if !given {
		p.r.count(warn.UnreadFormMacro, 1)
	}
}

// control returns the block of a check box, as go-fast-odf gives a form
// control's: "checked" when it is ticked, with its name in
// Attrs["field"] and Attrs["control"] "checkbox"; ok is false for one
// that is not, which says nothing more than its paragraph does.
func (f *formData) control() (b gofastcore.Block, ok bool) {
	if !f.checkBox || !f.checked {
		return b, false
	}
	b = gofastcore.Block{Kind: gofastcore.KindParagraph, Text: "checked", Attrs: map[string]string{"control": "checkbox"}}
	if f.name != "" {
		b.Attrs[gofastcore.AttrField] = f.name
	}
	return b, true
}

// note returns the choices note of a drop-down list or combo box, as
// go-fast-rtf and go-fast-odf give theirs: its entries, one to a line,
// with its name in Attrs["field"]; ok is false when it offers none.
func (f *formData) note() (b gofastcore.Block, ok bool) {
	if len(f.choices) == 0 {
		return b, false
	}
	b = gofastcore.Block{Kind: gofastcore.KindNote, Text: strings.Join(f.choices, "\n"),
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteChoices}}
	if f.name != "" {
		b.Attrs[gofastcore.AttrField] = f.name
	}
	return b, true
}

// maxChoices bounds the entries kept of one drop-down list.
const maxChoices = warn.MaxChoices

// simpleField is a field written in one piece (w:fldSimple), whose
// result is the runs it holds: its type (fieldcode.Type), and the depth
// of its element.
type simpleField struct {
	word   string
	script bool // a HYPERLINK field whose address runs a script (fieldcode.ScriptLink)
	depth  int
	linked linkedResult
	from   int64 // where its element begins in the part
	note   int   // its note's index in parser.after, -1 for none
}

// linkedResult says what the result of a field holds that is counted in
// input.external_reference as a place of its own (parser.place): a
// picture linked to a file outside (pic), an object linked to one (obj).
type linkedResult struct{ pic, obj bool }

// Bounds on the fields kept track of.
const (
	maxFieldDepth = warn.MaxFieldDepth
	maxFieldCode  = warn.MaxFieldCode
)

// inCode reports whether the parser is in the code of a field, where
// nothing is shown: the result of a field nested in that code is not.
func (p *parser) inCode() bool {
	for i := range p.fields {
		if p.fields[i].inCode {
			return true
		}
	}
	return false
}

// fieldChar reads w:fldChar: a field begins, its code ends, or it ends.
// The code of a field is never shown; it is kept as a note after the
// paragraph its field ends in (fieldNote). A field in the code of another
// is part of that one's code, written in braces as Word shows it.
func (p *parser) fieldChar() {
	typ, _ := p.s.Attr(ns.Word, "fldCharType")
	switch string(typ) {
	case "begin":
		// A field nested deeper than the bound is not kept apart: its
		// code and its result are read as the field around it reads
		// them, and its end ends it, not that one.
		if p.deep > 0 || len(p.fields) >= maxFieldDepth {
			p.deep++
			p.r.lost.Add(warn.CapFieldDepth, 1)
			return
		}
		nested := p.inCode()
		p.fields = append(p.fields, field{inCode: true, nested: nested, from: p.elemAt})
	case "separate":
		if p.deep > 0 {
			return
		}
		if n := len(p.fields); n > 0 && p.fields[n-1].inCode {
			f := &p.fields[n-1]
			f.inCode = false
			f.typ, f.typed = fieldcode.Type(f.code), true
			if p.r.links() {
				f.href = p.fieldLink(f.code, f.typ)
			}
		}
	case "end":
		if p.deep > 0 {
			p.deep--
			return
		}
		n := len(p.fields)
		if n == 0 {
			return
		}
		f := p.fields[n-1]
		p.fields = p.fields[:n-1]
		code := bytes.TrimSpace(f.code)
		if !f.typed {
			f.typ = fieldcode.Type(code)
		}
		p.countField(f.typ, f.linked, fieldcode.ScriptLink(code))
		macrosGiven := false
		switch {
		case len(code) == 0:
			if f.cut {
				p.r.lost.Add(warn.CapFieldCode, 1)
			}
		case f.nested && n > 1 && p.fields[n-2].inCode:
			// The code of a nested field is part of the code of the one
			// around it, and is cut with it.
			outer := &p.fields[n-2]
			outer.code = append(append(append(outer.code, "{ "...), code...), " }"...)
			outer.cut = outer.cut || f.cut
			cutCode(outer)
		default:
			if f.cut {
				p.r.lost.Add(warn.CapFieldCode, 1)
			}
			at := len(p.after)
			p.fieldNote(code)
			if len(p.after) > at {
				// Its place: from its begin mark to the end of its end
				// mark, its result between, in however many paragraphs.
				p.after[at].Loc = p.loc(f.from)
			}
			// A form field's note names it (w:ffData/w:name): the field
			// whose value the result is.
			if f.form.name != "" && len(p.after) > at {
				p.after[at].Attrs[gofastcore.AttrField] = f.form.name
			}
			// And the macros it runs on entry and on exit.
			if len(p.after) > at {
				f.form.nameMacros(p.after[at].Attrs)
				macrosGiven = true
			}
		}
		p.formMacros(&f.form, macrosGiven)
		// A drop-down list's entries follow, or a check box's state, at
		// the field's place.
		if b, ok := f.form.note(); ok {
			b.Loc = p.loc(f.from)
			p.after = append(p.after, b)
		}
		if b, ok := f.form.control(); ok {
			b.Loc = p.loc(f.from)
			p.after = append(p.after, b)
		}
	}
	p.fieldHref = ""
	for i := len(p.fields) - 1; i >= 0; i-- {
		if f := &p.fields[i]; !f.inCode && f.href != "" {
			p.fieldHref = f.href
			break
		}
	}
}

// cutCode cuts the code of f to maxFieldCode bytes, at the start of a
// character, if it is longer, and marks it cut.
// appendCode appends to code the text of the element whose Start token is
// current, as xmlscan's AppendText does, but no more than cutCode can
// keep: what is past maxFieldCode and the character it may end inside is
// read and not kept, whatever the size of the element.
func appendCode(s *xmlscan.Scanner, code []byte) []byte {
	const most = maxFieldCode + utf8.UTFMax
	depth := s.Depth()
	for s.Depth() >= depth {
		switch s.Next() {
		case xmlscan.Text:
			if room := most - len(code); room > 0 {
				t := s.Text()
				code = append(code, t[:min(len(t), room)]...)
			}
		case xmlscan.EOF:
			return code
		}
	}
	return code
}

func cutCode(f *field) {
	if len(f.code) <= maxFieldCode {
		return
	}
	f.code, f.cut = charset.CutUTF8(f.code, maxFieldCode), true
}

// fieldNote keeps the code of a field as a note after the paragraph: every
// code, whatever field it is, from a page number's to an index entry's or
// the branches of IF. A code is stored data, never shown, and is marked
// so (StoredFieldCode), in its place: the renderers leave it out unless
// asked for stored data. The file declares nothing about its display, and
// no reason is set.
func (p *parser) fieldNote(code []byte) {
	text := p.clean(code, clean.Prose)
	if text == "" {
		return
	}
	p.after = append(p.after, gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
		Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteField, gofastcore.AttrStored: gofastcore.StoredFieldCode}})
}

// countField counts a field that has ended if it refers to a file
// outside the document or runs something, by its type (the first word
// of its code, fieldcode.Type), as go-fast-rtf and go-fast-msbin count
// the same fields of Word's field language with the same package,
// go-fast-core's fieldcode: INCLUDEPICTURE, INCLUDETEXT, INCLUDE, LINK
// and IMPORT, DATABASE and RD bring in a file or data
// (input.external_reference); DDE and DDEAUTO ask another program for
// data, MACROBUTTON runs a macro when clicked, PRINT sends code to the
// printer, and a HYPERLINK field whose address is javascript: or vbscript: (script,
// fieldcode.ScriptLink) runs a script when followed
// (input.active_content). Nothing is fetched or run. A .docx stores no
// number for the type, so the word alone says it.
//
// Each place is counted once. An INCLUDEPICTURE field whose result is a
// picture linked to a file, and a LINK field whose result is an object
// linked to one, are one place with that picture or object (linked,
// parser.place), not two.
func (p *parser) countField(typ string, linked linkedResult, script bool) {
	switch fieldcode.KindOf(typ) {
	case fieldcode.External:
		switch {
		case typ == "INCLUDEPICTURE" && linked.pic, typ == "LINK" && linked.obj:
		default:
			p.r.external++
		}
	case fieldcode.Active:
		p.r.active++
	case fieldcode.Macro:
		p.r.buttons++
	case fieldcode.Print:
		p.r.prints++
	case fieldcode.Control:
		// A CONTROL field's result is the control's w:object, whose
		// ActiveX part is counted (opc.Package.Controls): not again.
	}
	if script {
		p.r.scripts++
	}
}

// place counts the current element, a picture (obj false) or an object
// (obj true) that names the relationships ids, as one place that refers
// outside the document if any of them counts (outside.Places.Use). Such
// an element is content, as text is, for alternate content: a later
// branch, which holds the same picture or object in another form, is
// not read. The fields whose results are being read have it in their
// result, and are not counted again (countField).
func (p *parser) place(obj bool, ids ...[]byte) {
	if !p.places.Use(p.rels, ids...) {
		return
	}
	p.produced++
	set := func(l *linkedResult) {
		if obj {
			l.obj = true
		} else {
			l.pic = true
		}
	}
	for i := range p.fields {
		if !p.fields[i].inCode {
			set(&p.fields[i].linked)
		}
	}
	for i := range p.simple {
		set(&p.simple[i].linked)
	}
}

// endSimple counts the simple fields whose elements have ended: those
// deeper than depth.
func (p *parser) endSimple(depth int) {
	for n := len(p.simple); n > 0 && p.simple[n-1].depth > depth; n = len(p.simple) {
		f := p.simple[n-1]
		p.simple = p.simple[:n-1]
		if f.word != "" {
			p.countField(f.word, f.linked, f.script)
		}
		if f.note >= 0 && f.note < len(p.after) {
			p.after[f.note].Loc = p.loc(f.from) // the element, its result in it
		}
	}
}

// alternate tracks one mc:AlternateContent element: a file may hold the
// same content twice, once for new readers and once for old, and only one
// may be read.
type alternate struct {
	depth    int // depth of the AlternateContent element
	start    int // value of produced when it began
	produced bool
}

type paraProps struct {
	pageBefore bool // w:pageBreakBefore, set on the paragraph
	style      *style
	styleID    string
	numID      int  // -1 not set, 0 none
	ilvl       int8 // -1 not set
	outline    int8 // -1 not set, 9 body text
}

// paraState is what the runs of the paragraph being read need to know.
type paraState struct {
	bt       *blocktext.Builder // its text and spans
	base     *runProps          // the formatting its style and the defaults give its text
	own      uint8              // the on/off properties its style switches on, apart from the defaults
	declared gofastcore.Display // what that formatting declares about the display of its text
	flags    clean.Flags        // how its text is cleaned
	verbatim bool               // it is code: its text is kept as written
	display  []byte             // the text of its display equations
	lead     int                // a thematic break before its text: its index in parser.after, plus one
}

var noFormatting runProps

type cellProps struct {
	span     int
	vMerge   int8 // 0 none, 1 restart, 2 continue
	text     []byte
	hasBlock bool
	hidden   gofastcore.Display // what the file declares about the display of any of its text
}

type rowProps struct {
	header     bool
	deleted    bool
	hidden     bool // the row's own w:hidden: the whole row is not shown
	gridBefore int
}

func (r *reader) newParser(name string, rels map[string]opc.Rel) *parser {
	return &parser{r: r, name: name, written: r.pkg.Written(name), rels: rels}
}

// clean applies the text conventions and counts what had to be removed.
func (p *parser) clean(b []byte, flags clean.Flags) string {
	s, removed := clean.String(b, flags)
	p.r.removed += removed
	return s
}

// cancelled reports whether the caller has given up. It looks every few
// hundred paragraphs.
func (p *parser) cancelled() bool {
	p.polls++
	return p.polls%256 == 0 && p.r.ctx.Err() != nil
}

// document reads w:document: it finds the body and reads it.
func (p *parser) document(out *blockList) {
	s := &p.s
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Depth() == 2 && s.Is(ns.Word, "body") {
			p.container(func(b gofastcore.Block) { p.emitBody(out, b) })
			p.flush(func(b gofastcore.Block) { p.emitBody(out, b) })
			continue
		}
		if s.Depth() == 2 && s.Is(ns.Word, "background") {
			// The page's background: a picture that fills it is a
			// place.
			p.places.Skip(s, p.rels)
			continue
		}
		if s.Depth() >= 2 {
			s.Skip()
		}
	}
}

// emitBody appends a block to the body. Consecutive code paragraphs are
// one block of code, with or without spans: the blocks are the same
// whether spans are asked for or not. What an action does (a code block
// with a stored attribute, dml.ActionLines) is a block of its own. The
// block's text is built in p.code, so a run of n paragraphs costs time
// in proportion to its length, not to n times it.
func (p *parser) emitBody(out *blockList, b gofastcore.Block) {
	if last := out.last(); last != nil && b.Kind == gofastcore.KindCode && last.Kind == gofastcore.KindCode &&
		b.Display == 0 && last.Display == 0 && b.Attrs[gofastcore.AttrStored] == "" && last.Attrs[gofastcore.AttrStored] == "" {
		n := out.len()
		at := len(last.Text) + 1
		if p.codeIn != out || p.codeAt != n-1 || p.code.Len() != len(last.Text) {
			// A new run: what the builder holds is another block's.
			p.code = strings.Builder{}
			p.code.WriteString(last.Text)
			p.codeIn, p.codeAt = out, n-1
		}
		p.code.WriteByte('\n')
		p.code.WriteString(b.Text)
		last.Text = p.code.String()
		last.Spans = gofastcore.AppendSpansShifted(last.Spans, b.Spans, at)
		return
	}
	out.add(b)
}

// flush emits the blocks that were waiting for the current paragraph or
// table to be finished: its footnotes, comments, deletions, images and
// text boxes.
func (p *parser) flush(emit func(gofastcore.Block)) {
	if p.tables > 0 || len(p.after) == 0 {
		return
	}
	waiting := p.after
	p.after = nil
	for _, b := range waiting {
		emit(b)
	}
}

// wrapper reports whether the current start tag is an element whose
// children are read as if they stood in its place: content controls,
// insertions, alternate content, and so on. For alternate content it also
// decides whether this branch is the one to read.
func (p *parser) wrapper() (transparent, skip bool) {
	s := &p.s
	switch s.Space() {
	case ns.Word:
		switch string(s.Local()) {
		case "sdt", "sdtContent", "customXml", "smartTag", "fldSimple", "hyperlink", "dir", "bdo":
			return true, false
		case "sdtPr":
			// A content control's properties: a drop-down list or combo
			// box gives its entries after the block it stands in. Read
			// to its end here, it is passed over as a wrapper is.
			p.sdtProps()
			return true, false
		case "ins", "moveTo":
			// Inserted text, or text moved here: counted as an insertion,
			// as a .doc file records the place a move went to.
			p.r.inserted++
			return true, false
		}
	case ns.MC:
		depth := s.Depth()
		switch string(s.Local()) {
		case "AlternateContent":
			for n := len(p.alts); n > 0 && p.alts[n-1].depth >= depth; n = len(p.alts) {
				p.alts = p.alts[:n-1]
			}
			if len(p.alts) >= maxNesting {
				// Past the bound, not kept: its branches are read as
				// below.
				p.r.lost.Add(warn.CapAltDepth, 1)
				return true, false
			}
			p.alts = append(p.alts, alternate{depth: depth, start: p.produced})
			return true, false
		case "Choice", "Fallback":
			for n := len(p.alts); n > 0 && p.alts[n-1].depth >= depth; n = len(p.alts) {
				p.alts = p.alts[:n-1]
			}
			if n := len(p.alts); n >= maxNesting && p.alts[n-1].depth != depth-1 {
				// A branch of alternate content nested past the bound,
				// which is not kept: every choice is read, and no
				// fallback.
				return s.Is(ns.MC, "Choice"), s.Is(ns.MC, "Fallback")
			}
			if n := len(p.alts); n > 0 {
				a := &p.alts[n-1]
				if p.produced > a.start {
					a.produced = true
				}
				if a.produced {
					return false, true // an earlier branch gave the content
				}
			}
			return true, false
		}
	}
	return false, false
}

// isMarkup reports whether k is a comment, a processing instruction or a
// document type declaration, which only a part read with Markup gives
// (opc's Again). The readers that take the place of a block from the
// offset before its token read past them (pastMarkup), so that the
// place is the one a reading without Markup, which passes over them in
// the scanner, gives.
func isMarkup(k xmlscan.Kind) bool {
	return k == xmlscan.Comment || k == xmlscan.PI || k == xmlscan.Doctype
}

// pastMarkup reads past the comments, processing instructions and
// declarations from the token k on, and returns the first other token.
func (p *parser) pastMarkup(k xmlscan.Kind) xmlscan.Kind {
	for isMarkup(k) {
		k = p.s.Next()
	}
	return k
}

// container reads block-level content up to the end of the element whose
// start tag is current: a body, a table cell, a text box, a note.
func (p *parser) container(emit func(gofastcore.Block)) {
	s := &p.s
	depth := s.Depth()
	for {
		at := s.Offset()
		k := s.Next()
		if isMarkup(k) {
			k = p.pastMarkup(k)
		}
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			return
		}
		if k != xmlscan.Start {
			continue
		}
		if transparent, skip := p.wrapper(); transparent {
			continue
		} else if skip {
			s.Skip()
			continue
		}
		if s.Space() != ns.Word {
			s.Skip()
			continue
		}
		switch string(s.Local()) {
		case "p":
			if p.cancelled() {
				return
			}
			p.at = at
			p.paragraph(emit)
			p.flush(emit)
		case "tbl":
			p.at = at
			if p.tables+p.boxes >= maxNesting {
				p.deepTable(emit)
			} else {
				p.table(emit)
			}
			p.flush(emit)
		case "tcPr":
			p.cellProps()
		case "sectPr":
			p.section()
		case "altChunk":
			s.Skip() // an embedded document; handed on with the other embedded files
		case "del", "moveFrom":
			// Whole paragraphs or rows that were deleted: with all changes
			// accepted they are gone.
			p.r.deleted++
			s.Skip()
		default:
			s.Skip()
		}
	}
}

// section reads section properties for the headers and footers they name.
// A first-page header is shown only if the section has a different first
// page; an even-page one only if the document has different odd and even
// pages, which is a setting of the document.
func (p *parser) section() {
	s := &p.s
	titlePage := false
	var notes [2]notePr
	defer func() { p.r.endSection(notes) }()
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Depth() == depth+1 && s.Is(ns.Word, "titlePg") {
			titlePage = onOff(s)
			continue
		}
		if s.Depth() == depth+1 && s.Is(ns.Word, "footnotePr") {
			notes[0] = readNotePr(s)
			continue
		}
		if s.Depth() == depth+1 && s.Is(ns.Word, "endnotePr") {
			notes[1] = readNotePr(s)
			continue
		}
		header := s.Is(ns.Word, "headerReference")
		if !header && !s.Is(ns.Word, "footerReference") {
			if s.Depth() == depth+1 {
				s.Skip()
			}
			continue
		}
		id, _ := s.Attr(ns.Rel, "id")
		typ, _ := s.Attr(ns.Word, "type")
		rel, ok := p.rels[string(id)]
		if !ok || rel.External {
			continue
		}
		ref := furnitureRef{name: rel.Target, header: header, named: true, shown: true}
		switch string(typ) {
		case "even":
			ref.even = true
		case "first":
			ref.shown = false
			which := 0
			if header {
				which = 1
			}
			p.r.firstPage[which] = len(p.r.furniture) + 1
		}
		p.r.furniture = append(p.r.furniture, ref)
	}
	// A section with a different first page shows the first-page header
	// and footer it names or, naming none, the ones it inherits from the
	// sections before it.
	if titlePage {
		for _, i := range p.r.firstPage {
			if i > 0 {
				p.r.furniture[i-1].shown = true
			}
		}
	}
}

// readParaProps reads w:pPr. p is nil when the properties are a style's.
func readParaProps(s *xmlscan.Scanner, pp *paraProps, p *parser) {
	pp.numID, pp.ilvl, pp.outline = -1, -1, -1
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start || s.Depth() != depth+1 {
			continue
		}
		if s.Space() != ns.Word {
			s.Skip()
			continue
		}
		switch string(s.Local()) {
		case "pStyle":
			if v, ok := s.Attr(ns.Word, "val"); ok && p != nil {
				pp.styleID = string(v)
				pp.style = p.r.styles.get(v)
			}
		case "outlineLvl":
			if v, ok := intAttr(s, "val"); ok && v <= 9 {
				pp.outline = int8(v)
			}
		case "pageBreakBefore":
			v, ok := s.Attr(ns.Word, "val")
			pp.pageBefore = !ok || isOn(v)
		case "numPr":
			inner := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= inner {
				if s.Kind() != xmlscan.Start || s.Depth() != inner+1 {
					continue
				}
				switch {
				case s.Is(ns.Word, "numId"):
					if v, ok := intAttr(s, "val"); ok {
						pp.numID = v
					}
				case s.Is(ns.Word, "ilvl"):
					if v, ok := intAttr(s, "val"); ok && v < numbering.MaxLevels {
						pp.ilvl = int8(v)
					}
				default:
					s.Skip() // w:ins and the like: a record of a change
				}
			}
		case "sectPr":
			if p != nil {
				p.section()
			} else {
				s.Skip()
			}
		default:
			// Everything else, including pPrChange, which holds the
			// properties the paragraph had before a tracked change.
			s.Skip()
		}
	}
}

// paragraph reads w:p and emits its block, if it has any text.
func (p *parser) paragraph(emit func(gofastcore.Block)) {
	s := &p.s
	from := p.at // a text box read inside sets p.at again
	p.paraPage = p.r.page
	var paraID string
	if v, ok := s.Attr(ns.Word14, "paraId"); ok {
		if len(v) <= 32 {
			paraID = clean.Label(string(v))
		} else {
			p.r.lost.Add(warn.CapParaID, 1)
		}
	}
	pp := paraProps{numID: -1, ilvl: -1, outline: -1}
	if p.r.styles != nil {
		pp.style = p.r.styles.get(nil) // the default paragraph style
	}
	// A paragraph can sit inside another's run, in a text box; the outer
	// one's state is put back when this one is done.
	outer, outerHref, outerDepth, outerRun, outerGuide := p.para, p.href, p.hrefDepth, p.cur, p.guide
	p.para = paraState{bt: p.builder()}
	p.href, p.hrefDepth, p.cur, p.guide = "", 0, 0, nil
	p.format(&pp)
	depth := s.Depth()
	for {
		at := s.Offset()
		k := s.Next()
		if isMarkup(k) {
			k = p.pastMarkup(k)
		}
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			break
		}
		if k == xmlscan.End && p.hrefDepth > 0 && s.Depth() < p.hrefDepth {
			p.href, p.hrefDepth = "", 0 // the hyperlink has ended
		}
		if k == xmlscan.End && len(p.simple) > 0 {
			p.endSimple(s.Depth()) // a simple field has ended
		}
		if k != xmlscan.Start {
			continue
		}
		if p.r.links() && s.Is(ns.Word, "hyperlink") {
			p.href, p.hrefDepth = p.linkTarget(), s.Depth()
		}
		if s.Is(ns.Word, "fldSimple") {
			// A field written in one piece: its code is an attribute.
			if code, ok := s.Attr(ns.Word, "instr"); ok {
				w := fieldcode.Type(code)
				if p.r.links() {
					if target := p.fieldLink(code, w); target != "" {
						p.href, p.hrefDepth = target, s.Depth()
					}
				}
				code = bytes.TrimSpace(code)
				note := len(p.after)
				p.fieldNote(code)
				if len(p.after) == note {
					note = -1
				}
				// Counted when it ends, by what its result holds; its
				// note is placed then.
				if (w != "" || note >= 0) && len(p.simple) < maxFieldDepth {
					p.simple = append(p.simple, simpleField{word: w, script: w == "HYPERLINK" && fieldcode.ScriptLink(code), depth: s.Depth(), from: at, note: note})
				}
			}
		}
		if transparent, skip := p.wrapper(); transparent {
			continue
		} else if skip {
			s.Skip()
			continue
		}
		switch s.Space() {
		case ns.Word:
			switch string(s.Local()) {
			case "r":
				p.run(false)
			case "pPr":
				readParaProps(s, &pp, p)
				p.format(&pp)
				if pp.pageBefore {
					p.newPage(true)
				}
			case "del":
				n0 := len(p.after)
				p.deletion()
				p.placeAfter(n0, at) // the text removed: the w:del element
			case "moveFrom":
				// The text was moved, not removed: it is read where it went,
				// and counted as a deletion here, as a .doc file records
				// the place a move came from.
				p.r.deleted++
				s.Skip()
			case "subDoc":
				// A subdocument of a master document, a file of its own:
				// a place, and not read.
				id, _ := s.Attr(ns.Rel, "id")
				p.places.Use(p.rels, id)
				s.Skip()
			default:
				s.Skip()
			}
		case ns.Math:
			// An equation, in UnicodeMath, the linear form Word shows.
			display := s.Is(ns.Math, "oMathPara")
			var flat int
			p.raw, flat = omml.LinearFlat(s, p.raw[:0])
			p.r.lost.Add(warn.CapMathDepth, int64(flat))
			var t []byte
			if len(p.raw) > 0 {
				t = p.cleaned(p.raw)
				p.writeClean(t)
			}
			if display {
				if len(p.para.display) > 0 {
					p.para.display = append(p.para.display, '\n')
				}
				p.para.display = append(p.para.display, t...)
			}
		default:
			s.Skip()
		}
	}
	// A simple field the paragraph's end leaves open (the part is cut
	// off) is counted as its note was given.
	p.endSimple(depth)
	b, ok := p.block(&pp)
	// A paragraph that is a display equation and nothing else is one.
	if ok && b.Kind == gofastcore.KindParagraph && len(p.para.display) > 0 && b.Marker == "" &&
		b.Text == string(bytes.TrimSpace(p.para.display)) {
		b.Kind = gofastcore.KindFormula
		if b.Attrs == nil {
			b.Attrs = map[string]string{}
		}
		b.Attrs[gofastcore.AttrNotation] = gofastcore.NotationUnicodeMath
	}
	lead := p.para.lead
	p.nest--
	p.para, p.href, p.hrefDepth, p.cur, p.guide = outer, outerHref, outerDepth, outerRun, outerGuide
	if !ok {
		return
	}
	// A horizontal line that came before the paragraph's text stands
	// before it; one that came after, or in a paragraph with no text,
	// follows it with the rest of what waits.
	if i := lead - 1; i >= 0 && i < len(p.after) && p.after[i].Kind == gofastcore.KindThematicBreak {
		brk := p.after[i]
		p.after = append(p.after[:i], p.after[i+1:]...)
		emit(brk)
	}
	// Word's own id for the paragraph: what a citation can point at in a
	// format with no pages; and its bytes in the part.
	b.Loc = p.loc(from)
	b.Loc.Anchor = paraID
	if p.inBody() {
		b.Loc.Page = p.paraPage
	}
	if p.firstPage == 0 {
		p.firstPage = p.paraPage
	}
	p.produced++
	emit(b)
}

// format works out what the paragraph's properties mean for its runs: the
// formatting they inherit, and how their text is cleaned. It is called again when the properties are read, since they
// are the paragraph's first child.
func (p *parser) format(pp *paraProps) {
	st := &p.para
	st.base, st.flags, st.verbatim = &noFormatting, clean.Ligatures, false
	if p.r.styles != nil {
		st.base = &p.r.styles.defaults
	}
	st.own = 0
	if pp.style != nil {
		st.base, st.own = &pp.style.run, pp.style.own
		// A paragraph in a code style is code, kept as written, unless it
		// is also a heading or a numbered item: those are what they are
		// declared to be, and their text is text like any other.
		outline, numID := pp.outline, pp.numID
		if outline < 0 {
			outline = pp.style.outline
		}
		if numID < 0 {
			numID = pp.style.numID
		}
		if pp.style.role == roleCode && !(outline >= 0 && outline < 9) && numID <= 0 {
			st.flags, st.verbatim = clean.Verbatim, true
		}
	}
	st.declared = st.base.display()
	st.bt.Flags, st.bt.KeepIndent = st.flags, st.verbatim // code keeps its indentation
}

// builder returns a builder for the text of a paragraph or a deletion,
// empty; the caller gives it back by taking one from p.nest when done.
func (p *parser) builder() *blocktext.Builder {
	if p.nest == len(p.bts) {
		p.bts = append(p.bts, new(blocktext.Builder))
	}
	b := p.bts[p.nest]
	p.nest++
	b.Reset()
	b.KeepIndent, b.KeepTrailing = false, false
	return b
}

// runState is the run being read: what its formatting says of its text,
// worked out when its first text comes, after its properties.
type runState struct {
	direct runProps
	known  bool               // span and hidden are worked out
	span   gofastcore.Span    // what its text is marked with; zero for nothing
	hidden gofastcore.Display // what its formatting declares about its display
	bt     *blocktext.Builder // where span is open, if it is
	h      blocktext.Span
}

// piece is text of a ruby's guide, kept until it is written after the
// base: cleaned text or a line break, with its run's span.
type piece struct {
	span gofastcore.Span
	text []byte
	brk  bool
}

// open opens the span of the run being read in the paragraph's builder,
// before its first text.
func (p *parser) open() {
	if p.cur == 0 {
		return
	}
	rs := &p.runs[p.cur-1]
	if rs.known {
		return
	}
	p.runFormat(rs)
	if rs.span != (gofastcore.Span{}) && p.guide == nil {
		rs.bt = p.para.bt
		rs.h = rs.bt.Open(rs.span)
	}
}

// write hands a piece of text to the paragraph, in the span of its run:
// its builder cleans it by its conventions (valid UTF-8, no control
// characters, ligatures as letters in prose) as it writes it. In a ruby's
// guide the piece is cleaned here and recorded.
func (p *parser) write(b []byte) {
	if len(b) == 0 {
		return
	}
	if p.guide != nil {
		p.writeClean(p.cleaned(b))
		return
	}
	p.open()
	bt := p.para.bt
	removed := bt.Removed
	bt.Append(b, blocktext.Keep)
	p.r.removed += bt.Removed - removed
}

// cleaned gives b cleaned by the conventions of the paragraph's builder,
// for text kept as written (a ruby's guide, a display equation). It is
// good until the next call.
func (p *parser) cleaned(b []byte) []byte {
	if clean.Plain(b) {
		return b
	}
	var removed int
	p.scratch, removed = clean.Append(p.scratch[:0], b, p.para.bt.Flags)
	p.r.removed += removed
	return p.scratch
}

// writeClean writes clean text to the paragraph, in the span of its run,
// or records it, for a ruby's guide.
func (p *parser) writeClean(b []byte) {
	p.open()
	if p.guide != nil {
		var span gofastcore.Span
		if p.cur > 0 {
			span = p.runs[p.cur-1].span
		}
		*p.guide = append(*p.guide, piece{span: span, text: append([]byte(nil), b...)})
		return
	}
	p.para.bt.AppendClean(b)
}

// lineBreak writes a line break (w:br, w:cr), in the span of its run:
// white space before it is dropped, unless the run hides the break and
// not that white space. In a ruby's guide it is recorded with the span.
func (p *parser) lineBreak() {
	p.open()
	if p.guide != nil {
		var span gofastcore.Span
		if p.cur > 0 {
			span = p.runs[p.cur-1].span
		}
		*p.guide = append(*p.guide, piece{span: span, brk: true})
		return
	}
	p.para.bt.LineBreak()
}

// put writes a piece of a ruby's guide where the guide is written.
func (p *parser) put(pc piece) {
	if p.guide != nil {
		*p.guide = append(*p.guide, pc) // a ruby in a guide
		return
	}
	bt := p.para.bt
	if pc.span == (gofastcore.Span{}) {
		if pc.brk {
			bt.LineBreak()
		} else {
			bt.AppendClean(pc.text)
		}
		return
	}
	h := bt.Open(pc.span)
	if pc.brk {
		bt.LineBreak() // in its span, as a break outside a guide is
	} else {
		bt.AppendClean(pc.text)
	}
	bt.Close(h)
}

// links reports whether the targets of hyperlinks are wanted: for the
// spans of text (Options.Spans), or for the pictures in links
// (media.Links). A run's span is given its link only with Spans.
func (r *reader) links() bool { return r.opts.Spans || media.Links(r.opts) }

// linkTarget returns where the w:hyperlink element being read points: an
// address outside the document, or a place inside it as "#name".
func (p *parser) linkTarget() string {
	s := &p.s
	if id, ok := s.Attr(ns.Rel, "id"); ok {
		if rel, found := p.rels[string(id)]; found && rel.External {
			return rel.Target // cleaned when the relationships were read
		}
	}
	if anchor, ok := s.Attr(ns.Word, "anchor"); ok && len(anchor) > 0 {
		return "#" + p.r.lost.Address(string(anchor))
	}
	return ""
}

// block turns the paragraph that has just been read into a block.
func (p *parser) block(pp *paraProps) (gofastcore.Block, bool) {
	st := pp.style
	outline, numID, ilvl, kind := pp.outline, pp.numID, pp.ilvl, roleNone
	if st != nil {
		if outline < 0 {
			outline = st.outline
		}
		if numID < 0 {
			numID = st.numID
			if ilvl < 0 {
				ilvl = st.ilvl
			}
		}
		kind = st.role
	}
	// The text was cleaned as it was read; the builder trims it, but code
	// keeps its indentation.
	text, spans, display := p.para.bt.Finish()
	if text == "" {
		// An empty paragraph is spacing. A numbered one still counts in
		// its list, as it does in Word. In a table cell its label is the
		// cell's text, as Word shows it: a column numbered with nothing
		// else in it is a column of numbers (go-fast-rtf gives it so).
		if numID > 0 {
			marker, ordered, listed := p.label(pp, numID, ilvl)
			if p.cell != nil && listed && marker != "" && p.r.text.Take(len(marker)) {
				return gofastcore.Block{Kind: gofastcore.KindListItem, Ordered: ordered, Marker: marker, Level: 1}, true
			}
		}
		return gofastcore.Block{}, false
	}
	// Every paragraph is counted here, wherever it stands: in the body,
	// a table cell, a note, a header, a text box. A paragraph the
	// document has no room for ends the reading; what was read is kept.
	// One address may be linked to any number of times: it counts
	// against the text the document may hold each time it is written.
	cost := len(text)
	if p.cell == nil {
		cost += gofastcore.BlockCost // a block; a cell's paragraphs are charged with its table
	}
	for _, sp := range spans {
		cost += len(sp.Href)
	}
	if !p.r.text.Take(cost) {
		p.s.Abort(warn.ErrText)
		return gofastcore.Block{}, false
	}

	b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans, Display: display}
	var marker string
	var ordered, listed bool
	if numID > 0 {
		marker, ordered, listed = p.label(pp, numID, ilvl)
	}
	switch {
	case kind == roleTitle:
		b.Kind, b.Level = gofastcore.KindHeading, 1
		b.Attrs = map[string]string{gofastcore.AttrStyle: gofastcore.StyleTitle}
	case kind == roleSubtitle:
		b.Kind, b.Level = gofastcore.KindHeading, 2
		b.Attrs = map[string]string{gofastcore.AttrStyle: gofastcore.StyleSubtitle}
	case outline >= 0 && outline < 9:
		b.Kind, b.Level = gofastcore.KindHeading, uint8(outline)+1
		if b.Level > 6 {
			// The model has six heading levels; Word has nine.
			b.Attrs = map[string]string{gofastcore.AttrLevel: strconv.Itoa(int(b.Level))}
			p.r.clamped++
			b.Level = 6
		}
		b.Marker = marker // a numbered heading keeps its number
	case listed:
		b.Kind, b.Ordered, b.Marker = gofastcore.KindListItem, ordered, marker
		b.Level = 1
		switch {
		case ilvl > 0:
			b.Level = uint8(ilvl) + 1
		case st != nil && st.nested > 0:
			b.Level = st.nested
		}
	case kind == roleQuote:
		b.Kind, b.Level = gofastcore.KindQuote, 1
	case p.para.verbatim:
		b.Kind = gofastcore.KindCode
	}
	return b, true
}

// label advances the paragraph's list and returns its label. A paragraph
// in a cell merged into the cell above it (w:vMerge continue) is neither
// numbered nor counted, as Word shows the column: its text is the merged
// cell's, under the label of the cell that starts it.
func (p *parser) label(pp *paraProps, numID int, ilvl int8) (marker string, ordered, ok bool) {
	if p.cell != nil && p.cell.vMerge == 2 {
		return "", false, false
	}
	level := int(ilvl)
	if level < 0 {
		// The level is not written on the paragraph: the list says which
		// of its levels belongs to the paragraph's style.
		if level = p.r.numbering.LevelOfStyle(numID, pp.styleID); level < 0 {
			level = 0
		}
	}
	return p.r.num.Next(p.r.numbering, numID, level)
}

// run reads w:r into the current paragraph's text. deleted says the run is
// inside a tracked deletion, where the text is in w:delText.
func (p *parser) run(deleted bool) {
	s := &p.s
	hung := len(p.after)
	// The run's state is kept in p.runs, not on the heap of its own: a
	// ruby's runs, read inside it, may move it, so it is found by index.
	p.runs = append(p.runs, runState{})
	i := len(p.runs) - 1
	outerRun := p.cur
	p.cur = i + 1
	depth := s.Depth()
	for {
		at := s.Offset()
		k := s.Next()
		if isMarkup(k) {
			k = p.pastMarkup(k)
		}
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		if transparent, skip := p.wrapper(); transparent {
			continue
		} else if skip {
			s.Skip()
			continue
		}
		if s.Space() != ns.Word {
			s.Skip()
			continue
		}
		switch string(s.Local()) {
		case "rPr":
			readRunProps(s, &p.runs[i].direct)
		case "t":
			p.r.explicitPage = false // text since the page began
			if deleted || p.inCode() {
				s.Skip()
				continue
			}
			p.runText(p.runFont(&p.runs[i].direct))
		case "delText":
			if deleted && !p.inCode() {
				p.runText(p.runFont(&p.runs[i].direct))
			} else {
				s.Skip()
			}
		case "tab", "ptab":
			p.write(tabText)
		case "br", "cr":
			if t, _ := s.Attr(ns.Word, "type"); string(t) == "page" {
				p.newPage(true)
			}
			p.lineBreak()
		case "lastRenderedPageBreak":
			p.newPage(false)
		case "noBreakHyphen":
			p.write(noBreakHyphen)
		case "softHyphen":
			p.write(softHyphen)
		case "sym":
			p.symbol()
		case "ruby":
			p.open() // the run's span covers the base and the guide
			if p.rubies >= maxNesting {
				p.plainRuby(deleted)
				break
			}
			p.rubies++
			p.ruby(deleted)
			p.rubies--
		case "footnoteReference":
			p.noteRef(p.r.footnotes, 0)
		case "endnoteReference":
			p.noteRef(p.r.endnotes, 1)
		case "commentReference":
			p.commentRef()
		case "drawing", "pict", "object":
			n0 := len(p.after)
			p.drawing(deleted)
			p.placeAfter(n0, at) // a picture, a line: the element that draws it
		case "fldChar":
			// A field: its code, then what it displays. The code of a
			// HYPERLINK field says where the displayed text leads.
			p.elemAt = at
			p.fieldChar()
		case "ffData":
			// A form field's data, in its fldChar of type begin.
			if n := len(p.fields); n > 0 && p.deep == 0 {
				p.formFieldData(&p.fields[n-1].form)
			} else {
				s.Skip()
			}
		case "instrText", "delInstrText":
			n := len(p.fields)
			switch {
			case n == 0 || !p.fields[n-1].inCode || s.Is(ns.Word, "delInstrText") != deleted:
				s.Skip()
			case p.fields[n-1].cut:
				s.Skip()
			default:
				f := &p.fields[n-1]
				f.code = appendCode(s, f.code)
				cutCode(f)
			}
		default:
			// Marks with no text of their own.
			s.Skip()
		}
	}
	p.cur = outerRun
	rs := &p.runs[i]
	defer func() { p.runs = p.runs[:i] }()
	if !rs.known && len(p.after) == hung {
		return
	}
	p.runFormat(rs)
	// What a hidden run holds is hidden with it: a text box or picture
	// anchored in it. A note it refers to is not: a footnote's or
	// endnote's text is in a part of its own, with formatting of its
	// own, and a comment is shown in the margin whatever it is about.
	// The run hides the reference, not the note.
	if rs.hidden&gofastcore.DisplayHidden != 0 {
		for i := hung; i < len(p.after); i++ {
			if b := &p.after[i]; b.Kind != gofastcore.KindNote && b.Kind != gofastcore.KindFootnote {
				b.SetDisplayWhole(gofastcore.DisplayHidden)
			}
		}
	}
	if rs.bt != nil {
		rs.bt.Close(rs.h)
	}
}

// Text a run writes for an element.
var (
	tabText       = []byte{'\t'}
	noBreakHyphen = []byte("\u2011")
	softHyphen    = []byte("\u00AD")
	rubyOpen      = []byte("\uFF08")
	rubyClose     = []byte("\uFF09")
)

// runFormat works out, once, what a run's formatting means for its text.
// A run that sets nothing of its own has its paragraph's answer. A
// deleted run's text goes to its deletion's note, built apart, and is
// marked there.
func (p *parser) runFormat(rs *runState) {
	if rs.known {
		return
	}
	rs.known = true
	direct := &rs.direct
	hidden := p.para.declared
	var style gofastcore.Style
	href := ""
	if p.r.opts.Spans {
		if href = p.href; href == "" {
			href = p.fieldHref
		}
	}
	if !direct.empty() {
		if c := p.r.styles.char(direct.style); c != nil {
			// Hidden by the character style and by the paragraph's style
			// both is shown: the two cancel. The run's own setting, and
			// the document defaults, are not part of that.
			cancels := direct.has&propVanish == 0 && c.is(propVanish) && p.para.own&propVanish != 0 &&
				!p.r.styles.defaults.is(propVanish)
			direct.under(c)
			if cancels {
				direct.setFlag(propVanish, false)
			}
		}
		if p.r.opts.Spans {
			style = direct.inline()
		}
		direct.under(p.para.base)
		hidden = direct.display()
	}
	rs.hidden = hidden
	if hidden != 0 || style != 0 || href != "" {
		rs.span = gofastcore.Span{Style: style, Href: href, Display: hidden}
	}
}

// fieldLink returns the target of a HYPERLINK field from its code, such as
// HYPERLINK "https://example.org" or HYPERLINK \l "bookmark", or "". typ
// is the field's type (fieldcode.Type): the code of any other field is
// not split.
func (p *parser) fieldLink(code []byte, typ string) string {
	if typ != "HYPERLINK" {
		return "" // the code is split only for a hyperlink
	}
	fields := strings.Fields(string(code))
	if len(fields) < 2 || !strings.EqualFold(fields[0], "HYPERLINK") {
		return ""
	}
	local := false
	for _, f := range fields[1:] {
		switch {
		case f == `\l`:
			local = true
		case strings.HasPrefix(f, `\`):
			// another switch, with or without a value
		case strings.HasPrefix(f, `"`):
			target := p.r.lost.Address(strings.Trim(f, `"`))
			if target == "" {
				continue
			}
			if local {
				return "#" + target
			}
			return target
		}
	}
	return ""
}

// runFont returns the symbol font a run's text is in, from its own
// properties, its character style, its paragraph's style or the
// document's defaults, nearest first; symbol.None for an ordinary font.
func (p *parser) runFont(direct *runProps) symbol.Font {
	if direct.fontSet {
		return direct.font
	}
	if c := p.r.styles.char(direct.style); c != nil && c.fontSet {
		return c.font
	}
	return p.para.base.font
}

// runText appends the content of w:t, in font.
//
// White space at the ends of a text element is dropped unless the element
// asks for it to be kept with xml:space="preserve", which is what Word and
// LibreOffice do. Word writes that attribute whenever a run begins or ends
// with a space, so in its own files nothing is lost by the rule; in a file
// made by another program it reproduces what a reader sees in Word.
func (p *parser) runText(font symbol.Font) {
	s := &p.s
	space, _ := s.Attr(xmlscan.SpaceXML, "space")
	preserve := string(space) == "preserve"
	var outgrown bool
	p.raw, outgrown = p.readText(p.raw[:0], font, preserve)
	if outgrown {
		// The paragraph can never be held: what is left is spent, as
		// taking its text would spend it, and the reading ends.
		p.r.text.Exhaust()
		s.Abort(warn.ErrText)
		return
	}
	t := p.raw
	if font != symbol.None {
		// Text typed in a symbol font: each character is a code of the
		// font ("J" in Wingdings is a smiling face).
		var missing int
		p.symbols, missing = font.Translate(p.symbols[:0], t)
		t = p.symbols
		p.r.unmapped += missing
	}
	if !preserve {
		i, j := 0, len(t)
		for i < j && (t[i] == ' ' || t[i] == '\n' || t[i] == '\t') {
			i++
		}
		for j > i && (t[j-1] == ' ' || t[j-1] == '\n' || t[j-1] == '\t') {
			j--
		}
		t = t[i:j]
	}
	p.write(t)
	// A paragraph is counted when it is complete; one that has by itself
	// outgrown what is left is not read to its end first.
	if n := p.para.bt.Len(); n > 1<<16 && int64(n) > p.r.text.Left() {
		p.s.Abort(warn.ErrText)
	}
}

// readText reads the text of the element whose Start token is current
// onto dst, as xmlscan's AppendText does, unless the paragraph outgrows
// what the document may still hold as the text comes: it then stops
// inside the element and reports outgrown. A text element is not read
// whole before it is measured, whatever its size. What has been read is
// measured, as runText would write it, each time it has doubled once it
// could be too much; a paragraph is measured as runText's own check
// measures it, past 64 KB.
func (p *parser) readText(dst []byte, font symbol.Font, preserve bool) (_ []byte, outgrown bool) {
	s := &p.s
	depth := s.Depth()
	next := 1 << 16 // the length at which what was read is measured next
	for s.Depth() >= depth {
		switch s.Next() {
		case xmlscan.Text:
			dst = append(dst, s.Text()...)
			if len(dst) >= next && int64(len(dst)+p.para.bt.Len()) > p.r.text.Left() {
				if n := p.least(dst, font, preserve); n > 1<<16 && n > p.r.text.Left() {
					return dst, true
				}
				next = 2 * len(dst)
			}
		case xmlscan.EOF:
			return dst, false
		}
	}
	return dst, false
}

// least returns the fewest bytes the paragraph's text can come to once
// raw, the start of a text element's text, has been written to it, and
// the paragraph ended: raw in font, cleaned as the builder cleans it,
// and the paragraph's text so far, without the white space at their ends
// that writing or ending the paragraph may drop, nor a character raw may
// end in the middle of.
func (p *parser) least(raw []byte, font symbol.Font, preserve bool) int64 {
	t := raw
	if font != symbol.None {
		t, _ = font.Translate(nil, t)
	}
	if !preserve {
		t = bytes.Trim(t, " \n\t")
	}
	if !clean.Plain(t) {
		t, _ = clean.Append(nil, t, p.para.bt.Flags)
	}
	t = bytes.TrimFunc(t, unicode.IsSpace)
	before := bytes.TrimLeftFunc(p.para.bt.Text(), unicode.IsSpace)
	return int64(len(before) + len(t) - utf8.UTFMax)
}

// ruby reads w:ruby: text with a pronunciation guide set above it, as in
// Japanese. The base text is followed by the guide in full-width
// parentheses, the usual way to write the pair on one line, so that
// neither is lost. deleted says the ruby is inside a tracked deletion,
// where its runs' text is in w:delText.
func (p *parser) ruby(deleted bool) {
	s := &p.s
	var guide []piece
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			break
		}
		if k != xmlscan.Start || s.Depth() != depth+1 {
			continue
		}
		switch {
		case s.Is(ns.Word, "rt"):
			// The guide comes first in the file and is written after the
			// base: its text is kept, with its runs' spans, until then.
			outer := p.guide
			p.guide = &guide
			p.rubyRuns(deleted)
			p.guide = outer
		case s.Is(ns.Word, "rubyBase"):
			p.rubyRuns(deleted)
		default:
			s.Skip()
		}
	}
	for _, pc := range guide {
		if len(pc.text) > 0 {
			p.write(rubyOpen)
			for _, pc := range guide {
				p.put(pc)
			}
			p.write(rubyClose)
			break
		}
	}
}

// rubyRuns reads the runs inside w:rt or w:rubyBase.
func (p *parser) rubyRuns(deleted bool) {
	s := &p.s
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			return
		}
		if k == xmlscan.Start {
			if s.Is(ns.Word, "r") {
				p.run(deleted)
			} else if transparent, _ := p.wrapper(); !transparent {
				s.Skip()
			}
		}
	}
}

// symbol reads w:sym, a character from a symbol font given by number.
func (p *parser) symbol() {
	s := &p.s
	font, _ := s.Attr(ns.Word, "font")
	char, _ := s.Attr(ns.Word, "char")
	code := 0
	for _, c := range char {
		switch {
		case c >= '0' && c <= '9':
			code = code<<4 | int(c-'0')
		case c >= 'a' && c <= 'f':
			code = code<<4 | int(c-'a'+10)
		case c >= 'A' && c <= 'F':
			code = code<<4 | int(c-'A'+10)
		}
		if code > 0x10FFFF {
			code = 0xFFFD
		}
	}
	r := symbolRune(string(font), rune(code))
	if r == utf8.RuneError {
		p.r.unmapped++
	}
	// Through the same door as all other text, so that what holds for
	// text holds for a character given by number.
	var buf [utf8.UTFMax]byte
	p.write(buf[:utf8.EncodeRune(buf[:], r)])
}

// noteRef handles a reference to a footnote or endnote: the note becomes a
// block after the paragraph, labelled with the number a reader sees.
func (p *parser) noteRef(notes map[int]note, kind int) {
	s := &p.s
	id, ok := intAttr(s, "id")
	custom, has := s.Attr(ns.Word, "customMarkFollows")
	marker := ""
	if !has || !isOn(custom) {
		marker = p.r.noteMark(kind)
	}
	// A note is given once, at its first reference. A file that refers to
	// one note many times does not get it copied each time.
	key := [2]string{"foot", "end"}[kind] + strconv.Itoa(id)
	if n, found := notes[id]; ok && found && (n.text != "" || len(n.rest) > 0) && !p.r.usedNotes[key] {
		p.r.usedNotes[key] = true
		if n.text != "" {
			p.after = append(p.after, gofastcore.Block{Kind: gofastcore.KindFootnote, Marker: marker, Text: n.text, Spans: n.spans, Display: n.hidden, Loc: n.loc})
			p.produced++
		}
		p.after = append(p.after, n.rest...)
	}
}

func (p *parser) commentRef() {
	id, ok := intAttr(&p.s, "id")
	n, found := p.r.comments[id]
	key := "comment" + strconv.Itoa(id)
	if !ok || !found || n.text == "" && len(n.rest) == 0 || p.r.usedNotes[key] {
		return
	}
	p.r.usedNotes[key] = true
	if n.text != "" {
		attrs := map[string]string{gofastcore.AttrNoteType: gofastcore.NoteComment}
		if n.author != "" {
			attrs[gofastcore.AttrAuthor] = n.author
		}
		if n.date != "" {
			attrs[gofastcore.AttrDate] = n.date
		}
		p.after = append(p.after, gofastcore.Block{Kind: gofastcore.KindNote, Text: n.text, Spans: n.spans, Display: n.hidden, Attrs: attrs, Loc: n.loc})
	}
	p.after = append(p.after, n.rest...)
}

// deletion reads w:del inside a paragraph: text removed by a tracked
// change. It is left out of the paragraph and kept as a note after it.
func (p *parser) deletion() {
	s := &p.s
	author, _ := s.Attr(ns.Word, "author")
	date, _ := s.Attr(ns.Word, "date")
	attrs := map[string]string{gofastcore.AttrNoteType: gofastcore.NoteDeletion}
	if a := p.clean(author, clean.Prose); a != "" {
		attrs[gofastcore.AttrAuthor] = a
	}
	if d := p.clean(date, clean.Trim); d != "" {
		attrs[gofastcore.AttrDate] = d
	}
	p.r.deleted++
	// The deleted text is built apart, by a builder of its own.
	para := p.para.bt
	p.para.bt = p.builder()
	p.para.bt.Flags = clean.Ligatures
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		if s.Is(ns.Word, "r") {
			p.run(true)
		} else if transparent, _ := p.wrapper(); !transparent {
			s.Skip()
		}
	}
	// The note keeps what its runs say: their formatting and links, and
	// what the file hides of the removed text.
	text, spans, display := p.para.bt.Finish()
	p.nest--
	p.para.bt = para
	if text != "" {
		p.after = append(p.after, gofastcore.Block{Kind: gofastcore.KindNote, Text: text, Spans: spans, Display: display, Attrs: attrs})
	}
}

// drawing reads w:drawing, w:pict or w:object: a picture, a text box, an
// embedded object. Pictures and the text of text boxes become blocks after
// the paragraph they are anchored in. deleted says the run is in a tracked
// deletion.
//
// Word's Horizontal Line is a legacy shape the file marks as one
// (o:hr="t"). In the main body, outside tables and text boxes, it is a
// thematic break and not a picture. A paragraph that only has a border
// is not one: the file does not say it is a break.
func (p *parser) drawing(deleted bool) {
	s := &p.s
	var alt, target, name string
	oleTarget := "" // the member an embedded object is (o:OLEObject)
	var nameOver int64
	var external, line bool
	object := false // an object linked outside has been counted
	// own is where the drawing links to of its own (a:hlinkClick of
	// wp:docPr or of a shape's or picture's properties, or a VML shape's
	// href), if media.Links: the first given.
	own := ""
	// actions is what its actions that start a program, open a file or
	// run a macro do (dml.ActionLines), once each however many of its
	// elements carry the same: active content, read as text after the
	// drawing's blocks.
	var actions dml.ActionLines
	acted := false
	defer func() {
		switch {
		case len(actions) > 0:
			p.r.actions++
			p.after = append(p.after, actions.Block())
		case acted:
			// None of them names what it runs as text.
			p.r.actions++
			p.r.count(warn.UnreadActions, 1)
		}
	}()
	boxes := len(p.after)
	// The drawing is declared hidden whole by wp:docPr hidden. A part of
	// it is by the element that holds it: a VML shape or group whose
	// style says visibility:hidden, or a shape, group or picture of a
	// drawing whose cNvPr says hidden. hid holds the depths of the
	// elements so declared that are open; what is read inside one of
	// them is hidden.
	unseen, picUnseen, lineUnseen := false, false, false
	var held [4]int
	hid := held[:0] // a drawing in a text box has its own
	hide := func(at int) {
		// The outermost is kept, and no other: an element declared
		// hidden inside it ends before it, and what is read inside
		// either is hidden until it ends. One kept for each would take
		// memory for each level of a file nested deep.
		if len(hid) == 0 {
			hid = append(hid, at)
		}
	}
	mark := func(from int) {
		if len(hid) > 0 {
			for i := from; i < len(p.after); i++ {
				p.after[i].SetDisplayWhole(gofastcore.DisplayHidden)
			}
		}
	}
	// The picture stands where the shape that shows it began, before
	// the text the shape holds (picture). shapes holds the depths of the
	// shapes that are open, and where their blocks begin.
	picAt := boxes
	type open struct{ depth, at int }
	var opened [4]open
	shapes := opened[:0]
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			break
		}
		if k == xmlscan.End {
			for n := len(hid); n > 0 && s.Depth() < hid[n-1]; n-- {
				hid = hid[:n-1]
			}
			for n := len(shapes); n > 0 && s.Depth() < shapes[n-1].depth; n-- {
				shapes = shapes[:n-1]
			}
			continue
		}
		if k != xmlscan.Start {
			continue
		}
		if transparent, skip := p.wrapper(); transparent {
			continue
		} else if skip {
			s.Skip()
			continue
		}
		if isShape(s) {
			shapes = append(shapes, open{depth: s.Depth(), at: len(p.after)})
		}
		switch {
		case s.Is(ns.WordDraw, "docPr"):
			if v, ok := s.Attr(xmlscan.NoSpace, "hidden"); ok && isOn(v) {
				unseen = true
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "name"); ok {
				name, nameOver = clean.Name(string(v)), warn.Over(string(v))
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "descr"); ok && len(v) > 0 {
				alt = p.clean(v, clean.Prose)
			} else if v, ok := s.Attr(xmlscan.NoSpace, "title"); ok && alt == "" {
				alt = p.clean(v, clean.Prose)
			}
		case s.Is(ns.Draw, "hlinkClick"), s.Is(ns.Draw, "hlinkHover"):
			// What clicking the drawing opens. An action that starts a
			// program, opens a file or runs a macro is not a link: what
			// it does is given as text.
			act, _ := s.Attr(xmlscan.NoSpace, "action")
			id, hasID := s.Attr(ns.Rel, "id")
			if dml.StartsProgram(act) {
				acted = true
				p.r.removed += actions.Add(act, p.rels[string(id)].Target)
				continue
			}
			if hasID && s.Is(ns.Draw, "hlinkClick") && own == "" && media.Links(p.r.opts) {
				if rel, found := p.rels[string(id)]; found && rel.External {
					own = rel.Target // cleaned when the relationships were read
				}
			}
		case s.Is(ns.WordShape, "cNvPr"), s.Is(ns.WordGroup, "cNvPr"), s.Is(ns.Picture, "cNvPr"):
			// A shape's or group's own properties (a picture's are one
			// element deeper): hidden says the element is not shown.
			if v, ok := s.Attr(xmlscan.NoSpace, "hidden"); ok && isOn(v) {
				if s.Space() == ns.Picture {
					hide(s.Depth() - 2)
				} else {
					hide(s.Depth() - 1)
				}
			}
		case s.Is(ns.Draw, "blip"):
			embed, ok := s.Attr(ns.Rel, "embed")
			link, linked := s.Attr(ns.Rel, "link")
			p.place(false, embed, link)
			id := embed
			if !ok {
				id, ok = link, linked
			}
			if rel, found := p.rels[string(id)]; ok && found {
				target, external, picUnseen = rel.Target, rel.External, len(hid) > 0
				picAt = boxes
				if n := len(shapes); n > 0 {
					picAt = shapes[n-1].at
				}
			}
		case s.Is(ns.VML, "imagedata"):
			id, _ := s.Attr(ns.Rel, "id")
			href, _ := s.Attr(ns.Rel, "href")
			pict, _ := s.Attr(ns.Rel, "pict")
			relid, _ := s.Attr(ns.Office, "relid")
			p.place(false, id, href, pict, relid)
			if id, ok := s.Attr(ns.Rel, "id"); ok {
				if rel, found := p.rels[string(id)]; found {
					target, external, picUnseen = rel.Target, rel.External, len(hid) > 0
					picAt = boxes
					if n := len(shapes); n > 0 {
						picAt = shapes[n-1].at
					}
				}
			}
			if v, ok := s.Attr(ns.Office, "title"); ok && alt == "" {
				alt = p.clean(v, clean.Prose)
			}
		case s.Is(ns.Office, "OLEObject"), s.Is(ns.Word, "objectLink"):
			// An embedded object, which a LINK field's result may be.
			// It is one place, however many elements name its link.
			id, _ := s.Attr(ns.Rel, "id")
			if rel, ok := p.rels[string(id)]; ok && !rel.External {
				oleTarget = rel.Target
			}
			if object {
				p.places.Named(p.rels, id)
			} else {
				before := p.places.N()
				p.place(true, id)
				object = p.places.N() > before
			}
		case s.Is(ns.VML, "fill"):
			// A VML shape's fill: a picture that fills it is a place.
			p.places.Picture(s, p.rels)
		case s.Is(ns.Office, "signatureline"):
			p.signatureLine()
		case s.Is(ns.VML, "textpath"):
			// WordArt (a watermark is one): the shape's text, a
			// paragraph a line, as go-fast-msbin and go-fast-rtf give it;
			// a line of the header in a header.
			if v, ok := s.Attr(xmlscan.NoSpace, "string"); ok {
				from := len(p.after)
				p.wordArt(v)
				mark(from)
			}
		case s.Is(ns.VML, "group"):
			if v, ok := s.Attr(xmlscan.NoSpace, "style"); ok && vmlHidden(v) {
				hide(s.Depth())
			}
		case s.Is(ns.VML, "shape"), s.Is(ns.VML, "rect"), s.Is(ns.VML, "roundrect"), s.Is(ns.VML, "oval"):
			if v, ok := s.Attr(xmlscan.NoSpace, "alt"); ok && alt == "" {
				alt = p.clean(v, clean.Prose)
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "style"); ok && vmlHidden(v) {
				hide(s.Depth())
			}
			if v, ok := s.Attr(ns.Office, "hr"); ok && vmlOn(v) {
				line, lineUnseen = true, len(hid) > 0
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "href"); ok && own == "" && media.Links(p.r.opts) {
				own = p.r.lost.Address(string(v))
			}
		case s.Is(ns.Word, "txbxContent"):
			// A text box: its paragraphs follow the one it hangs on.
			outerCell := p.cell
			p.cell = nil
			from := len(p.after)
			if p.tables+p.boxes >= maxNesting {
				p.plainBox()
			} else {
				p.boxes++
				p.container(func(b gofastcore.Block) { p.after = append(p.after, b) })
				p.boxes--
			}
			mark(from)
			p.cell = outerCell
		case s.Is(ns.Chart, "chart"), s.Is(ns.ChartEx, "chart"):
			from := len(p.after)
			p.chart(name, nameOver)
			mark(from)
		case s.Is(ns.Diagram, "relIds"):
			from := len(p.after)
			p.diagram()
			mark(from)
		}
	}
	if unseen {
		for i := boxes; i < len(p.after); i++ {
			if !isAttrNote(&p.after[i]) {
				p.after[i].SetDisplayWhole(gofastcore.DisplayHidden)
			}
		}
		picUnseen, lineUnseen = true, true
	}
	if line && p.body && p.tables == 0 && p.cell == nil && p.boxes == 0 {
		p.horizontalLine(deleted, lineUnseen)
		return
	}
	if target == "" || p.r.opts.Images == gofastcore.ImagesNone {
		if target != "" {
			p.r.sawImage = true
		}
		return
	}
	p.produced++
	// Where the picture links to (media.Links): its own link, else the
	// hyperlink or the HYPERLINK field whose result it is in.
	href := own
	if href == "" && media.Links(p.r.opts) {
		if href = p.href; href == "" {
			href = p.fieldHref
		}
	}
	// What a picture says counts as text does: its alternative text, where
	// it links to and, if the picture is not in the file, its address,
	// which like a link's may be given any number of times.
	said := gofastcore.BlockCost + len(alt) + len(href)
	if external {
		said += len(target)
	}
	if !p.r.text.Take(said) {
		p.s.Abort(warn.ErrText)
		return
	}
	if external {
		// A picture that is not in the file: named, not fetched.
		b := gofastcore.Block{
			Kind: gofastcore.KindImage, Text: alt, Image: &gofastcore.Image{Href: href},
			Attrs: map[string]string{"href": target},
		}
		if picUnseen {
			b.SetDisplayWhole(gofastcore.DisplayHidden)
		}
		p.picture(picAt, b)
		return
	}
	b := p.r.imageBlock(target, alt)
	b.Image.Href = href
	if picUnseen {
		b.SetDisplayWhole(gofastcore.DisplayHidden)
	}
	if oleTarget != "" && p.inBody() {
		// The picture of an embedded object: it names the object's
		// document once the objects are handed on (reader.embedded).
		if b.Attrs == nil {
			b.Attrs = map[string]string{}
		}
		b.Attrs[objectAttr] = oleTarget
	}
	p.picture(picAt, b)
}

// objectAttr holds, until the embedded files are handed on, the member an
// object's picture shows; it never reaches the output.
const objectAttr = "\x00object"

// picture puts the picture of a drawing where the blocks of the shape
// that shows it begin (at), before the text the shape holds: a shape
// with a picture and text, such as a VML shape with v:imagedata and a
// v:textbox, or a DrawingML shape filled with a picture with a text
// box, gives the picture first, then the text, as go-fast-odf gives a
// frame's. Shapes beside it in a group keep their order.
func (p *parser) picture(at int, b gofastcore.Block) {
	p.after = append(p.after, gofastcore.Block{})
	copy(p.after[at+1:], p.after[at:])
	p.after[at] = b
}

// signatureAttrs are the attributes of o:signatureline (ECMA-376 Part 4,
// Office's extensions of VML) that hold text: the suggested signer's
// name, title and e-mail address, and the instructions to the signer.
// The others are flags (issignatureline, allowcomments, showsigndate,
// signinginstructionsset), identifiers (id, provid), the address of the
// signature provider (sigprovurl) and its additional XML (addlxml).
var signatureAttrs = [...]string{"suggestedsigner", "suggestedsigner2", "suggestedsigneremail", "signinginstructions"}

// signatureLine reads o:signatureline, whose Start is current: the
// signature line Word draws as a picture of the shape that holds it.
// Each of its values that holds text is a note of type attribute,
// Attrs["attribute"] naming the attribute, after the picture, as
// go-fast-odf gives LibreOffice's loext:signatureline. As every
// attribute note, it has no display reason, and it is given whatever
// Options.Images says.
func (p *parser) signatureLine() {
	s := &p.s
	for _, name := range signatureAttrs {
		v, ok := s.Attr(ns.Office, name)
		if !ok {
			v, ok = s.Attr(xmlscan.NoSpace, name)
		}
		if !ok {
			continue
		}
		text := p.clean(v, clean.Prose)
		if text == "" {
			continue
		}
		if !p.r.text.Take(gofastcore.BlockCost + len(text)) {
			s.Abort(warn.ErrText)
			return
		}
		p.produced++
		p.after = append(p.after, gofastcore.Block{Kind: gofastcore.KindNote, Text: text,
			Attrs: map[string]string{gofastcore.AttrNoteType: gofastcore.NoteAttribute, attrAttribute: "o:" + name}})
	}
	s.Skip()
}

// attrAttribute is the key of Attrs naming the attribute of an attribute
// note, as go-fast-html, go-fast-xml and go-fast-odf name it.
const attrAttribute = "attribute"

// isAttrNote reports whether b is a note of type attribute, which has no
// display reason.
func isAttrNote(b *gofastcore.Block) bool {
	return b.Kind == gofastcore.KindNote && b.Attrs[gofastcore.AttrNoteType] == gofastcore.NoteAttribute
}

// isShape reports whether the current element is a shape of a drawing,
// one that may show a picture and hold text: a VML shape (v:shape,
// v:rect, v:roundrect, v:oval, v:image and their like) or a DrawingML
// shape or picture (wps:wsp, pic:pic).
func isShape(s *xmlscan.Scanner) bool {
	switch s.Space() {
	case ns.VML:
		switch string(s.Local()) {
		case "shape", "rect", "roundrect", "oval", "image", "line", "polyline", "arc", "curve":
			return true
		}
	case ns.WordShape:
		return string(s.Local()) == "wsp"
	case ns.Picture:
		return string(s.Local()) == "pic"
	}
	return false
}

// horizontalLine records Word's Horizontal Line as a thematic break: after
// the paragraph it is in or, if no text has come before it there, before
// the paragraph. One in a tracked deletion is not recorded, since a break
// has no text for a deletion note to hold.
func (p *parser) horizontalLine(deleted, unseen bool) {
	if deleted {
		return
	}
	if !p.r.text.Take(gofastcore.BlockCost) {
		p.s.Abort(warn.ErrText)
		return
	}
	p.produced++
	b := gofastcore.Block{Kind: gofastcore.KindThematicBreak, Origin: gofastcore.OriginNative}
	if unseen {
		b.SetDisplayWhole(gofastcore.DisplayHidden)
	}
	if len(bytes.TrimSpace(p.para.bt.Text())) == 0 && p.para.lead == 0 {
		p.para.lead = len(p.after) + 1
	}
	p.after = append(p.after, b)
}

// vmlOn reads a VML true or false value: t, true, f, false.
func vmlOn(v []byte) bool {
	switch string(v) {
	case "t", "true", "1", "on":
		return true
	}
	return false
}

// vmlHidden reports whether the style attribute of a legacy drawing shape
// says it is not shown (visibility:hidden).
func vmlHidden(style []byte) bool {
	for len(style) > 0 {
		decl := style
		if i := bytes.IndexByte(style, ';'); i >= 0 {
			decl, style = style[:i], style[i+1:]
		} else {
			style = nil
		}
		name, value, ok := bytes.Cut(decl, []byte(":"))
		if ok && bytes.EqualFold(bytes.TrimSpace(name), []byte("visibility")) && bytes.EqualFold(bytes.TrimSpace(value), []byte("hidden")) {
			return true
		}
	}
	return false
}

// cellProps reads w:tcPr.
func (p *parser) cellProps() {
	s := &p.s
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start || s.Depth() != depth+1 || p.cell == nil {
			continue
		}
		switch {
		case s.Is(ns.Word, "gridSpan"):
			if v, ok := intAttr(s, "val"); ok && v > 1 {
				p.cell.span = min(v, 1024)
			}
		case s.Is(ns.Word, "vMerge"):
			p.cell.vMerge = 2
			if v, ok := s.Attr(ns.Word, "val"); ok && string(v) == "restart" {
				p.cell.vMerge = 1
			}
		default:
			s.Skip()
		}
	}
}

// maxColumns is the widest table kept as a table. Word itself stops at 63
// columns.
const maxColumns = 1024

type tableCell struct {
	text   string
	span   int
	vMerge int8
	hidden gofastcore.Display
}

// table reads w:tbl into a table block.
func (p *parser) table(emit func(gofastcore.Block)) {
	s := &p.s
	from := p.at
	page := 0                         // the page it begins on: its first row's
	var rowLocs []gofastcore.Location // each row's place, as rows
	p.tables++
	savedCell, savedRow := p.cell, p.row
	p.cell = nil
	var rows [][]tableCell
	var before []int
	var hiddenRows []int // the rows whose own switch hides them, in order
	headerRows, counting := 0, true
	depth := s.Depth()
	for {
		at := s.Offset()
		k := s.Next()
		if isMarkup(k) {
			k = p.pastMarkup(k)
		}
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		if transparent, skip := p.wrapper(); transparent {
			continue
		} else if skip {
			s.Skip()
			continue
		}
		if !s.Is(ns.Word, "tr") {
			s.Skip()
			continue
		}
		outer := p.firstPage
		p.firstPage = 0
		row, props := p.tableRow()
		rowLoc := p.loc(at)
		if p.inBody() {
			// The page its first paragraph begins on.
			rowLoc.Page = p.firstPage
			if page == 0 {
				page = p.firstPage
			}
		}
		p.firstPage = max(outer, 0)
		if props.deleted {
			p.r.deleted++
			continue
		}
		if counting && props.header {
			headerRows++
		} else {
			counting = false
		}
		if props.hidden {
			hiddenRows = append(hiddenRows, len(rows))
		}
		rows = append(rows, row)
		rowLocs = append(rowLocs, rowLoc)
		before = append(before, props.gridBefore)
	}
	p.cell, p.row = savedCell, savedRow
	p.tables--

	// Lay the cells out on a grid.
	cols := 0
	for i, row := range rows {
		n := before[i]
		for _, c := range row {
			n += c.span
		}
		cols = max(cols, n)
	}
	if len(rows) == 0 || cols == 0 {
		return
	}
	// The table model is a full grid. A file can declare a grid far larger
	// than the cells it holds (one cell said to span a thousand columns,
	// on every row); filling that grid would cost memory out of all
	// proportion to the file. Such a table is written as text instead:
	// every cell is kept, one row to a line.
	cells := 0
	for _, row := range rows {
		cells += len(row)
	}
	if cols > maxColumns || len(rows)*cols > 16*cells+4096 {
		p.r.flattened++
		// Each row is a line: its cells with a tab between, kept as they
		// are (Keep), a cell the file declares not shown in a span with
		// its reasons, which the builder places as it ends the line.
		var bt blocktext.Builder
		for r, row := range rows {
			bt.Reset()
			for i, c := range row {
				if i > 0 {
					bt.AppendString("\t", blocktext.Keep)
				}
				text := strings.ReplaceAll(c.text, "\n", " ")
				if c.hidden != 0 {
					h := bt.Open(gofastcore.Span{Display: c.hidden})
					bt.AppendString(text, blocktext.Keep)
					bt.Close(h)
				} else {
					bt.AppendString(text, blocktext.Keep)
				}
			}
			if text, spans, display := bt.Finish(); text != "" {
				p.produced++
				b := gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Spans: spans, Display: display}
				if _, rowHidden := slices.BinarySearch(hiddenRows, r); rowHidden {
					b.SetDisplayWhole(gofastcore.DisplayHidden)
				}
				emit(b)
			}
		}
		return
	}
	// The table is a block, and each of its cells takes room, filled or
	// not; their text was taken paragraph by paragraph. A table the
	// document has no room for in full keeps the rows that fit, and the
	// reading ends there.
	if fit := warn.FitRows(p.r.text, len(rows), cols); fit < len(rows) {
		p.s.Abort(warn.ErrText)
		if fit == 0 {
			return
		}
		rows, before, rowLocs = rows[:fit], before[:fit], rowLocs[:fit]
		headerRows = min(headerRows, fit)
		n, _ := slices.BinarySearch(hiddenRows, fit)
		hiddenRows = hiddenRows[:n]
	}
	t := &gofastcore.Table{HeaderRows: min(headerRows, len(rows)), Rows: make([][]string, len(rows))}
	var hidden gofastcore.Display
	open := make([]int, cols)          // per column: index in t.Merges of the vertical merge running through it, plus one
	marked := make([]int, cols)        // per column: index in t.Display of the entry of that merge's first cell, plus one
	var joins map[int]*strings.Builder // per merge (index in t.Merges): the text of its first cell and those it covers
	nextHidden := 0                    // index in hiddenRows of the next hidden row
	for r, row := range rows {
		t.Rows[r] = make([]string, cols)
		// A row the file hides is a region of its own, the table's
		// width, as a hidden cell is; its cells' own reasons are then
		// said by it.
		rowHidden := nextHidden < len(hiddenRows) && hiddenRows[nextHidden] == r
		if rowHidden {
			nextHidden++
			t.Display = append(t.Display, gofastcore.DisplayCells{Row: r, Col: 0, RowSpan: 1, ColSpan: cols, Display: gofastcore.DisplayHidden})
			hidden |= gofastcore.DisplayHidden
		}
		col := before[r]
		for _, c := range row {
			if col >= cols {
				break
			}
			if rowHidden {
				// What the cell holds is hidden with its row, wherever
				// its text goes (a merge's first cell above).
				c.hidden |= gofastcore.DisplayHidden
			}
			switch {
			case c.vMerge == 2 && open[col] > 0:
				// A continuation of the cell above.
				m := &t.Merges[open[col]-1]
				m.RowSpan = r - m.Row + 1
				if c.text != "" {
					// The text is appended in a builder of the merge's, so
					// a merge down many rows is not copied again for each.
					top := &t.Rows[m.Row][m.Col]
					j := joins[open[col]-1]
					if j == nil {
						if joins == nil {
							joins = map[int]*strings.Builder{}
						}
						j = &strings.Builder{}
						j.WriteString(*top)
						joins[open[col]-1] = j
					}
					if j.Len() > 0 {
						j.WriteByte('\n')
					}
					j.WriteString(c.text)
					*top = j.String()
					if _, inHidden := slices.BinarySearch(hiddenRows, m.Row); c.hidden != 0 && !inHidden {
						// The text has joined the merge's first cell, and
						// so does what is said of it (unless that cell's
						// row is hidden, which says it already).
						if marked[col] == 0 {
							t.Display = append(t.Display, gofastcore.DisplayCells{Row: m.Row, Col: m.Col, RowSpan: 1, ColSpan: 1})
							marked[col] = len(t.Display)
						}
						t.Display[marked[col]-1].Display |= c.hidden
						hidden |= c.hidden
					}
				}
			default:
				t.Rows[r][col] = c.text
				for k := col; k < col+c.span && k < cols; k++ {
					open[k], marked[k] = 0, 0
				}
				if c.hidden != 0 && c.text != "" && !rowHidden {
					t.Display = append(t.Display, gofastcore.DisplayCells{Row: r, Col: col, RowSpan: 1, ColSpan: 1, Display: c.hidden})
					marked[col] = len(t.Display)
					hidden |= c.hidden
				}
				if c.vMerge == 1 || c.span > 1 {
					t.Merges = append(t.Merges, gofastcore.Merge{Row: r, Col: col, RowSpan: 1, ColSpan: min(c.span, cols-col)})
					if c.vMerge == 1 {
						for k := col; k < col+c.span && k < cols; k++ {
							open[k] = len(t.Merges)
						}
					}
				}
			}
			col += c.span
		}
		// A column this row did not reach ends any merge running through it.
		for k := col; k < cols; k++ {
			open[k], marked[k] = 0, 0
		}
	}
	// A merge of one cell is not a merge.
	kept := t.Merges[:0]
	for _, m := range t.Merges {
		if m.RowSpan > 1 || m.ColSpan > 1 {
			kept = append(kept, m)
		}
	}
	t.Merges = kept
	if len(t.Merges) == 0 {
		t.Merges = nil
	}
	p.produced++
	t.RowLocs = rowLocs
	b := gofastcore.Block{Kind: gofastcore.KindTable, Table: t, Display: hidden, Loc: p.loc(from)}
	if p.inBody() {
		b.Loc.Page = page
	}
	if len(hiddenRows) == len(rows) {
		// Every row is hidden: the reason is the table's whole.
		b.SetDisplayWhole(gofastcore.DisplayHidden)
	}
	emit(b)
}

// tableRow reads w:tr.
func (p *parser) tableRow() ([]tableCell, rowProps) {
	s := &p.s
	var row []tableCell
	var props rowProps
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			return row, props
		}
		if k != xmlscan.Start {
			continue
		}
		if transparent, skip := p.wrapper(); transparent {
			continue
		} else if skip {
			s.Skip()
			continue
		}
		switch {
		case s.Is(ns.Word, "trPr"):
			inner := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= inner {
				if s.Kind() != xmlscan.Start || s.Depth() != inner+1 {
					continue
				}
				switch {
				case s.Is(ns.Word, "tblHeader"):
					v, has := s.Attr(ns.Word, "val")
					props.header = !has || isOn(v)
				case s.Is(ns.Word, "hidden"):
					// The row's own switch (17.4.20). Only the row's
					// w:trPr counts: a table style's is ignored by Word,
					// and w:trPrChange, the row's former properties, is
					// not read at this depth.
					v, has := s.Attr(ns.Word, "val")
					props.hidden = !has || isOn(v)
				case s.Is(ns.Word, "del"):
					props.deleted = true
				case s.Is(ns.Word, "ins"):
					p.r.inserted++
				case s.Is(ns.Word, "gridBefore"):
					if v, ok := intAttr(s, "val"); ok {
						props.gridBefore = min(v, 1024)
					}
				default:
					s.Skip()
				}
			}
		case s.Is(ns.Word, "tc"):
			cell := cellProps{span: 1}
			p.cell = &cell
			p.container(func(b gofastcore.Block) {
				text := flatten([]gofastcore.Block{b})
				if text == "" {
					return
				}
				if cell.hasBlock {
					cell.text = append(cell.text, '\n')
				}
				cell.text = append(cell.text, text...)
				cell.hasBlock = true
				// A cell is text without parts, so it carries a reason as
				// a whole when any of its text does.
				cell.hidden |= b.Display
			})
			p.cell = nil
			row = append(row, tableCell{text: string(cell.text), span: cell.span, vMerge: cell.vMerge, hidden: cell.hidden})
		default:
			s.Skip()
		}
	}
}

// formFieldData reads w:ffData, whose Start is current: the name of a
// legacy form field (w:name) and the entries of a drop-down list
// (w:ddList/w:listEntry).
func (p *parser) formFieldData(f *formData) {
	s := &p.s
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start || s.Space() != ns.Word {
			continue
		}
		switch string(s.Local()) {
		case "name":
			if v, ok := s.Attr(ns.Word, "val"); ok && f.name == "" {
				f.name = p.r.lost.Name(string(v))
			}
		case "listEntry":
			if v, ok := s.Attr(ns.Word, "val"); ok {
				p.choice(f, v)
			}
		case "checkBox":
			f.checkBox = true
		case "default":
			// A check box's state where it says none of its own.
			if f.checkBox {
				v, _ := s.Attr(ns.Word, "val")
				f.checked = f.checked || isOn(v)
			}
		case "checked":
			// Ticked, unless its value says not.
			v, ok := s.Attr(ns.Word, "val")
			f.checked = !ok || isOn(v)
		case "entryMacro", "exitMacro":
			if v, ok := s.Attr(ns.Word, "val"); ok && len(v) > 0 {
				name := p.r.lost.Name(string(v))
				if s.Local()[1] == 'n' {
					f.entryMacro = name
				} else {
					f.exitMacro = name
				}
			}
		}
	}
}

// sdtProps reads w:sdtPr, whose Start is current: a content control's
// title (w:alias) or tag (w:tag), which names it, and the entries of a
// drop-down list or combo box (w:listItem), whose choices note follows
// the block the control stands in.
func (p *parser) sdtProps() {
	s := &p.s
	var f formData
	var tag string
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Space() == ns.Word14 {
			// A check box content control (w14:checkbox): its state.
			switch string(s.Local()) {
			case "checkbox":
				f.checkBox = true
			case "checked":
				v, _ := s.Attr(ns.Word14, "val")
				f.checked = isOn(v)
			}
			continue
		}
		if s.Space() != ns.Word {
			continue
		}
		switch string(s.Local()) {
		case "alias":
			if v, ok := s.Attr(ns.Word, "val"); ok {
				f.name = p.r.lost.Name(string(v))
			}
		case "tag":
			if v, ok := s.Attr(ns.Word, "val"); ok {
				tag = p.r.lost.Name(string(v))
			}
		case "listItem":
			v, ok := s.Attr(ns.Word, "displayText")
			if !ok || len(v) == 0 {
				v, ok = s.Attr(ns.Word, "value")
			}
			if ok {
				p.choice(&f, v)
			}
		}
	}
	if f.name == "" {
		f.name = tag
	}
	if b, ok := f.note(); ok {
		p.after = append(p.after, b)
	}
	if b, ok := f.control(); ok {
		p.after = append(p.after, b)
	}
}

// choice keeps one entry of a drop-down list, cleaned; one with no text
// is not kept, and those past maxChoices are counted.
func (p *parser) choice(f *formData, v []byte) {
	text := p.clean(v, clean.Prose)
	switch {
	case text == "":
	case len(f.choices) >= maxChoices:
		p.r.lost.Add(warn.CapChoices, 1)
	default:
		f.choices = append(f.choices, text)
	}
}

// wordArt adds the text of a WordArt shape (v:textpath string), a
// paragraph for each of its lines, to the blocks that follow the
// paragraph the shape is anchored in.
func (p *parser) wordArt(v []byte) {
	for _, line := range bytes.Split(bytes.ReplaceAll(v, []byte("\r\n"), []byte("\n")), []byte("\n")) {
		text := strings.TrimSpace(p.clean(line, clean.Prose))
		if text == "" {
			continue
		}
		if !p.r.text.Take(gofastcore.BlockCost + len(text)) {
			p.s.Abort(warn.ErrText)
			return
		}
		p.produced++
		p.after = append(p.after, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text})
	}
}

// loc is the place in the part being read of the element that began at
// from and has just ended: its bytes, and the part's name where it is not
// the Path of the document part its blocks go to (the body's is the main
// part; the stored part, where building blocks go, has none).
func (p *parser) loc(from int64) gofastcore.Location {
	l := gofastcore.Location{Offset: from, Length: max(p.s.Offset()-from, 0)}
	pkg := p.r.pkg
	switch base, ok := pkg.FileOffset(p.name); {
	case ok:
		// A part read where it stands in a Flat OPC or Office 2003 file:
		// the place is in the file itself.
		l.Offset += base
	case pkg.OneFile() && !pkg.Flat():
		// A part an Office 2003 file was translated into, made in
		// memory: its bytes are in no file.
		return gofastcore.Location{}
	case pkg.OneFile():
		// A part a Flat OPC file holds in base64: the place is in the
		// part, named.
		l.Path = p.written
	case p.written != p.r.part.Path:
		l.Path = p.written
	}
	if l.Path != "" && !gofastcore.PathOK(l.Path) {
		// A part whose name is no path (gofastcore.PathOK): its bytes
		// cannot be named, and the block has no place.
		return gofastcore.Location{}
	}
	return l
}

// placeAfter gives the blocks added to p.after from index n0 on, that have
// no place of their own (a text box's paragraphs have theirs), the place
// of the element that began at from and has just ended.
func (p *parser) placeAfter(n0 int, from int64) {
	if n0 >= len(p.after) {
		return
	}
	l := p.loc(from)
	for i := n0; i < len(p.after); i++ {
		if b := &p.after[i]; b.Loc.Length == 0 && b.Loc.Offset == 0 {
			b.Loc.Offset, b.Loc.Length, b.Loc.Path = l.Offset, l.Length, l.Path
		}
	}
}

// inBody reports whether the parser reads the body of the document: its
// main part, read into the body part (not a header, a note, or a
// glossary's building blocks).
func (p *parser) inBody() bool {
	return p.name == p.r.main && p.r.part.Kind == gofastcore.PartBody
}

// newPage moves to the next page where Word last broke one: at an
// explicit page break (w:br type="page", w:pageBreakBefore), or at Word's
// mark of where its last layout broke a page (w:lastRenderedPageBreak),
// which follows an explicit break with no text between and begins no
// page of its own then. A paragraph that has no text yet begins on the
// new page.
func (p *parser) newPage(explicit bool) {
	if !p.inBody() {
		return
	}
	r := p.r
	switch {
	case explicit:
		r.page++
		r.explicitPage = true
	case r.explicitPage:
		r.rendered++
		r.explicitPage = false
		return
	default:
		r.rendered++
		r.page++
	}
	if bt := p.para.bt; bt == nil || bt.Len() == 0 {
		p.paraPage = r.page
	}
}
