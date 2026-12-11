// Package omml writes Office Math (OMML), the equations of Word and
// PowerPoint, in UnicodeMath: the linear form Word itself shows when an
// equation is switched to "linear" (Unicode Technical Note 28). A fraction
// is a/b, an exponent x^2, a square root √x, a sum ∑_(i=1)^n▒x_i. Every
// character the equation holds is kept, in order; what is added are the
// operators and brackets that say how the characters are laid out.
//
// Where a part of a structure is more than one symbol it is put in
// parentheses, which UnicodeMath takes away again when it lays the
// equation out: x^(n+1), (a+b)/c.
package omml

import (
	"bytes"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
)

// Linear appends the linear form of the math element whose start tag is
// current (m:oMathPara, m:oMath, or any part of one) to dst, and reads the
// scanner to the element's end. The equations of an m:oMathPara are on
// lines of their own.
func Linear(s *xmlscan.Scanner, dst []byte) []byte {
	w := writer{s: s, base: s.Depth()}
	return append(dst, w.element()...)
}

// MaxDepth bounds the elements of an equation read as its structure, so
// that reading one does not recurse without end: an element inside
// MaxDepth or more of the equation's elements, the equation's own
// included, is read with all it holds as the text of its runs (plain),
// without a structure. A scanner's own bound on nesting
// (xmlscan.DefaultMaxDepth, the same) keeps an equation it reads within
// this one; one that gives elements past it (xmlscan.Options.DeepNames)
// does not.
const MaxDepth = xmlscan.DefaultMaxDepth

// LinearFlat is Linear, and also returns how many elements inside MaxDepth
// or more of the equation's elements were read as the text of their runs.
func LinearFlat(s *xmlscan.Scanner, dst []byte) ([]byte, int) {
	w := writer{s: s, base: s.Depth()}
	dst = append(dst, w.element()...)
	return dst, w.flat
}

// LinearUnits is Linear, and also returns how many characters PowerPoint
// counts the equation as in a shape's text, where a comment anchored to a
// range of the text counts positions ([MS-ODRAWXML] CT_TextCharRangeMoniker).
// PowerPoint keeps an equation built up: each structure (a fraction, a
// script, a delimiter, an n-ary operator) is a start character, its
// arguments with a separator between each two, and an end character
// (U+FDD0, U+FDEE, U+FDEF), and the text of its runs in UTF-16 code
// units. The operator of an n-ary and the brackets of a delimiter are
// properties and are not counted. That this is so was found by
// reproducing the length and hash PowerPoint 365 stored for a shape
// holding a power, a delimiter, a sum and a fraction; for the other
// structures the same rule is applied, unconfirmed.
func LinearUnits(s *xmlscan.Scanner, dst []byte) ([]byte, int) {
	w := writer{s: s, base: s.Depth()}
	dst = append(dst, w.element()...)
	return dst, w.units
}

type writer struct {
	s *xmlscan.Scanner
	// units counts the equation as PowerPoint does (LinearUnits).
	units int
	base  int // the scanner's depth at the equation's start tag
	flat  int // elements read past MaxDepth as the text of their runs
}

// text returns the text of a run, and counts it.
func (w *writer) text(b []byte) []byte {
	w.units += utf16Len(b)
	return b
}

// utf16Len returns the length of UTF-8 text in UTF-16 code units.
func utf16Len(b []byte) int {
	n := 0
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		b = b[size:]
		if r >= 0x10000 && r <= utf8.MaxRune {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// element returns the linear form of the element whose start tag is
// current, having read to its end.
func (w *writer) element() string {
	if w.s.Depth()-w.base >= MaxDepth {
		return w.plain()
	}
	return w.structure()
}

// plain returns the text of the runs in the element whose start tag is
// current, at any depth, in the order written, having read to its end
// without recursion: an element inside MaxDepth of the equation's.
func (w *writer) plain() string {
	s := w.s
	if skipped(s) {
		s.Skip()
		return ""
	}
	w.flat++
	switch {
	case s.Is(ns.Math, "t"), s.Is(ns.Word, "t"):
		return string(w.text(s.AppendText(nil)))
	}
	var b []byte
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		switch {
		case k != xmlscan.Start:
		case skipped(s):
			s.Skip()
		case s.Is(ns.Math, "t"), s.Is(ns.Word, "t"):
			n := len(b)
			b = s.AppendText(b)
			w.text(b[n:])
		}
	}
	return string(b)
}

// structure returns the linear form of the element whose start tag is
// current, having read to its end.
func (w *writer) structure() string {
	s := w.s
	switch s.Space() {
	case ns.Math:
		switch string(s.Local()) {
		case "oMathPara":
			return w.lines()
		case "r":
			return w.run()
		case "t":
			return string(w.text(s.AppendText(nil)))
		case "phant":
			// A structure of one argument.
			w.units += 2
			return w.content()
		case "f":
			return w.fraction()
		case "sSup", "sSub", "sSubSup", "sPre":
			return w.script(string(s.Local()))
		case "rad":
			return w.radical()
		case "nary":
			return w.nary()
		case "d":
			return w.delimiter()
		case "func":
			p := w.parts(false, "fName", "e")
			return p.rest(p.one("fName") + "\u2061" + group(p.one("e")))
		case "acc":
			p := w.parts(false, "e")
			return p.rest(base(p.one("e")) + p.prop("chr", "\u0302"))
		case "bar":
			p := w.parts(false, "e")
			if p.prop("pos", "bot") == "top" {
				return p.rest("¯" + group(p.one("e")))
			}
			return p.rest("▁" + group(p.one("e")))
		case "box":
			p := w.parts(false, "e")
			return p.rest("□" + group(p.one("e")))
		case "borderBox":
			p := w.parts(false, "e")
			return p.rest("▭" + group(p.one("e")))
		case "groupChr":
			p := w.parts(false, "e")
			return p.rest(p.prop("chr", "⏟") + group(p.one("e")))
		case "limLow":
			p := w.parts(false, "e", "lim")
			return p.rest(name(p.one("e")) + "┬" + group(p.one("lim")))
		case "limUpp":
			p := w.parts(false, "e", "lim")
			return p.rest(name(p.one("e")) + "┴" + group(p.one("lim")))
		case "m":
			return w.matrix()
		case "eqArr":
			p := w.parts(true, "e")
			return p.rest("█(" + strings.Join(p.all("e"), "@") + ")")
		}
		if strings.HasSuffix(string(s.Local()), "Pr") {
			s.Skip()
			return ""
		}
		// m:oMath, m:e, m:num, m:phant and the like: their content.
		return w.content()
	case ns.Word:
		switch string(s.Local()) {
		case "t":
			return string(w.text(s.AppendText(nil)))
		case "r", "ins", "sdt", "sdtContent", "smartTag", "customXml", "hyperlink":
			return w.content()
		}
	case ns.MC:
		return w.content()
	}
	// An element of another vocabulary, or one Word does not put in an
	// equation: the text of the runs in it, unless it is a property or
	// deleted text.
	if skipped(s) {
		s.Skip()
		return ""
	}
	return w.content()
}

// skipped reports whether the element whose Start is current holds no
// text of the equation: properties (m:rPr, w:rPr, m:fPr and the like)
// and deleted text (w:del, w:moveFrom, w:delText, w:delInstrText).
func skipped(s *xmlscan.Scanner) bool {
	if bytes.HasSuffix(s.Local(), []byte("Pr")) {
		return true
	}
	if s.Space() != ns.Word {
		return false
	}
	switch string(s.Local()) {
	case "del", "moveFrom", "delText", "delInstrText":
		return true
	}
	return false
}

// content returns the linear form of the children of the current element.
// Where a structure (a script, a fraction) is followed by a letter, a
// digit or a bracket, a space ends it, as Word writes it: x^k a^n, not
// x^ka^n, which is x to the power ka.
func (w *writer) content() string {
	s := w.s
	var sb strings.Builder
	structure := false
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return sb.String()
		}
		if k != xmlscan.Start {
			continue
		}
		run := s.Is(ns.Math, "r") || s.Is(ns.Math, "t") || s.Space() == ns.Word
		delimited := s.Is(ns.Math, "d")
		piece := w.element()
		if piece == "" {
			continue
		}
		if structure && joins(piece) {
			sb.WriteByte(' ')
		}
		sb.WriteString(piece)
		structure = !run && !delimited
	}
}

// joins reports whether text that starts so would be read as part of a
// structure before it.
func joins(piece string) bool {
	r, _ := utf8.DecodeRuneInString(piece)
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '(' || r == '[' || r == '{'
}

// lines returns the equations of m:oMathPara, one to a line.
func (w *writer) lines() string {
	s := w.s
	var lines []string
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return strings.Join(lines, "\n")
		}
		if k != xmlscan.Start {
			continue
		}
		if s.Is(ns.Math, "oMath") {
			lines = append(lines, w.content())
		} else if line := w.element(); line != "" {
			lines = append(lines, line)
		}
	}
}

// run returns the text of m:r. Text marked as ordinary text, not math, is
// quoted, as UnicodeMath writes it.
func (w *writer) run() string {
	s := w.s
	var sb strings.Builder
	normal := false
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Math, "rPr"):
			inner := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= inner {
				if s.Kind() == xmlscan.Start && s.Is(ns.Math, "nor") {
					v, ok := s.Attr(ns.Math, "val")
					normal = !ok || on(v)
				}
			}
		case s.Is(ns.Math, "t"), s.Is(ns.Word, "t"):
			sb.Write(w.text(s.AppendText(nil)))
		case s.Is(ns.Word, "tab"):
			sb.WriteByte('\t')
			w.units++
		case s.Is(ns.Word, "br"):
			sb.WriteByte('\n')
			w.units++
		case skipped(s):
			s.Skip()
		}
		// Any other element: the text in it is read as the run's.
	}
	if normal && sb.Len() > 0 {
		return `"` + sb.String() + `"`
	}
	return sb.String()
}

func on(v []byte) bool {
	switch string(v) {
	case "0", "off", "false":
		return false
	}
	return true
}

// structure is what a structure's children hold: its arguments, by the
// name of their element, in order, its properties, by the name of the
// property's element, and what comes before its first argument that is
// not one of them.
type structure struct {
	args  []arg
	props map[string]string
	lead  string
	next  int // the first of the slots an argument may still fill
}

type arg struct {
	name, text string
	used       bool
}

// parts reads the children of the current structure, and counts the
// structure's characters: a start, a separator between each two of its
// arguments, and an end, so one more than its arguments. A matrix's
// arguments are its cells. slots are the names of the arguments the
// structure has, and multi whether it has any number of each.
func (w *writer) parts(multi bool, slots ...string) structure {
	p, cells := w.args(multi, slots)
	w.units += cells + 1
	return p
}

// args reads the children of the current structure, and returns how
// many arguments it has. slots are in the order of the linear form. What
// is not one of its arguments where it goes (an element of another name,
// a second of one it has one of, one after an argument that comes after
// it, a run directly inside it, a w:r or w:ins) is kept where the file
// has it: with the argument before it, or before
// the structure when no argument comes before it. Each such piece counts
// as an argument, for the space that sets it apart.
func (w *writer) args(multi bool, slots []string) (structure, int) {
	s := w.s
	var p structure
	n := 0
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return p, n
		}
		if k != xmlscan.Start {
			continue
		}
		name := string(s.Local())
		switch {
		case s.Space() != ns.Math:
			// A run, a tracked change or another element of the document
			// around the equation, read as content reads it.
			if text := w.element(); text != "" {
				n++
				p.stray(text)
			}
		case strings.HasSuffix(name, "Pr"):
			p.props = w.props(p.props)
		case name == "mr" && slices.Contains(slots, name):
			// A row of a matrix: its cells.
			row, cells := w.args(true, []string{"e"})
			n += cells
			p.args = append(p.args, arg{name: "mr", text: row.rest(strings.Join(row.all("e"), "&"))})
		case slices.Index(slots, name) >= p.next && (multi || !p.has(name)):
			// One of its arguments, where it goes: not before one that
			// comes after it in the linear form.
			n++
			if !multi {
				p.next = slices.Index(slots, name) + 1
			}
			p.args = append(p.args, arg{name: name, text: w.content()})
		default:
			n++
			p.stray(w.element())
		}
	}
}

// has reports whether the structure has an argument of that name.
func (p *structure) has(name string) bool {
	for i := range p.args {
		if p.args[i].name == name {
			return true
		}
	}
	return false
}

// stray keeps text that is not one of the structure's arguments in the
// file's order: with the argument read before it, else before the
// structure, a space apart.
func (p *structure) stray(text string) {
	if text == "" {
		return
	}
	at := &p.lead
	if len(p.args) > 0 {
		at = &p.args[len(p.args)-1].text
	}
	if *at != "" {
		*at += " "
	}
	*at += text
}

// props reads the properties of a structure: the m:val of each child.
func (w *writer) props(into map[string]string) map[string]string {
	s := w.s
	if into == nil {
		into = map[string]string{}
	}
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start || s.Depth() != depth+1 || s.Space() != ns.Math {
			continue
		}
		name := string(s.Local())
		if v, ok := s.Attr(ns.Math, "val"); ok {
			into[name] = string(v)
		} else if strings.HasSuffix(name, "Hide") {
			into[name] = "1" // a switch with no value is on
		}
	}
	return into
}

// one returns the first argument of that name.
func (p *structure) one(name string) string {
	for i := range p.args {
		if a := &p.args[i]; a.name == name {
			a.used = true
			return a.text
		}
	}
	return ""
}

// all returns every argument of that name.
func (p *structure) all(name string) []string {
	var out []string
	for i := range p.args {
		if a := &p.args[i]; a.name == name {
			a.used = true
			out = append(out, a.text)
		}
	}
	return out
}

// rest returns a structure's linear form, out, after what came before
// its first argument that is not one of its arguments, and followed by
// the arguments it did not take. The file holds their text, and it is
// kept.
func (p *structure) rest(out string) string {
	if p.lead != "" {
		out = p.lead + " " + out
	}
	for _, a := range p.args {
		if !a.used && a.text != "" {
			out += " " + a.text
		}
	}
	return out
}

// prop returns a property, or its default if it is not set. An empty
// value is a value: a delimiter with no opening character.
func (p structure) prop(name, def string) string {
	if v, ok := p.props[name]; ok {
		return v
	}
	return def
}

// flag reports whether a switch is on.
func (p structure) flag(name string) bool {
	v, ok := p.props[name]
	return ok && on([]byte(v))
}

func (w *writer) fraction() string {
	p := w.parts(false, "num", "den")
	num, den := group(p.one("num")), group(p.one("den"))
	switch p.prop("type", "bar") {
	case "noBar":
		return p.rest(num + "¦" + den)
	case "lin":
		return p.rest(num + "∕" + den)
	case "skw":
		return p.rest(num + "⊘" + den)
	}
	return p.rest(num + "/" + den)
}

func (w *writer) script(kind string) string {
	var p structure
	switch kind {
	case "sSup":
		p = w.parts(false, "e", "sup")
	case "sSub":
		p = w.parts(false, "e", "sub")
	case "sPre":
		p = w.parts(false, "sub", "sup", "e")
	default:
		p = w.parts(false, "e", "sub", "sup")
	}
	// An empty script is left out, with its operator.
	scripts := ""
	if kind != "sSup" {
		if sub := p.one("sub"); sub != "" {
			scripts += "_" + group(sub)
		}
	}
	if kind != "sSub" {
		if sup := p.one("sup"); sup != "" {
			scripts += "^" + group(sup)
		}
	}
	e := p.one("e")
	if scripts == "" {
		return p.rest(e)
	}
	if kind == "sPre" {
		// Scripts before the base.
		return p.rest(scripts + base(e))
	}
	return p.rest(base(e) + scripts)
}

func (w *writer) radical() string {
	p := w.parts(false, "deg", "e")
	e := group(p.one("e"))
	deg := p.one("deg")
	switch {
	case p.flag("degHide") || deg == "":
		return p.rest("√" + e)
	case deg == "3":
		return p.rest("∛" + e)
	case deg == "4":
		return p.rest("∜" + e)
	}
	return p.rest("√(" + deg + "&" + p.one("e") + ")")
}

func (w *writer) nary() string {
	p := w.parts(false, "sub", "sup", "e")
	out := p.prop("chr", "∫")
	if sub := p.one("sub"); sub != "" && !p.flag("subHide") {
		out += "_" + group(sub)
	}
	if sup := p.one("sup"); sup != "" && !p.flag("supHide") {
		out += "^" + group(sup)
	}
	return p.rest(out + "▒" + group(p.one("e")))
}

func (w *writer) delimiter() string {
	p := w.parts(true, "e")
	return p.rest(p.prop("begChr", "(") + strings.Join(p.all("e"), p.prop("sepChr", "│")) + p.prop("endChr", ")"))
}

func (w *writer) matrix() string {
	p := w.parts(true, "mr")
	return p.rest("■(" + strings.Join(p.all("mr"), "@") + ")")
}

// group returns an argument as it is written after an operator: as it
// is if it is one symbol, a number or already in brackets, else in
// parentheses.
func group(x string) string {
	if single(x) {
		return x
	}
	return "(" + x + ")"
}

// base is group for what an operator follows.
func base(x string) string { return group(x) }

// name is base for what may be the name of a function (lim, max), which
// UnicodeMath reads as one thing.
func name(x string) string {
	for _, r := range x {
		if !unicode.IsLetter(r) {
			return group(x)
		}
	}
	return x
}

// single reports whether x reads as one thing after an operator.
func single(x string) bool {
	if x == "" || bracketed(x) {
		return true
	}
	symbols, digits := 0, true
	for _, r := range x {
		if unicode.Is(unicode.Mn, r) {
			continue // a combining mark goes with what it follows
		}
		symbols++
		if !unicode.IsDigit(r) && r != '.' {
			digits = false
		}
	}
	return symbols == 1 || digits
}

// bracketed reports whether x is wholly inside one pair of brackets.
func bracketed(x string) bool {
	open, size := utf8.DecodeRuneInString(x)
	closer, ok := pairs[open]
	if !ok {
		return false
	}
	last, lastSize := utf8.DecodeLastRuneInString(x)
	if last != closer || len(x) == size {
		return false
	}
	// The opening bracket must close at the very end.
	depth := 0
	inner := x[:len(x)-lastSize]
	for _, r := range inner {
		switch r {
		case open:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return false
			}
		}
	}
	return depth == 1
}

var pairs = map[rune]rune{'(': ')', '[': ']', '{': '}', '〖': '〗', '⟨': '⟩', '|': '|', '‖': '‖'}
