package opc

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync/atomic"

	"github.com/go-fast-docs/go-fast-core/opc"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// A reader reads a part with Scan, ScanPart or ScanChunks, without
// xmlscan's Markup: the scanner passes over comments, processing
// instructions and a document type declaration that declares nothing,
// and stops (xmlscan.ErrDTD) at the first declaration before the root
// element if it has an internal subset. Such a part is read again, from
// its start, with Markup (Again), where the declaration is a
// token that the readers pass over, as they pass over the comments and
// processing instructions that are then tokens too: nothing it declares
// is read, no entity is expanded but the five of XML (Resolve is nil)
// and nothing is fetched. A reference to an entity it declares is kept
// as written and counted as one to an entity not declared
// (xmlscan.RuleEntity). A declaration out of place, inside the root
// element or after another, the scanner without Markup passes over
// itself and reads on (xmlscan's Stats.InternalSubsets counts those with
// an internal subset). Each declaration with an internal subset is
// counted once in the part's Counts.Doctypes, which the document reports with
// input.repaired in the words of xmlscan.InternalSubsetMessage, as
// go-fast-core's opc reports those of the parts it reads itself.
//
// Every other part is read as before, by the same reading: Markup would
// read some of them otherwise (go-fast-core's README, XML scanner, "A
// document type declaration that declares anything").

// reading is the closer Scan, ScanPart and ScanChunks return: the part,
// how it was opened, and the scanner reading it.
type reading struct {
	p     *Package
	name  string
	s     *xmlscan.Scanner
	opts  *xmlscan.Options
	how   uint8 // whole (Scan), large (ScanPart) or inChunks (ScanChunks)
	ahead bool
	rc    io.ReadCloser

	markup bool  // read with Markup (Again)
	marks  marks // of a reading with Markup: what it counts that one without does not
}

const (
	whole uint8 = iota
	large
	inChunks
)

// Scan is go-fast-core's Scan, counting what the part's scanner read as
// U+FFFD, cut and read past, in the package's Replaced when the closer is
// closed; the part can be read again with Markup (Again).
func (p *Package) Scan(name string, s *xmlscan.Scanner, opts *xmlscan.Options) (io.Closer, error) {
	return p.reading(&reading{p: p, name: name, s: s, opts: opts, how: whole})
}

// ScanPart is go-fast-core's ScanPart, counting as Scan does.
func (p *Package) ScanPart(name string, s *xmlscan.Scanner, opts *xmlscan.Options, ahead bool) (io.Closer, error) {
	return p.reading(&reading{p: p, name: name, s: s, opts: opts, how: large, ahead: ahead})
}

// ScanChunks is go-fast-core's ScanChunks, counting as Scan does.
func (p *Package) ScanChunks(name string, s *xmlscan.Scanner, opts *xmlscan.Options, ahead bool) (io.Closer, error) {
	return p.reading(&reading{p: p, name: name, s: s, opts: opts, how: inChunks, ahead: ahead})
}

func (p *Package) reading(r *reading) (io.Closer, error) {
	if markupAlways.Load() {
		r.markup = true
		r.marks, _ = p.countMarks(r.name, r.opts)
	}
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

// open opens the part as go-fast-core's Scan, ScanPart or ScanChunks
// does, and has the scanner read it.
func (r *reading) open() error {
	opts := r.opts
	if r.markup {
		opts = withMarkup(opts)
	}
	var err error
	switch r.how {
	case whole:
		r.rc, err = r.p.Package.Open(r.name)
		opts = r.p.Window(r.name, opts)
	case large:
		r.rc, err = r.p.Package.OpenPart(r.name, r.ahead)
		opts = r.p.Window(r.name, opts)
	default:
		r.rc, err = r.p.Package.Chunks(r.name, r.ahead)
		opts = r.p.Options(r.name, opts)
	}
	if err != nil {
		return err
	}
	r.s.Reset(r.rc, opts)
	return nil
}

// withMarkup returns a copy of opts with Markup set.
func withMarkup(opts *xmlscan.Options) *xmlscan.Options {
	var o xmlscan.Options
	if opts != nil {
		o = *opts
	}
	o.Markup = true
	return &o
}

// Close counts what the scanner read, as U+FFFD, cut and read past,
// hands the scanner's window back and closes the part.
func (r *reading) Close() error {
	if r.p.replaced != nil {
		c := CountsOf(r.s)
		if r.markup {
			doctypes, invalid := r.marks.upTo(r.s.Offset())
			c.Doctypes += doctypes
			c.InvalidUTF8 = max(c.InvalidUTF8-invalid, 0)
		}
		r.p.replaced.Add(Canonical(r.name), c)
	}
	r.s.Release()
	return r.rc.Close()
}

// Again reads the part c reads (a closer of Scan, ScanPart or
// ScanChunks) again, from its start, with Markup, if the scanner stopped
// at a document type declaration (xmlscan.ErrDTD): the first, before the
// root element, with an internal subset, before which the scanner gives
// no token but white space. It reports whether it did: the reader then
// reads the part as it read it the first time, passing over the Comment,
// PI and Doctype tokens, from the state it began in, which nothing has
// changed. The bytes the reading that stopped took from the decompression
// budget are given back (go-fast-core's Charged and Refund): the part is
// charged for the reading that is kept.
func (p *Package) Again(c io.Closer) bool {
	r, ok := c.(*reading)
	if !ok || r.markup || !errors.Is(r.s.Err(), xmlscan.ErrDTD) {
		return false
	}
	m, first := p.countMarks(r.name, r.opts)
	if !first {
		return false
	}
	p.Refund(opc.Charged(r.rc))
	r.s.Release()
	r.rc.Close()
	r.markup, r.marks = true, m
	if err := r.open(); err != nil {
		// Opened once, the part opens again; were it not, the reader
		// is told so as of any part that cannot be read.
		r.rc = io.NopCloser(strings.NewReader(""))
		r.s.Reset(r.rc, nil)
		r.s.Abort(err)
	}
	return true
}

// marks are what a reading with Markup reads and one without does not
// count: the declarations with an internal subset, and the bytes of the
// Comment, PI and Doctype tokens that are part of no character
// (xmlscan's Stats.InvalidUTF8, which without Markup counts none of
// them), each by where its token ends.
type marks struct {
	list []mark
}

type mark struct {
	end      int64
	doctypes int
	invalid  int
}

// maxMarks bounds the marks kept one by one; those past it are added to
// the last, and counted when a reading reaches where the last ends.
const maxMarks = 4096

func (m *marks) add(end int64, doctypes, invalid int) {
	if len(m.list) < maxMarks {
		m.list = append(m.list, mark{end, doctypes, invalid})
		return
	}
	last := &m.list[len(m.list)-1]
	last.end, last.doctypes, last.invalid = end, last.doctypes+doctypes, last.invalid+invalid
}

// upTo returns the declarations and bytes of the marks a reading that
// has read up to off has read.
func (m *marks) upTo(off int64) (doctypes, invalid int) {
	for _, k := range m.list {
		if k.end > off {
			break
		}
		doctypes += k.doctypes
		invalid += k.invalid
	}
	return doctypes, invalid
}

// countMarks reads the part with Markup and returns its marks, and
// whether the declaration a reading without Markup stops at, the first
// with an internal subset if no other comes before it, comes before any
// token but a comment, a processing instruction or white space (first),
// as it must: else the reading did not stop there, and the part is not
// read again. The bytes it takes from the budget are given back.
func (p *Package) countMarks(name string, opts *xmlscan.Options) (m marks, first bool) {
	rc, err := p.Package.Open(name)
	if err != nil {
		return m, false
	}
	var s xmlscan.Scanner
	s.Reset(rc, p.Window(name, withMarkup(opts)))
	given, declared, stopped := false, false, false
	for {
		invalid := s.Stats.InvalidUTF8
		k := s.Next()
		if k == xmlscan.EOF {
			break
		}
		switch k {
		case xmlscan.Comment, xmlscan.PI:
			if n := s.Stats.InvalidUTF8 - invalid; n > 0 {
				_, end := s.Span()
				m.add(end, 0, n)
			}
		case xmlscan.Doctype:
			subset := xmlscan.InternalSubset(s.Text())
			if !stopped && !declared && subset {
				// Where a reading without Markup stops.
				stopped, first = true, !given
			}
			declared = true
			n, d := s.Stats.InvalidUTF8-invalid, 0
			if subset {
				d = 1
			}
			if n > 0 || d > 0 {
				_, end := s.Span()
				m.add(end, d, n)
			}
		case xmlscan.Text:
			// White space before the root element is given as text;
			// nothing reads it.
			given = given || s.Depth() > 0 || len(bytes.Trim(s.Text(), " \t\r\n")) > 0
		default:
			given = true
		}
	}
	p.Refund(opc.Charged(rc))
	s.Release()
	rc.Close()
	return m, first
}

// markupAlways has every part read with Markup from its start, as Again
// reads one, for the tests that hold that a part reads the same either
// way (MarkupAlways).
var markupAlways atomic.Bool

// MarkupAlways has every part read with Markup from its start (on), or
// read as it is (off), and returns the setting it replaced. It is for
// tests.
func MarkupAlways(on bool) bool { return markupAlways.Swap(on) }
