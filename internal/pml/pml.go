// Package pml reads PowerPoint presentations (PresentationML) into the
// shared document model: one part per slide, with what each shape says as
// headings, paragraphs, list items, tables and pictures, each with the
// place on the slide it was read from.
package pml

import (
	"context"
	"errors"
	"slices"
	"sort"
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

// scanOptions give elements nested deeper than the scanner's bound as
// tokens with their names, their end tags counted and not matched to their
// start tags, counted in the warning of what the scanners' bounds cut
// (xmlscan's DeepNames): the reader reads them as any other, and the text
// in them with them.
var scanOptions = &xmlscan.Options{Spaces: ns.Spaces, DeepNames: true}

// spanOptions are scanOptions with the places of tokens (xmlscan's Span).
var spanOptions = &xmlscan.Options{Spaces: ns.Spaces, DeepNames: true, Spans: true}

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
	slideMasters            []string       // the masters the presentation lists, in its order, with Options.UnusedMasters
	// storing says the layout or master being read is one no slide
	// uses, for the stored part (Deck.readUnused): read once, at Open.
	storing bool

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
	// paperNumbered says the notes master's text (0) or the handout
	// master's (1) has a slide-number field (notesNumber).
	paperNumbered [2]bool
	// notesUnread counts what the notes master holds that is not read
	// (pictures, objects, charts, diagrams, clips), by kind, once.
	notesUnread map[string]int
	// How many actions of the notes master and the handout master start
	// a program, open a file or run a macro (paperPrograms), and how
	// many of the handout master's name nothing as text (handoutNotText;
	// the notes master's are in notesUnread). What they do is given with
	// their text.
	paperPrograms  [2]int
	handoutNotText int
	// sheetOrder holds the keys of sheets in the order they were kept.
	sheetOrder []string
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
	for p.pkg.Again(c) {
		read(&s)
	}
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
	// rels are its relationships, read at Open (Deck.readSheets) if read
	// says so, and relsErr what reading them met.
	rels    []opc.Rel
	relsErr error
	read    bool
}

// maxSlides bounds the slides of a presentation that are listed at all.
const maxSlides = warn.MaxSlides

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
	// sheetActs is what the actions of the placeholders of the layouts
	// and masters the slides use, which no slide shows, that start a
	// program, open a file or run a macro do, read as text for the stored
	// part (readSheets).
	sheetActs []gofastcore.Block
	// unused is what the layouts and masters no slide uses hold, for the
	// stored part (readUnused).
	unused []gofastcore.Block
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
	for _, rel := range rels {
		byID[rel.ID] = rel
		switch {
		case rel.External:
			if outside.Counts(rel) {
				d.external++
			}
		case ns.IsRel(rel.Type, ns.RelCommentAuthors, ns.RelAuthors):
			p.authorParts = append(p.authorParts, rel.Target)
		case ns.IsRel(rel.Type, ns.RelSlideMaster) && opts.UnusedMasters && !slices.Contains(p.slideMasters, rel.Target) && len(p.slideMasters) < maxUnusedSheets:
			p.slideMasters = append(p.slideMasters, rel.Target)
		case ns.IsRel(rel.Type, ns.RelNotesMaster) && p.masters[0] == "":
			p.masters[0] = rel.Target
		case ns.IsRel(rel.Type, ns.RelHandoutMaster) && p.masters[1] == "":
			p.masters[1] = rel.Target
		}
	}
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
	d.readSheets()
	d.after = pkg.Budget()
	return d
}

// readSheets reads, for each slide, its relationships and the layout and
// master it uses, and the notes master and the handout master where the
// slides use them: all that reading the slides would read of them, read
// here, each once, and kept for the slides (slideRef.rels,
// presentation.sheet, presentation.readPaper). What the actions of the
// layouts' and masters' placeholders do, which no slide shows, is then
// known, for the stored part; the actions of their other shapes are on
// every slide that shows them, with their text. All count once,
// whichever slides are read.
func (d *Deck) readSheets() {
	p := d.p
	notes := false
	var s xmlscan.Scanner
	for i := range d.refs {
		ref := &d.refs[i]
		if ref.target == "" || !p.pkg.Has(ref.target) || p.exceeded.Load() {
			continue
		}
		ref.rels, ref.relsErr = p.pkg.RelsWith(ref.target, &s)
		ref.read = true
		layout, notesPage := false, ""
		for _, rel := range ref.rels {
			switch {
			case rel.External:
			case ns.IsRel(rel.Type, ns.RelSlideLayout) && !layout:
				layout = true
				p.sheet(rel.Target, false)
			case ns.IsRel(rel.Type, ns.RelNotesSlide) && notesPage == "":
				notesPage = rel.Target
			}
		}
		if notesPage != "" && p.pkg.Has(notesPage) {
			notes = true
		}
	}
	if notes && !p.exceeded.Load() {
		p.readPaper(0)
	}
	if len(d.refs) > 0 && d.refs[0].read && !p.exceeded.Load() {
		p.readPaper(1) // with the first slide
	}
	d.readUnused()
	p.mu.Lock()
	for _, key := range p.sheetOrder {
		d.sheetActs = append(d.sheetActs, p.sheets[key].acts...)
	}
	p.mu.Unlock()
}

// maxUnusedSheets bounds the masters, and the layouts of each, read for
// the stored part: a file may list as many as it likes.
const maxUnusedSheets = 1 << 10

// readUnused reads the masters the presentation lists and the layouts
// each lists that no slide uses (a template's, or those left over), for
// the stored part, as go-fast-core's stored kind `master`: each one's own
// text, pictures and tables, as a slide that used it would be given
// them (header or footer by the half of the slide, with the box and the
// place of each shape in the part), each block stored as `master` with
// its name in `name` (p:cSld name, or for a master that names none its
// theme's name, which PowerPoint shows as the master's). What the
// actions of its shapes do is with them, as `macro`; those of its
// placeholders are with the others' (sheetActs). Its placeholders are
// filled only by a slide and are not given; a slide-number field in its
// own text shows what the file writes in it. All of it counts once, as
// the others' does (Summary). A master comes before its layouts. They
// are read only when Options.UnusedMasters asks for them; otherwise not
// at all, and nothing of them is counted.
func (d *Deck) readUnused() {
	p := d.p
	if !p.opts.UnusedMasters || p.exceeded.Load() {
		return
	}
	used := map[string]bool{}
	p.mu.Lock()
	for key := range p.sheets {
		used[key] = true
	}
	p.mu.Unlock()
	p.storing = true
	defer func() { p.storing = false }()
	var s xmlscan.Scanner
	give := func(l *layout, name string) {
		for _, b := range l.static {
			if b.Attrs[gofastcore.AttrStored] == "" {
				attrs := map[string]string{gofastcore.AttrStored: gofastcore.StoredMaster}
				if name != "" {
					attrs[gofastcore.AttrName] = name
				}
				for k, v := range b.Attrs {
					attrs[k] = v
				}
				b.Attrs = attrs
			}
			d.unused = append(d.unused, b)
		}
		if l.lost != nil {
			d.lost.Merge(l.lost)
		}
	}
	for _, m := range p.slideMasters {
		if !p.pkg.Has(m) || p.exceeded.Load() {
			continue
		}
		if !used["master:"+m] {
			l := p.sheet(m, true)
			name := l.title
			if name == "" && l.theme != nil {
				name = l.theme.Name
			}
			give(l, name)
		}
		rels, err := p.pkg.RelsWith(m, &s)
		p.note(opc.RelsName(m), err)
		n := 0
		for _, rel := range rels {
			if rel.External || !ns.IsRel(rel.Type, ns.RelSlideLayout) || used[rel.Target] || !p.pkg.Has(rel.Target) {
				continue
			}
			if n++; n > maxUnusedSheets || p.exceeded.Load() {
				break
			}
			used[rel.Target] = true // a layout listed twice is read once
			l := p.sheet(rel.Target, false)
			give(l, l.title)
		}
	}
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
	if d.extra.Empty() && len(d.sheetActs) == 0 && len(d.unused) == 0 {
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
		for _, b := range d.unused {
			// A picture with no text is given all the same.
			if p.Full() || !p.Room().Take(gofastcore.BlockCost+len(b.Text)) {
				p.Cut()
				break
			}
			p.Blocks = append(p.Blocks, b)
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
	// The notes and handout masters' actions, read once.
	programs += d.p.paperPrograms[0] + d.p.paperPrograms[1]
	if n := d.p.handoutNotText; n > 0 {
		unread[warn.UnreadActions] += n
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
	if w, ok := warn.Active(d.p.pkg.HasContentType(warn.VBAContentType), append(warn.Actions(programs, unread[warn.UnreadActions]),
		warn.ActiveCount{Kind: warn.ActiveScriptLink, N: d.p.pkg.ScriptLinks()}, warn.ActiveCount{Kind: warn.ActiveXControl, N: d.p.pkg.Controls()})...); ok {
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

// partLoc returns the place of the bytes from..end of the named part: in
// the part, named, or in the file itself where the part is read where it
// stands (a Flat OPC file's); none where the part is made in memory or
// its name is no path. The part is named as the archive writes it, with
// its own capitals (opc.Package.Written), so that a reader can open it
// by that name.
func partLoc(pkg *opc.Package, name string, from, end int64) gofastcore.Location {
	l := gofastcore.Location{Path: pkg.Written(name), Offset: from, Length: max(end-from, 0)}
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
