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
	"github.com/AOShei/go-fast-core/xmlscan"
	"github.com/AOShei/go-fast-ooxml/internal/ns"
	"github.com/AOShei/go-fast-ooxml/internal/opc"
)

// Counts reports whether rel is one input.external_reference counts: a
// relationship to something outside the package that is not a hyperlink.
func Counts(rel opc.Rel) bool {
	return rel.External && !ns.IsRel(rel.Type, ns.RelHyperlink)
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

var scanOptions = &xmlscan.Options{Spaces: ns.Spaces}

// Part returns the number of relationships of the part source that
// count, each once, as Rels does, for a part whose relationships are not
// otherwise needed: they are read with s and not kept.
func Part(pkg *opc.Package, source string, s *xmlscan.Scanner) (int, error) {
	name := opc.RelsName(source)
	if !pkg.Has(name) {
		return 0, nil
	}
	c, err := pkg.Package.Scan(name, s, scanOptions)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	n := 0
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || !s.Is(ns.PackageRels, "Relationship") {
			continue
		}
		if mode, _ := s.Attr(xmlscan.NoSpace, "TargetMode"); string(mode) != "External" {
			continue
		}
		if typ, _ := s.Attr(xmlscan.NoSpace, "Type"); !ns.IsRel(string(typ), ns.RelHyperlink) {
			n++
		}
	}
	return n, s.Err()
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

// isHeld reports whether a place counted in the stretch held named id.
func (p *Places) isHeld(id string) bool {
	for _, h := range p.log[p.held.from:p.held.to] {
		if h == id {
			return true
		}
	}
	return false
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
	p.n, p.log, p.held = 0, p.log[:0], Hold{}
	clear(p.used)
}
