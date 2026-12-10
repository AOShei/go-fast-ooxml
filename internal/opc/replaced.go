package opc

import (
	"sync"

	"github.com/go-fast-docs/go-fast-core/xmlscan"

	"github.com/go-fast-docs/go-fast-ooxml/internal/xmlindex"
)

// Counts is what a scanner read as U+FFFD in a part, what its bounds
// cut, and what it read past that breaks a rule of XML.
type Counts struct {
	// CharRefs: character references to no character XML allows (&#0;,
	// a surrogate, a number past U+10FFFF), xmlscan's
	// Stats.CharRefsReplaced.
	CharRefs int
	// InvalidUTF8: bytes of the text, attribute values and names read
	// that are not part of a UTF-8 character, xmlscan's
	// Stats.InvalidUTF8.
	InvalidUTF8 int
	// Cuts holds the counts of what the scanner's bounds cut, those
	// Stats.Cuts adds up (attributes past the most kept of one tag,
	// values, names, namespace declarations and entities cut, elements
	// nested too deep, and document type declarations, tags, processing
	// instructions and references longer than the token limit), every
	// other count zero.
	Cuts xmlscan.Stats
	// Malformed: the places that break a rule of XML which the scanner
	// read past, keeping what is written, by rule (Stats.Malformed).
	Malformed xmlscan.Malformed
	// Lenient: the places where the markup around the parts of a file
	// that is one XML file is not well formed, which the index of its
	// elements reads past (xmlindex's Index.Scan).
	Lenient int
	// Doctypes: the document type declarations with an internal subset
	// passed over unread: out of place, by the scanner without Markup
	// (xmlscan's Stats.InternalSubsets); in a part read again with Markup
	// after the scanner stopped at one (xmlscan.ErrDTD), each Doctype
	// token with one (xmlscan.InternalSubset); in the table of content types and the
	// relationships parts go-fast-core's opc reads (Package.Doctypes),
	// and in what the index of a file that is one XML file reads
	// (xmlindex's Index.Scan).
	Doctypes int
}

// CountsOf returns what s has read as U+FFFD, cut, and read past that
// breaks a rule of XML, so far.
func CountsOf(s *xmlscan.Scanner) Counts {
	st := &s.Stats
	return Counts{CharRefs: st.CharRefsReplaced, InvalidUTF8: st.InvalidUTF8, Cuts: cutsOf(st), Malformed: st.Malformed, Doctypes: st.InternalSubsets}
}

// cutsOf returns the counts of what st's bounds cut (those Stats.Cuts
// adds up), every other count zero. It gathers them with Stats.AddCuts,
// so that a count of a cut a later go-fast-core adds is carried too.
func cutsOf(st *xmlscan.Stats) xmlscan.Stats {
	var c xmlscan.Stats
	c.AddCuts(st)
	return c
}

// indexName is the name what the index of a file that is one XML file
// read of it is counted under: no part's canonical name begins with a
// slash (Canonical drops it).
const indexName = "/"

// CountIndex counts what the index x read of the file itself, around the
// parts (Index.Scan; content: the parts are what is in elements, not the
// elements), in the package's Replaced once it has one.
func (p *Package) CountIndex(x *xmlindex.Index, content bool) {
	st, lenient, doctypes := x.Scan(content)
	p.index = Counts{CharRefs: st.CharRefsReplaced, InvalidUTF8: st.InvalidUTF8, Cuts: cutsOf(&st), Malformed: st.Malformed, Lenient: lenient, Doctypes: doctypes}
	if p.replaced != nil {
		p.replaced.Add(indexName, p.index)
	}
}

// Replaced counts what the parts' scanners read as U+FFFD. A part counts
// the most any one reading of it met, so a part read twice is counted
// once. It is safe for concurrent use; its zero value is ready.
type Replaced struct {
	mu sync.Mutex
	n  map[string]Counts
}

// Add counts c in the part or section called name.
func (r *Replaced) Add(name string, c Counts) {
	if r == nil || c.CharRefs <= 0 && c.InvalidUTF8 <= 0 && c.Cuts.Cuts() <= 0 && c.Malformed.Total() <= 0 && c.Lenient <= 0 && c.Doctypes <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.n == nil {
		r.n = map[string]Counts{}
	}
	was := r.n[name]
	malformed := was.Malformed
	malformed.Most(&c.Malformed)
	cuts := was.Cuts
	cuts.MostCuts(&c.Cuts)
	r.n[name] = Counts{CharRefs: max(was.CharRefs, c.CharRefs), InvalidUTF8: max(was.InvalidUTF8, c.InvalidUTF8), Cuts: cuts, Malformed: malformed,
		Lenient: max(was.Lenient, c.Lenient), Doctypes: max(was.Doctypes, c.Doctypes)}
}

// Total returns what was counted in all parts.
func (r *Replaced) Total() Counts {
	if r == nil {
		return Counts{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var total Counts
	for _, c := range r.n {
		total.CharRefs += c.CharRefs
		total.InvalidUTF8 += c.InvalidUTF8
		total.Cuts.AddCuts(&c.Cuts)
		total.Malformed.Add(&c.Malformed)
		total.Lenient += c.Lenient
		total.Doctypes += c.Doctypes
	}
	return total
}

// CountReplaced has the parts' scanners count in r what they read as
// U+FFFD, each part when its closer is closed.
//
// It counts there too what go-fast-core's package read itself breaks of
// the rules of XML, and the document type declarations with an internal
// subset it passed over: the table of content types and the
// relationships parts, each read by go-fast-core's scanner
// (Package.SetMalformedFunc, Package.SetDoctypesFunc); and what the index
// of a file that is one XML file read (CountIndex).
func (p *Package) CountReplaced(r *Replaced) {
	p.replaced = r
	r.Add(indexName, p.index)
	if p.Package != nil {
		p.Package.SetMalformedFunc(func(name string, m xmlscan.Malformed) {
			r.Add(Canonical(name), Counts{Malformed: m})
		})
		p.Package.SetDoctypesFunc(func(name string, n int) {
			r.Add(Canonical(name), Counts{Doctypes: n})
		})
	}
}
