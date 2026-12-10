package opc

import (
	"io"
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
	// Cuts holds the counts of what the scanner's bounds cut (Stats.Cuts):
	// attributes past the most kept of one tag, values, names, namespace
	// declarations and entities cut, elements nested too deep.
	Cuts xmlscan.Stats
	// Malformed: the places that break a rule of XML which the scanner
	// read past, keeping what is written, by rule (Stats.Malformed).
	Malformed xmlscan.Malformed
	// Lenient: the places where the markup around the parts of a file
	// that is one XML file is not well formed, which the index of its
	// elements reads past (xmlindex's Index.Scan).
	Lenient int
}

// CountsOf returns what s has read as U+FFFD, cut, and read past that
// breaks a rule of XML, so far.
func CountsOf(s *xmlscan.Scanner) Counts {
	st := &s.Stats
	return Counts{CharRefs: st.CharRefsReplaced, InvalidUTF8: st.InvalidUTF8, Cuts: xmlscan.Stats{
		AttrsCut: st.AttrsCut, ValuesCut: st.ValuesCut, NamesCut: st.NamesCut,
		BindingsCut: st.BindingsCut, EntitiesCut: st.EntitiesCut, Flattened: st.Flattened,
	}, Malformed: st.Malformed}
}

// indexName is the name what the index of a file that is one XML file
// read of it is counted under: no part's canonical name begins with a
// slash (Canonical drops it).
const indexName = "/"

// CountIndex counts what the index x read of the file itself, around the
// parts (Index.Scan; content: the parts are what is in elements, not the
// elements), in the package's Replaced once it has one.
func (p *Package) CountIndex(x *xmlindex.Index, content bool) {
	st, lenient := x.Scan(content)
	p.index = Counts{CharRefs: st.CharRefsReplaced, InvalidUTF8: st.InvalidUTF8, Cuts: xmlscan.Stats{
		AttrsCut: st.AttrsCut, ValuesCut: st.ValuesCut, NamesCut: st.NamesCut,
		BindingsCut: st.BindingsCut, EntitiesCut: st.EntitiesCut, Flattened: st.Flattened,
	}, Malformed: st.Malformed, Lenient: lenient}
	if p.replaced != nil {
		p.replaced.Add(indexName, p.index)
	}
}

// most returns, for each count, the larger of a and b.
func most(a, b xmlscan.Stats) xmlscan.Stats {
	return xmlscan.Stats{
		AttrsCut: max(a.AttrsCut, b.AttrsCut), ValuesCut: max(a.ValuesCut, b.ValuesCut), NamesCut: max(a.NamesCut, b.NamesCut),
		BindingsCut: max(a.BindingsCut, b.BindingsCut), EntitiesCut: max(a.EntitiesCut, b.EntitiesCut), Flattened: max(a.Flattened, b.Flattened),
	}
}

// SumCuts returns, for each count of what a scanner cut, a and b added.
func SumCuts(a, b xmlscan.Stats) xmlscan.Stats {
	return xmlscan.Stats{
		AttrsCut: a.AttrsCut + b.AttrsCut, ValuesCut: a.ValuesCut + b.ValuesCut, NamesCut: a.NamesCut + b.NamesCut,
		BindingsCut: a.BindingsCut + b.BindingsCut, EntitiesCut: a.EntitiesCut + b.EntitiesCut, Flattened: a.Flattened + b.Flattened,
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
	if r == nil || c.CharRefs <= 0 && c.InvalidUTF8 <= 0 && c.Cuts.Cuts() <= 0 && c.Malformed.Total() <= 0 && c.Lenient <= 0 {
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
	r.n[name] = Counts{CharRefs: max(was.CharRefs, c.CharRefs), InvalidUTF8: max(was.InvalidUTF8, c.InvalidUTF8), Cuts: most(was.Cuts, c.Cuts), Malformed: malformed,
		Lenient: max(was.Lenient, c.Lenient)}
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
		total.Cuts = SumCuts(total.Cuts, c.Cuts)
		total.Malformed.Add(&c.Malformed)
		total.Lenient += c.Lenient
	}
	return total
}

// CountReplaced has the parts' scanners count in r what they read as
// U+FFFD, each part when its closer is closed.
//
// It counts there too what go-fast-core's package read itself breaks of
// the rules of XML: the table of content types and the relationships
// parts, each read by go-fast-core's scanner (Package.SetMalformedFunc);
// and what the index of a file that is one XML file read (CountIndex).
func (p *Package) CountReplaced(r *Replaced) {
	p.replaced = r
	r.Add(indexName, p.index)
	if p.Package != nil {
		p.Package.SetMalformedFunc(func(name string, m xmlscan.Malformed) {
			r.Add(Canonical(name), Counts{Malformed: m})
		})
	}
}

// CountScanned counts what s read as U+FFFD in the part called name, for
// a part a reader opened and scanned itself.
func (p *Package) CountScanned(name string, s *xmlscan.Scanner) {
	p.replaced.Add(Canonical(name), CountsOf(s))
}

// Scan is go-fast-core's Scan, counting what the part's scanner read as
// U+FFFD in the package's Replaced when the closer is closed.
func (p *Package) Scan(name string, s *xmlscan.Scanner, opts *xmlscan.Options) (io.Closer, error) {
	c, err := p.Package.Scan(name, s, opts)
	return p.counted(name, s, c, err)
}

// ScanPart is go-fast-core's ScanPart, counting as Scan does.
func (p *Package) ScanPart(name string, s *xmlscan.Scanner, opts *xmlscan.Options, ahead bool) (io.Closer, error) {
	c, err := p.Package.ScanPart(name, s, opts, ahead)
	return p.counted(name, s, c, err)
}

// ScanChunks is go-fast-core's ScanChunks, counting as Scan does.
func (p *Package) ScanChunks(name string, s *xmlscan.Scanner, opts *xmlscan.Options, ahead bool) (io.Closer, error) {
	c, err := p.Package.ScanChunks(name, s, opts, ahead)
	return p.counted(name, s, c, err)
}

func (p *Package) counted(name string, s *xmlscan.Scanner, c io.Closer, err error) (io.Closer, error) {
	if err != nil || p.replaced == nil {
		return c, err
	}
	return &counted{Closer: c, s: s, replaced: p.replaced, name: Canonical(name)}, nil
}

// counted is a part's closer that counts what its scanner read as U+FFFD
// first.
type counted struct {
	io.Closer
	s        *xmlscan.Scanner
	replaced *Replaced
	name     string
}

func (c *counted) Close() error {
	c.replaced.Add(c.name, CountsOf(c.s))
	return c.Closer.Close()
}
