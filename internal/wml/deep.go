package wml

import (
	"bytes"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/symbol"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// The parts that hold paragraphs are scanned with xmlscan's DeepNames, so
// that the elements nested past the scanner's bound on nesting are read
// as tokens, and the text in them with them, in memory that does not grow
// with their depth. That bound kept the reader's own recursion bounded
// too: tables in cells and text boxes in paragraphs are read by
// container, table and paragraph calling one another, rubies by run and
// ruby, equations by omml. Each is bounded now on its own. Past
// maxNesting tables and text boxes, a table is read by deepTable and a
// text box by plainBox, past maxNesting rubies a ruby by plainRuby, and
// past omml.MaxDepth an equation's element by omml; none of them calls
// back into the readers that recurse, so the reading of one paragraph
// goes no deeper than the bounds allow, however deep the file nests.
// What each reads so is counted (CapTableDepth, CapBoxDepth,
// CapRubyDepth, CapMathDepth).

// bodyOptions scan a part whose paragraphs are read: the main part, a
// header, footer, note or comment part, the glossary.
var bodyOptions = &xmlscan.Options{Spaces: ns.Spaces, DeepNames: true}

// maxNesting bounds the tables and text boxes read inside one another as
// tables and text boxes, and the rubies inside one another.
const maxNesting = warn.MaxNesting

// deepTable reads a table that tables and text boxes nest maxNesting deep,
// whose Start is current, without recursion: the tables, rows and cells in
// it are not read as such, and each paragraph in it, at any depth, is read
// as any paragraph is (paragraph) and given to emit, which a cell around
// it takes as a line of its text, and a text box as a paragraph of its
// own. A row the file deletes is read and left out, and what a row the
// file hides holds is hidden, as table does with them. Its text is
// copied once, into the cell around it, however deep it goes; the tables
// in it are counted, it among them.
func (p *parser) deepTable(emit func(gofastcore.Block)) {
	s := &p.s
	p.tables++ // notes and text boxes wait until the outermost table is out
	defer func() { p.tables-- }()
	tables := int64(1)
	// The depths of the outermost row deleted and of the outermost row
	// hidden that are open, or 0.
	deletedAt, hiddenAt := 0, 0
	row := func(b gofastcore.Block) {
		if deletedAt > 0 {
			return
		}
		if hiddenAt > 0 {
			b.SetDisplayWhole(gofastcore.DisplayHidden)
		}
		emit(b)
	}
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
		if k == xmlscan.End {
			if s.Depth() < deletedAt {
				deletedAt = 0
			}
			if s.Depth() < hiddenAt {
				hiddenAt = 0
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
		if s.Space() != ns.Word {
			s.Skip()
			continue
		}
		switch string(s.Local()) {
		case "p":
			if p.cancelled() {
				p.r.lost.Add(warn.CapTableDepth, tables)
				return
			}
			p.at = at
			p.paragraph(row)
		case "tbl":
			tables++
		case "tr", "tc":
			// Read for what they hold.
		case "trPr":
			// The row is the element around its properties, open at
			// the depth their End leaves.
			deleted, hidden := p.deepRowProps()
			if deleted {
				p.r.deleted++
				if deletedAt == 0 {
					deletedAt = s.Depth()
				}
			}
			if hidden && hiddenAt == 0 {
				hiddenAt = s.Depth()
			}
		case "sectPr":
			p.section()
		case "del", "moveFrom":
			p.r.deleted++
			s.Skip()
		default:
			// Properties of tables, rows and cells, an embedded document
			// (altChunk), marks with no text.
			s.Skip()
		}
	}
	p.r.lost.Add(warn.CapTableDepth, tables)
}

// deepRowProps reads w:trPr, whose Start is current, for deepTable: whether
// the row is deleted (w:del) or hidden (w:hidden), as tableRow reads them;
// an inserted row (w:ins) is counted.
func (p *parser) deepRowProps() (deleted, hidden bool) {
	s := &p.s
	inner := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= inner {
		if s.Kind() != xmlscan.Start || s.Depth() != inner+1 {
			continue
		}
		switch {
		case s.Is(ns.Word, "hidden"):
			v, has := s.Attr(ns.Word, "val")
			hidden = !has || isOn(v)
		case s.Is(ns.Word, "del"):
			deleted = true
		case s.Is(ns.Word, "ins"):
			p.r.inserted++
		default:
			s.Skip()
		}
	}
	return deleted, hidden
}

// plainBox reads a text box that tables and text boxes nest maxNesting
// deep, whose w:txbxContent Start is current, without recursion: each
// paragraph in it, at any depth (in tables and text boxes in it too),
// becomes a paragraph block of plain text after the one the box hangs
// on, as a text box's paragraphs do: the text of its w:t (and m:t), its
// tabs and its breaks, cleaned. Deleted text, the rows of tables the file
// deletes, field codes and properties are not text; formatting, links,
// notes, pictures and what the file hides are not read, but the places of
// pictures are counted. The text boxes in it are counted, it among them.
func (p *parser) plainBox() {
	s := &p.s
	boxes := int64(1)
	defer func() { p.r.lost.Add(warn.CapBoxDepth, boxes) }()
	var line []byte
	from := s.Offset()
	deletedAt := 0 // the depth of the outermost row deleted that is open, or 0
	end := func() bool {
		text := p.clean(line, clean.Prose)
		line = line[:0]
		if text == "" {
			return true
		}
		if !p.r.text.Take(len(text) + gofastcore.BlockCost) {
			s.Abort(warn.ErrText)
			return false
		}
		p.produced++
		p.after = append(p.after, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: text, Loc: p.loc(from)})
		return true
	}
	depth := s.Depth()
	for {
		at := s.Offset()
		k := s.Next()
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			end()
			return
		}
		if k == xmlscan.End {
			if s.Depth() < deletedAt {
				deletedAt = 0
			}
			if s.Is(ns.Word, "p") && !end() {
				return
			}
			continue
		}
		if k != xmlscan.Start {
			continue
		}
		p.places.Picture(s, p.rels)
		if deletedAt > 0 && (s.Is(ns.Word, "t") || s.Is(ns.Math, "t")) {
			s.Skip()
			continue
		}
		switch {
		case s.Is(ns.Word, "p"):
			// A paragraph in a paragraph (in a text box in it) ends the
			// line of the one around it, which goes on after it.
			if !end() {
				return
			}
			from = at
		case s.Is(ns.Word, "t"), s.Is(ns.Math, "t"):
			if line = p.plainText(line); line == nil {
				return
			}
		case s.Is(ns.Word, "tab"), s.Is(ns.Word, "ptab"):
			line = append(line, '\t')
		case s.Is(ns.Word, "br"), s.Is(ns.Word, "cr"):
			line = append(line, '\n')
		case s.Is(ns.Word, "txbxContent"):
			boxes++
		case s.Is(ns.Word, "trPr"):
			// The row is the element around its properties, open at the
			// depth their End leaves.
			if deleted, _ := p.deepRowProps(); deleted {
				p.r.deleted++
				if deletedAt == 0 {
					deletedAt = s.Depth()
				}
			}
		case s.Is(ns.Word, "del"), s.Is(ns.Word, "moveFrom"):
			p.r.deleted++
			s.Skip()
		case s.Is(ns.Word, "delText"), s.Is(ns.Word, "instrText"), s.Is(ns.Word, "delInstrText"),
			s.Is(ns.MC, "Fallback"), bytes.HasSuffix(s.Local(), []byte("Pr")):
			// Not text: deleted text, field codes, what stands in for
			// what alternate content chooses first, and properties.
			s.Skip()
		}
	}
}

// plainText appends the text of the text element whose Start is current
// to line, and reads to its end. It returns nil where the line has
// outgrown what the document may still hold, having ended the reading.
func (p *parser) plainText(line []byte) []byte {
	s := &p.s
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Text {
			continue
		}
		line = append(line, s.Text()...)
		if len(line) > 1<<16 && int64(len(line)) > p.r.text.Left() {
			p.r.text.Exhaust()
			s.Abort(warn.ErrText)
			return nil
		}
	}
	if line == nil {
		line = []byte{}
	}
	return line
}

// plainRuby reads a ruby that rubies nest maxNesting deep, whose Start is
// current, without recursion: the text of the runs in it, at any depth,
// in the order written (each guide before its base), into the run being
// read, as the run's own text, with what the run's text elements say
// (run reads w:t and w:delText so). The rubies in it are counted, it
// among them.
func (p *parser) plainRuby(deleted bool) {
	s := &p.s
	rubies := int64(1)
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || (k == xmlscan.End && s.Depth() < depth) {
			break
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Word, "ruby"):
			rubies++
		case s.Is(ns.Word, "t"):
			if deleted || p.inCode() {
				s.Skip()
				continue
			}
			p.runText(symbol.None)
		case s.Is(ns.Word, "delText"):
			if !deleted || p.inCode() {
				s.Skip()
				continue
			}
			p.runText(symbol.None)
		case s.Is(ns.Word, "tab"), s.Is(ns.Word, "ptab"):
			p.write(tabText)
		case s.Is(ns.Word, "instrText"), s.Is(ns.Word, "delInstrText"), bytes.HasSuffix(s.Local(), []byte("Pr")):
			s.Skip()
		}
	}
	p.r.lost.Add(warn.CapRubyDepth, rubies)
}
