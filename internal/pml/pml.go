// Package pml reads PowerPoint presentations (PresentationML) into the
// shared document model: one part per slide, with what each shape says as
// headings, paragraphs, list items, tables and pictures, each with the
// place on the slide it was read from.
package pml

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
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

// Config holds the limits that are this format's own.
type Config struct {
	// MaxCells bounds the table cells kept from a presentation, all
	// slides together.
	MaxCells int64
}

// scanOptions read elements nested deeper than the scanner's bound as part
// of their ancestor, counted in the warning of what the scanners' bounds
// cut, and read on past them (xmlscan's FlattenDeep).
var scanOptions = &xmlscan.Options{Spaces: ns.Spaces, FlattenDeep: true}

// presentation is what the slides of a presentation share.
type presentation struct {
	pkg  *opc.Package
	opts *gofastcore.Options
	lost warn.Lost // what the fixed bounds left out of what slides share

	width, height float64 // the size of a slide in points; zero if the file does not say
	// The size of a notes page or handout, in points; zero if not said.
	paperWidth, paperHeight float64
	masters                 [2]string      // the notes master and the handout master, if there are
	first                   int            // the number the first slide shows
	defaults                *dml.ListStyle // the text style under every other
	authorParts             []string       // the parts that name the authors of comments
	// actsRead names the masters, layouts, notes master and handout
	// master whose actions are read at Open, for the stored part
	// (Deck.sheetActions): not given where they are read for slides.
	// Not changed once Open returns.
	actsRead map[string]bool

	maxCells int64
	*shared
}

// shared is what is worked out as the slides need it and kept for the
// slides after: layouts and masters, themes, pictures. All
// of it is a function of the file alone, so which slide asks first makes
// no difference to the result.
type shared struct {
	cells    atomic.Int64 // table cells that may still be kept
	repeated atomic.Int64 // blocks of layouts and masters that may still be repeated on slides
	exceeded atomic.Bool  // the decompression budget ran out

	mu     sync.Mutex
	sheets map[string]*layout
	themes map[string]*themeEntry
	images map[string]*gofastcore.Image

	// What the notes master [0] and the handout master [1] put on every
	// page they make, read once, and the bytes of its text.
	paperOnce  [2]sync.Once
	paper      [2][]gofastcore.Block
	paperFrom  [2][]int8 // the placeholder of each block: header 0, footer 1, none -1
	paperBytes [2]int
	// paperExternal counts the places of the notes master and the
	// handout master that refer outside the file.
	paperExternal [2]int
	// paperNumbered says the notes master's text has a slide-number
	// field, which shows each slide's number (notesNumber).
	paperNumbered bool
	// notesUnread counts what the notes master holds that is not read
	// (pictures, objects, charts, diagrams, clips), by kind, once.
	notesUnread map[string]int
	// notesSheet holds the notes master's placeholders, where the
	// placeholders of a notes page take their places from; nil if it
	// has none.
	notesSheet *layout
	damaged    []string // parts that could not be read in full

	authorOnce sync.Once
	authors    map[string]string
}

func newShared(cells int64) *shared {
	sh := &shared{
		sheets: map[string]*layout{}, themes: map[string]*themeEntry{},
		images: map[string]*gofastcore.Image{},
	}
	sh.cells.Store(cells)
	sh.repeated.Store(maxRepeated)
	return sh
}

type themeEntry struct {
	once   sync.Once
	scheme *theme.Scheme
}

// note records a failure to read a part that slides share.
func (p *presentation) note(name string, err error) {
	switch {
	case err == nil:
	case errors.Is(err, opc.ErrBudget):
		p.exceeded.Store(true)
	default:
		p.mu.Lock()
		p.damaged = append(p.damaged, name)
		p.mu.Unlock()
	}
}

// load reads a part that slides share.
func (p *presentation) load(name string, read func(*xmlscan.Scanner)) {
	if name == "" || !p.pkg.Has(name) || p.exceeded.Load() {
		return
	}
	var s xmlscan.Scanner
	c, err := p.pkg.Scan(name, &s, scanOptions)
	if err != nil {
		p.note(name, err)
		return
	}
	read(&s)
	c.Close()
	p.note(name, s.Err())
}

// theme returns the colours of the theme in the named part.
func (p *presentation) theme(name string) *theme.Scheme {
	if name == "" {
		return nil
	}
	p.mu.Lock()
	e := p.themes[name]
	if e == nil {
		e = &themeEntry{}
		p.themes[name] = e
	}
	p.mu.Unlock()
	e.once.Do(func() {
		p.load(name, func(s *xmlscan.Scanner) { e.scheme = theme.Read(s) })
	})
	return e.scheme
}

// image describes the picture in the named part. Its bytes, if asked
// for, are read once; which of the blocks that show it carries them is
// settled when the slides are put together.
//
// The error is opc.ErrBudget if the picture could not be read within the
// decompression budget.
func (p *presentation) image(name string) (*gofastcore.Image, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	img, ok := p.images[name]
	var err error
	if !ok {
		img, err = media.Image(p.pkg, name, p.opts.Images)
		if err == nil {
			p.images[name] = img // one that was cut short is read again
		}
	}
	return img, err
}

// maxRepeated bounds the blocks that slides take from their layouts and
// masters, all slides together. The text of a master is on every slide
// that uses it, so a small file with a long master and many slides asks
// for a large result; a presentation of any ordinary size is far below
// this.
const maxRepeated = 1 << 20

// slideRef is a slide as the presentation lists it.
type slideRef struct {
	target string // its part; empty if the presentation does not say
}

// maxSlides bounds the slides of a presentation that are listed at all.
const maxSlides = warn.MaxSlides

// maxSheets bounds the masters and layouts whose actions are read at Open
// (Deck.sheetActions); those past it, as those a damaged file names
// nowhere else, have their actions given on the slides that show them.
const maxSheets = maxSlides

// Deck is a presentation opened for reading a slide at a time. The list
// of slides and the presentation's own settings are read when it is
// opened; layouts, masters and whatever else slides share are read when
// a slide first needs them.
type Deck struct {
	p        *presentation
	refs     []slideRef
	after    int64 // the decompression budget once the presentation part was read
	external int   // links from the presentation to things outside the file
	tags     int   // parts of programmable tags (p:tagLst), which are not read
	pages    sync.Pool
	extra    stored.Source // the VBA project and custom XML data
	lost     warn.Lost     // what the fixed bounds left out of the list of slides
	// outline holds the presentation's sections (p14:sectionLst), its
	// own table of contents: each section's name and its first slide.
	outline []gofastcore.OutlineItem
	// sheetActs is what the actions of the masters, the layouts and the
	// notes and handout masters that start a program, open a file or run
	// a macro do, read as text for the stored part (sheetActions);
	// sheetPrograms counts those actions, sheetNotText those that name
	// nothing as text; sheetRemoved, the control characters taken out of
	// their lines.
	sheetActs                                 []gofastcore.Block
	sheetPrograms, sheetNotText, sheetRemoved int
}

// Outline returns the presentation's sections, each with the number of
// its first slide (0 for a section with none), in their order.
func (d *Deck) Outline() []gofastcore.OutlineItem { return d.outline }

// Open reads the presentation in main. It does not fail: what could not
// be read is reported by Summary, and a presentation with no slides has
// one part that says so.
func Open(pkg *opc.Package, main string, opts *gofastcore.Options, cfg Config) *Deck {
	p := &presentation{pkg: pkg, opts: opts, first: 1, maxCells: cfg.MaxCells, shared: newShared(cfg.MaxCells)}
	d := &Deck{p: p}
	d.pages.New = func() any { return &page{p: p} }

	rels, err := pkg.Rels(main)
	p.note(opc.RelsName(main), err)
	d.extra = stored.Find(pkg, rels)
	byID := make(map[string]opc.Rel, len(rels))
	var slideMasters []string
	for _, rel := range rels {
		byID[rel.ID] = rel
		switch {
		case rel.External:
			if outside.Counts(rel) {
				d.external++
			}
		case ns.IsRel(rel.Type, ns.RelCommentAuthors, ns.RelAuthors):
			p.authorParts = append(p.authorParts, rel.Target)
		case ns.IsRel(rel.Type, ns.RelNotesMaster) && p.masters[0] == "":
			p.masters[0] = rel.Target
		case ns.IsRel(rel.Type, ns.RelHandoutMaster) && p.masters[1] == "":
			p.masters[1] = rel.Target
		case ns.IsRel(rel.Type, ns.RelSlideMaster):
			slideMasters = append(slideMasters, rel.Target)
		}
	}
	d.sheetActions(slideMasters)
	slideOf := map[string]int{} // a slide's id (p:sldId id), its number
	p.load(main, func(s *xmlscan.Scanner) {
		for s.Next() != xmlscan.EOF {
			if s.Kind() != xmlscan.Start {
				continue
			}
			switch {
			case s.Depth() == 1:
				if n, ok := intAttr(s, "firstSlideNum"); ok && n >= 0 && n < 1<<20 {
					p.first = int(n)
				}
			case s.Depth() != 2 && !(s.Depth() == 3 && s.Is(ns.Pres, "sldId")):
				s.Skip()
			case s.Is(ns.Pres, "sldId") && len(d.refs) >= maxSlides:
				d.lost.Add(warn.CapSlides, 1)
			case s.Is(ns.Pres, "sldId"):
				var ref slideRef
				if id, ok := s.Attr(ns.Rel, "id"); ok {
					if rel, found := byID[string(id)]; found && !rel.External {
						ref.target = rel.Target
					}
				}
				if id, ok := s.Attr(xmlscan.NoSpace, "id"); ok {
					if _, dup := slideOf[string(id)]; !dup {
						slideOf[string(id)] = len(d.refs) + 1
					}
				}
				d.refs = append(d.refs, ref)
			case s.Is(ns.Pres, "extLst"):
				d.sections(s, slideOf)
			case s.Is(ns.Pres, "sldSz"):
				cx, ok1 := intAttr(s, "cx")
				cy, ok2 := intAttr(s, "cy")
				if ok1 && ok2 && cx > 0 && cy > 0 && cx < 1<<40 && cy < 1<<40 {
					p.width, p.height = round(float64(cx)/dml.EMU), round(float64(cy)/dml.EMU)
				}
				s.Skip()
			case s.Is(ns.Pres, "notesSz"):
				if cy, ok := intAttr(s, "cy"); ok && cy > 0 && cy < 1<<40 {
					p.paperHeight = round(float64(cy) / dml.EMU)
				}
				if cx, ok := intAttr(s, "cx"); ok && cx > 0 && cx < 1<<40 {
					p.paperWidth = round(float64(cx) / dml.EMU)
				}
				s.Skip()
			case s.Is(ns.Pres, "defaultTextStyle"):
				p.defaults = dml.ReadListStyle(s)
			case s.Is(ns.Pres, "sldIdLst"):
				// Its slides are read as they come.
			default:
				s.Skip()
			}
		}
	})
	// The tags that add-ins and macros store on the presentation, its
	// slides, layouts, masters and shapes are not read. Each list of them
	// is a part of its own, counted by its content type: all of them,
	// whichever slides are read.
	for _, name := range pkg.Names() {
		if strings.EqualFold(pkg.ContentType(name), tagsType) {
			d.tags++
		}
	}
	d.after = pkg.Budget()
	return d
}

// sections reads the presentation's p:extLst, whose Start is current,
// for its sections (p14:sectionLst/p14:section): each section's name,
// and the number of the first of its slides (p14:sldId id) that the
// list of slides has.
func (d *Deck) sections(s *xmlscan.Scanner, slideOf map[string]int) {
	depth := s.Depth()
	var cur *gofastcore.OutlineItem
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start || s.Space() != ns.Pres2010 {
			continue
		}
		switch string(s.Local()) {
		case "section":
			cur = nil
			if len(d.outline) >= maxSections {
				d.lost.Add(warn.CapSections, 1)
				continue
			}
			v, _ := s.Attr(xmlscan.NoSpace, "name")
			title, _ := clean.String(v, clean.Prose)
			d.outline = append(d.outline, gofastcore.OutlineItem{Title: d.lost.Name(title), Level: 1})
			cur = &d.outline[len(d.outline)-1]
		case "sldId":
			if cur == nil || cur.Part != 0 {
				continue
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "id"); ok {
				cur.Part = slideOf[string(v)]
			}
		}
	}
}

// maxSections bounds the sections of a presentation that are read.
const maxSections = warn.MaxSections

// tagsType is the content type of a part of programmable tags.
const tagsType = "application/vnd.openxmlformats-officedocument.presentationml.tags+xml"

// unreadTags is a part of programmable tags, as it is named in
// input.unread_content.
const unreadTags = warn.UnreadTags

// What a notes page holds besides text, as it is named in
// input.unread_content: speaker notes are text with its formatting, and
// their tables; the rest is counted, not read, as go-fast-msbin counts it
// in a .ppt file.
const (
	unreadNotesPicture = warn.UnreadNotesPicture
	unreadNotesChart   = warn.UnreadNotesChart
	unreadNotesDiagram = warn.UnreadNotesDiagram
	unreadNotesObject  = warn.UnreadNotesObject
	unreadNotesMedia   = warn.UnreadNotesMedia
)

// Len returns the number of parts: one for each slide, and one for a
// presentation that has none; then the stored part, if there is one.
func (d *Deck) Len() int {
	if i := d.Stored(); i >= 0 {
		return i + 1
	}
	return max(len(d.refs), 1)
}

// Stored returns the index of the stored part, or -1 if the presentation
// has nothing for one: what it stores and shows on no slide is the code of
// its VBA project and custom XML data.
func (d *Deck) Stored() int {
	if d.extra.Empty() && len(d.sheetActs) == 0 {
		return -1
	}
	return max(len(d.refs), 1)
}

// Noun names the parts of a presentation.
func (d *Deck) Noun() string { return "slides" }

// Begin starts a pass over the presentation: the limits count from here.
func (d *Deck) Begin() {
	d.p.pkg.Restore(d.after)
	d.p.cells.Store(d.p.maxCells)
	d.p.repeated.Store(maxRepeated)
}

// Limited reports whether the decompression budget has run out.
func (d *Deck) Limited() bool { return d.p.exceeded.Load() }

// Read reads the slide with the given index into a part.
func (d *Deck) Read(ctx context.Context, index int) *unit.Result {
	if index == d.Stored() {
		p := stored.NewPart(ctx, index+1)
		d.extra.Properties(p)
		for _, b := range d.sheetActs {
			if !p.Add(b) {
				break
			}
		}
		if d.sheetRemoved > 0 {
			p.Part.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, strconv.Itoa(d.sheetRemoved))
		}
		d.extra.Macros(ctx, d.p.pkg, p)
		d.extra.XML(ctx, d.p.pkg, p)
		d.extra.AfterEnd(d.p.pkg, p)
		res := &unit.Result{}
		res.Limited = p.Finish()
		res.Part, res.Damaged = p.Part, p.Damaged
		res.Unread = p.AddUnread(res.Unread)
		return res
	}
	if len(d.refs) == 0 {
		// A presentation with no slides, which a template may be. A
		// document has at least one part, and this one says it is empty.
		res := &unit.Result{Part: gofastcore.Part{Kind: gofastcore.PartSlide, Number: 1, Width: d.p.width, Height: d.p.height}}
		res.Part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartNoText, "the presentation has no slides")
		res.Part.Finish()
		return res
	}
	pg := d.pages.Get().(*page)
	defer d.pages.Put(pg)
	return pg.slide(ctx, index, d.refs[index])
}

// Summary turns what was found while the slides were read into warnings
// about the presentation.
func (d *Deck) Summary(tallies []*unit.Tally) []gofastcore.Warning {
	var out []gofastcore.Warning
	add := func(severity gofastcore.Severity, code, message string) {
		out = append(out, gofastcore.Warning{Code: code, Severity: severity, Message: message})
	}
	unread := map[string]int{}
	if d.tags > 0 {
		unread[unreadTags] += d.tags
	}
	external, programs := d.external, 0
	d.p.mu.Lock()
	damaged := append([]string(nil), d.p.damaged...)
	// The layouts and masters read, each once, and the notes and
	// handout masters if they were.
	for _, l := range d.p.sheets {
		external += l.external
		programs += l.programs
		for kind, n := range l.unread {
			unread[kind] += n
		}
	}
	d.p.mu.Unlock()
	external += d.p.paperExternal[0] + d.p.paperExternal[1]
	// The notes and handout masters' actions, read once at Open.
	programs += d.sheetPrograms
	if d.sheetNotText > 0 {
		unread[warn.UnreadActions] += d.sheetNotText
	}
	for kind, n := range d.p.notesUnread {
		unread[kind] += n
	}
	for _, t := range tallies {
		for kind, n := range t.Unread {
			unread[kind] += n
		}
		damaged = append(damaged, t.Damaged...)
		external += t.External
		programs += t.Programs
	}
	out = append(out, d.lost.Warnings()...)
	out = append(out, d.p.lost.Warnings()...)
	out = append(out, warn.Package(d.p.pkg)...)
	if w, ok := warn.Active(d.p.pkg.HasContentType(warn.VBAContentType), warn.Actions(programs, unread[warn.UnreadActions])...); ok {
		out = append(out, w)
	}
	if external > 0 {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputExternalReference,
			gofastcore.ExternalReferenceMessage(external, ""))
	}
	if msg := warn.Unread(unread); msg != "" {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputUnreadContent, msg)
	}
	sort.Strings(damaged)
	var names warn.Names
	for _, name := range damaged {
		names.AddOnce(clean.Label(d.p.pkg.Written(name)))
	}
	if msg := names.Message(warn.DamagedOne, warn.DamagedMany); msg != "" {
		add(gofastcore.SeverityWarning, gofastcore.WarnInputStreamDamaged, msg)
	}
	if d.p.exceeded.Load() && len(tallies) == 0 {
		add(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, gofastcore.DecodeLimitMessage("no slide was read"))
	}
	return out
}

// round rounds a length in points to the hundredth, which is finer than
// anything shown and keeps the numbers short.
func round(v float64) float64 {
	if v < 0 {
		return -round(-v)
	}
	return float64(int64(v*100+0.5)) / 100
}

func intAttr(s *xmlscan.Scanner, name string) (int64, bool) {
	v, ok := s.Attr(xmlscan.NoSpace, name)
	if !ok || len(v) == 0 || len(v) > 15 {
		return 0, false
	}
	neg := v[0] == '-'
	if neg {
		v = v[1:]
	}
	if len(v) == 0 {
		return 0, false
	}
	var n int64
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}

func isTrue(v []byte) bool { return string(v) == "1" || string(v) == "true" }

// sheetActions reads what the actions of the masters, the layouts, the
// notes master and the handout master that start a program, open a file
// or run a macro do, for the stored part, as go-fast-msbin reads them:
// each is the presentation's, one place however many slides or printed
// pages show it, not repeated on each. The masters are those the
// presentation names (slideMasters), the layouts those the masters name,
// each part once. A layout or master a slide names that none of these
// is, in a damaged file, has its actions given on the slide as before
// (presentation.actsRead). They are counted as the slides' are: the
// actions of one element (a shape's a:hlinkClick and a:hlinkHover) are
// one action, and runs one after another with the same actions are one
// (dml.Text). Each gives a block of its lines (dml.ActionLines) at the
// place of its elements; one that names nothing as text gives none, and
// is counted in input.unread_content.
func (d *Deck) sheetActions(slideMasters []string) {
	p := d.p
	p.actsRead = map[string]bool{}
	names := slideMasters[:min(len(slideMasters), maxSheets)]
	slideMasters = names
	add := func(name string) {
		if len(names) < maxSheets {
			names = append(names, name)
		}
	}
	for i := 0; i < len(names)+2; i++ {
		var name string
		switch {
		case i < len(names):
			name = names[i]
		default:
			name = p.masters[i-len(names)]
		}
		if name == "" || p.actsRead[name] || !p.pkg.Has(name) {
			continue
		}
		p.actsRead[name] = true
		// The relationships: a master's, for its layouts; another's only
		// when an action names one, for its target.
		var rels []opc.Rel
		var byID map[string]opc.Rel
		readRels := func() {
			if byID != nil {
				return
			}
			var err error
			rels, err = p.pkg.Rels(name)
			p.note(opc.RelsName(name), err)
			byID = make(map[string]opc.Rel, len(rels))
			for _, rel := range rels {
				byID[rel.ID] = rel
			}
		}
		target := func(id []byte) string {
			if len(id) == 0 {
				return ""
			}
			readRels()
			return byID[string(id)].Target
		}
		if i < len(slideMasters) {
			readRels()
			for _, rel := range rels {
				if !rel.External && ns.IsRel(rel.Type, ns.RelSlideLayout) {
					add(rel.Target) // a layout of the master
				}
			}
		}
		if !p.mayAct(name) {
			continue
		}
		p.load(name, func(s *xmlscan.Scanner) {
			// The element whose actions are being gathered: where its
			// start tag began, whether it is a run's properties, the
			// actions as dml.Text keys them, their lines, their bytes.
			var (
				parent    int64 = -1
				inRun     bool
				key, last []byte // last: the actions of the run before, while the runs carry them
				lines     dml.ActionLines
				from, end int64
				runActed  bool
				starts    [64]int64 // where the open element at each depth began
				names     [64]bool  // whether it is a:rPr
				// taken says an mc:AlternateContent at each depth has had
				// a form read: the same content in another is not read
				// again (page.alternate).
				taken [64]bool
			)
			flush := func() {
				if parent < 0 {
					return
				}
				if !inRun || !bytes.Equal(key, last) {
					d.sheetPrograms++
					if len(lines) == 0 {
						d.sheetNotText++
					} else {
						b := lines.Block()
						b.Loc = partLoc(p.pkg, name, from, end)
						d.sheetActs = append(d.sheetActs, b)
					}
				}
				if inRun {
					last, runActed = append(last[:0], key...), true
				}
				key, lines, parent = key[:0], nil, -1
			}
			at := s.Offset()
			for s.Next() != xmlscan.EOF {
				if s.Kind() != xmlscan.Start {
					at = s.Offset()
					continue
				}
				depth := s.Depth()
				if depth < len(starts) {
					starts[depth], names[depth] = at, s.Is(ns.Draw, "rPr")
				}
				switch {
				case s.Is(ns.MC, "AlternateContent"):
					if depth < len(taken) {
						taken[depth] = false
					}
				case s.Is(ns.MC, "Choice"), s.Is(ns.MC, "Fallback"):
					if depth-1 >= 0 && depth-1 < len(taken) {
						if taken[depth-1] {
							s.Skip()
							at = s.Offset()
							continue
						}
						taken[depth-1] = true
					}
				case s.Is(ns.Draw, "r"), s.Is(ns.Draw, "fld"), s.Is(ns.Draw, "br"):
					// A run: the one before with no actions breaks the
					// runs that carry the same.
					flush()
					if !runActed {
						last = last[:0]
					}
					runActed = false
				case s.Is(ns.Draw, "txBody"), s.Is(ns.Pres, "txBody"):
					flush()
					last, runActed = last[:0], false
				}
				if !(s.Is(ns.Draw, "hlinkClick") || s.Is(ns.Draw, "hlinkHover") || s.Is(ns.Draw, "hlinkMouseOver")) {
					at = s.Offset()
					continue
				}
				action, _ := s.Attr(xmlscan.NoSpace, "action")
				if !dml.StartsProgram(action) {
					s.Skip()
					at = s.Offset()
					continue
				}
				id, _ := s.Attr(ns.Rel, "id")
				to := target(id)
				up, run := int64(-2), false
				if depth-1 >= 0 && depth-1 < len(starts) {
					up, run = starts[depth-1], names[depth-1]
				}
				if up != parent {
					flush()
					parent, inRun, from = up, run, at
				}
				key = append(append(append(append(append(append(key, s.Local()...), 0), action...), 0), id...), 0)
				d.sheetRemoved += lines.Add(action, to)
				s.Skip()
				end = s.Offset()
				at = end
			}
			flush()
		})
	}
}

// actBufs holds mayAct's buffers.
var actBufs = sync.Pool{New: func() any { b := make([]byte, 32<<10); return &b }}

// mayAct reports whether the named part may hold an action that starts a
// program, open a file or runs a macro: whether its bytes hold
// "ppaction", the start of each such action's name, or anything that
// could write it otherwise (a character reference, "&#"; a zero byte, of
// a part in UTF-16 or UTF-32; a first character other than '<', a byte
// order mark or white space). A part that cannot be read to its end
// may: Deck.sheetActions reads it, and says it is damaged. Most masters
// and layouts hold no action, and are not read as XML.
func (p *presentation) mayAct(name string) bool {
	if p.exceeded.Load() {
		return false
	}
	r, err := p.pkg.Open(name)
	if err != nil {
		return true
	}
	defer r.Close()
	const keep = len("ppaction") - 1 // bytes kept from one read to the next
	bp := actBufs.Get().(*[]byte)
	defer actBufs.Put(bp)
	buf := *bp
	n, start := 0, true
	for {
		m, err := r.Read(buf[n:])
		n += m
		if start && n > 0 {
			switch c := buf[0]; c {
			case '<', ' ', '\t', '\r', '\n', 0xEF: // 0xEF: UTF-8's byte order mark
			default:
				return true
			}
			start = false
		}
		if chunk := buf[:n]; bytes.Contains(chunk, []byte("ppaction")) || bytes.Contains(chunk, []byte("&#")) || bytes.IndexByte(chunk, 0) >= 0 {
			return true
		}
		switch {
		case err == io.EOF:
			return false
		case err != nil:
			return true
		}
		if n > keep {
			n = copy(buf, buf[n-keep:n])
		}
	}
}

// partLoc returns the place of the bytes from..end of the named part: in
// the part, named, or in the file itself where the part is read where it
// stands (a Flat OPC file's); none where the part is made in memory or
// its name is no path.
func partLoc(pkg *opc.Package, name string, from, end int64) gofastcore.Location {
	l := gofastcore.Location{Path: name, Offset: from, Length: max(end-from, 0)}
	switch base, ok := pkg.FileOffset(name); {
	case ok:
		l.Path, l.Offset = "", l.Offset+base
	case pkg.OneFile() && !pkg.Flat():
		return gofastcore.Location{}
	}
	if l.Path != "" && !gofastcore.PathOK(l.Path) {
		return gofastcore.Location{}
	}
	return l
}
