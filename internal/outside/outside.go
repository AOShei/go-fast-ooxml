// Package outside counts what input.external_reference counts: the places
// in a document that refer outside it. As in every go-fast library, each
// picture, object, field or action that refers outside the document is
// one place, and each reference of the package itself (an attached
// template, a data source, a link to another workbook) is one. The same
// address used in two places counts twice.
//
// A part names what it refers to by relationships. A relationship that
// counts (Counts) is one place for each element of the part's content
// that names it, and one place if no element read names it: a
// reference of the part itself, or one in content that is not read
// element by element.
package outside

import (
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
)

// Counts reports whether rel is one input.external_reference counts: a
// relationship to something outside the package that is not a hyperlink.
// One with no target (an empty or missing Target, as Excel's pivot cache
// definitions of 64450.xlsx have) refers to nothing, and does not count.
func Counts(rel opc.Rel) bool {
	return rel.External && rel.Target != "" && !ns.IsRel(rel.Type, ns.RelHyperlink)
}

// Rels returns the number of relationships of rels that count, each
// once: the places of a part whose content is not read element by
// element.
func Rels(rels []opc.Rel) int {
	n := 0
	for _, rel := range rels {
		if Counts(rel) {
			n++
		}
	}
	return n
}

// Places counts the places of one part that refer outside the document.
// The zero value is ready to use.
type Places struct {
	n    int
	used map[string]bool // the relationships that counting elements named
	// log holds the relationships each place counted named, in order,
	// and held a stretch of it: those are not counted again (Again).
	log  []string
	held Hold
	// set holds the relationships of a long held stretch, setFor, once
	// looked up, so that each lookup in it is one: content in two forms
	// with many objects would otherwise cost the square of their number.
	set    map[string]struct{}
	setFor Hold
	setOK  bool
}

// Hold is a stretch of what Places counted that is not counted again:
// a form of content read, while another form of the same content is
// read.
type Hold struct{ from, to int }

// Mark returns where the counting is, for Again.
func (p *Places) Mark() int { return len(p.log) }

// Again begins the reading of another form of the content read since
// mark (alternate content, mc:AlternateContent): an element that names a
// relationship a place counted since mark is not counted again. It
// returns the hold it replaces, which Restore puts back when that form
// has been read.
func (p *Places) Again(mark int) Hold {
	prev := p.held
	p.held = Hold{from: mark, to: len(p.log)}
	return prev
}

// Restore puts back the hold that Again replaced.
func (p *Places) Restore(h Hold) { p.held = h }

// shortStretch is the longest held stretch searched entry by entry; a
// longer one is looked up in a set.
const shortStretch = 16

// isHeld reports whether a place counted in the stretch held named id.
func (p *Places) isHeld(id string) bool {
	stretch := p.log[p.held.from:p.held.to]
	if len(stretch) <= shortStretch {
		for _, h := range stretch {
			if h == id {
				return true
			}
		}
		return false
	}
	if !p.setOK || p.setFor != p.held {
		if p.set == nil {
			p.set = make(map[string]struct{}, len(stretch))
		}
		clear(p.set)
		for _, h := range stretch {
			p.set[h] = struct{}{}
		}
		p.setFor, p.setOK = p.held, true
	}
	_, held := p.set[id]
	return held
}

// Use notes one element of the part's content that names, in its
// attributes, the relationships ids of rels. The element is one place if
// any of them counts, however many do. It reports whether it was.
//
// An element that names a relationship counted in the stretch Again
// holds is the same content in another form: it is not counted, and
// Use reports false.
func (p *Places) Use(rels map[string]opc.Rel, ids ...[]byte) bool {
	place, again := false, false
	from := len(p.log)
	for _, id := range ids {
		if len(id) == 0 {
			continue
		}
		rel, found := rels[string(id)]
		if !found || !Counts(rel) {
			continue
		}
		place = true
		again = again || p.isHeld(rel.ID)
		p.log = append(p.log, rel.ID)
		if !p.used[rel.ID] {
			if p.used == nil {
				p.used = map[string]bool{}
			}
			p.used[rel.ID] = true
		}
	}
	if again {
		p.log = p.log[:from]
		return false
	}
	if place {
		p.n++
	}
	return place
}

// Named notes relationships that elements of the part name without
// being places of their own: one that a place counted names it too.
func (p *Places) Named(rels map[string]opc.Rel, ids ...[]byte) {
	for _, id := range ids {
		if rel, found := rels[string(id)]; found && Counts(rel) && !p.used[rel.ID] {
			if p.used == nil {
				p.used = map[string]bool{}
			}
			p.used[rel.ID] = true
		}
	}
}

// Picture notes the current element as Use does if it is a picture or
// a fill's picture that names relationships: a:blip (r:embed, r:link),
// v:fill (r:id, o:relid) or v:imagedata (r:id, r:href, r:pict,
// o:relid). It reports whether the element is one of those.
func (p *Places) Picture(s *xmlscan.Scanner, rels map[string]opc.Rel) bool {
	switch {
	case s.Is(ns.Draw, "blip"):
		embed, _ := s.Attr(ns.Rel, "embed")
		link, _ := s.Attr(ns.Rel, "link")
		p.Use(rels, embed, link)
	case s.Is(ns.VML, "fill"):
		id, _ := s.Attr(ns.Rel, "id")
		relid, _ := s.Attr(ns.Office, "relid")
		p.Use(rels, id, relid)
	case s.Is(ns.VML, "imagedata"):
		id, _ := s.Attr(ns.Rel, "id")
		href, _ := s.Attr(ns.Rel, "href")
		pict, _ := s.Attr(ns.Rel, "pict")
		relid, _ := s.Attr(ns.Office, "relid")
		p.Use(rels, id, href, pict, relid)
	default:
		return false
	}
	return true
}

// Skip reads to the end of the element whose Start is current, as the
// scanner's Skip does, and notes each picture in it (Picture): the fill
// of a shape or of a background, which the reader does not otherwise
// read, is a place where it is. With no relationship that counts (rels
// empty) it is the scanner's Skip.
func (p *Places) Skip(s *xmlscan.Scanner, rels map[string]opc.Rel) {
	if len(rels) == 0 {
		s.Skip()
		return
	}
	depth := s.Depth()
	if s.Kind() == xmlscan.Start {
		p.Picture(s, rels)
	}
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() == xmlscan.Start {
			p.Picture(s, rels)
		}
	}
}

// N returns the places counted so far by Use.
func (p *Places) N() int { return p.n }

// Total returns the places of the part: those Use counted, and each
// relationship of rels that counts and that no element named.
func (p *Places) Total(rels map[string]opc.Rel) int {
	n := p.n
	for id, rel := range rels {
		if Counts(rel) && !p.used[id] {
			n++
		}
	}
	return n
}

// Reset makes p ready for another part.
func (p *Places) Reset() {
	p.n, p.log, p.held, p.setOK = 0, p.log[:0], Hold{}, false
	clear(p.used)
}
