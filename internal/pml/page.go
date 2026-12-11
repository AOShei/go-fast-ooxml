package pml

import (
	"context"
	"errors"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/dml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/media"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/outside"
	"github.com/go-fast-docs/go-fast-ooxml/internal/theme"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// role is what kind of part a page is.
type role uint8

const (
	roleSlide role = iota
	roleLayout
	roleMaster
	roleNotes
	roleNotesMaster // what every notes page has: its header and footer
	roleHandout     // the handout master: what every printed handout has
)

// paper reports whether a page of this role is printed, not shown: a
// notes page or a handout, which has a size of its own.
func (r role) paper() bool { return r == roleNotes || r == roleNotesMaster || r == roleHandout }

// notes reports whether a page of this role is of the speaker notes: a
// notes page, or the notes master, which puts what it holds on every
// notes page. What they hold besides text is counted with the kinds of
// speaker notes (unreadNotesPicture and the others), not read.
func (r role) notes() bool { return r == roleNotes || r == roleNotesMaster }

// phType is the type of a placeholder: a shape that stands for a kind of
// content and takes its place and formatting from the shape of the same
// kind on the layout, which takes them from the master.
type phType uint8

const (
	phNone phType = iota
	phTitle
	phCtrTitle
	phSubTitle
	phBody
	phObject // obj, and what holds one kind of object: chart, tbl, pic, dgm, media, clipArt
	phDate
	phFooter
	phNumber
	phHeader
	phImage // sldImg: the picture of the slide on a notes page
)

func readPh(s *xmlscan.Scanner) (ref phRef) {
	ref.has, ref.typ = true, phObject
	if v, ok := s.Attr(xmlscan.NoSpace, "type"); ok {
		switch string(v) {
		case "title":
			ref.typ = phTitle
		case "ctrTitle":
			ref.typ = phCtrTitle
		case "subTitle":
			ref.typ = phSubTitle
		case "body":
			ref.typ = phBody
		case "dt":
			ref.typ = phDate
		case "ftr":
			ref.typ = phFooter
		case "sldNum":
			ref.typ = phNumber
		case "hdr":
			ref.typ = phHeader
		case "sldImg":
			ref.typ = phImage
		}
	}
	if n, ok := intAttr(s, "idx"); ok && n >= 0 && n < 1<<31 {
		ref.idx = int32(n)
	}
	return ref
}

// Families of placeholder: one of a family on a slide may take after
// another of the same family on its layout.
const (
	familyTitle = iota
	familyBody
	familyDate
	familyFooter
	familyNumber
	familyHeader
	familyImage
)

func (t phType) family() int {
	switch t {
	case phTitle, phCtrTitle:
		return familyTitle
	case phDate:
		return familyDate
	case phFooter:
		return familyFooter
	case phNumber:
		return familyNumber
	case phHeader:
		return familyHeader
	case phImage:
		return familyImage
	}
	return familyBody
}

// The master's three text styles, by the family that uses each.
const (
	styleTitle = iota
	styleBody
	styleOther
)

func (t phType) style() int {
	switch t.family() {
	case familyTitle:
		return styleTitle
	case familyBody:
		return styleBody
	}
	return styleOther
}

type phRef struct {
	has bool
	typ phType
	idx int32
}

// placeholder is a placeholder of a layout or a master, as far as the
// shapes that take after it need it.
type placeholder struct {
	ref   phRef
	box   dml.Rect
	boxed bool
	list  *dml.ListStyle
	up    *placeholder // on a layout: the master's placeholder it takes after
}

// match finds the placeholder that one with the given reference takes
// after: the one with the same number if it is of the same family, or
// else the first of the same type, or of the same family.
func match(list []placeholder, ref phRef, byNumber bool) *placeholder {
	var same, kin *placeholder
	for i := range list {
		ph := &list[i]
		if ph.ref.typ.family() != ref.typ.family() {
			continue
		}
		if byNumber && ph.ref.idx == ref.idx {
			return ph
		}
		if same == nil && ph.ref.typ == ref.typ {
			same = ph
		}
		if kin == nil {
			kin = ph
		}
	}
	if same != nil {
		return same
	}
	return kin
}

// layout is a slide layout or a slide master as the slides that use it
// need it.
type layout struct {
	name   string
	title  string        // the name the file gives it (p:cSld name)
	master *layout       // of a layout; nil for a master
	theme  *theme.Scheme // of the master
	cmap   dml.ColorMap  // in force for it
	show   bool          // a layout: the master's shapes show on its slides
	phs    []placeholder
	static []gofastcore.Block // its own text, which shows on every slide that uses it
	// staticBytes is the size of that text: what a slide that repeats it
	// adds to the text of the document.
	staticBytes int
	// marks is how many slide-number fields static holds, each read with
	// a mark (notesNumber) that every slide puts its number in.
	marks   int
	repeats []bool            // of a layout: which of static the master has too
	styles  [3]*dml.ListStyle // a master's text styles
	lost    *warn.Lost        // what the fixed bounds left out of it, said on every slide that shows it
	// external counts its places that refer outside the file, and
	// programs its actions that start a program, open a file or run a
	// macro, once however many slides show it; acts is what those of its
	// placeholders do, which no slide shows, for the stored part
	// (Deck.readSheets).
	external, programs int
	acts               []gofastcore.Block
	// unread counts what its charts hold that is not read, once.
	unread map[string]int
}

// sheet returns the layout or master in the named part, reading it the
// first time it is asked for.
func (p *presentation) sheet(name string, master bool) *layout {
	key := name
	if master {
		key = "master:" + name // a part may be named as both by a damaged file
	}
	p.mu.Lock()
	l := p.sheets[key]
	p.mu.Unlock()
	if l != nil {
		return l
	}
	// Read outside the lock: two slides may read the same layout at
	// once, and get the same result; the first to finish is kept.
	l = &layout{name: name, cmap: dml.DefaultMap, show: true}
	pg := &page{p: p}
	var s xmlscan.Scanner
	rels, err := p.pkg.RelsWith(name, &s)
	p.note(opc.RelsName(name), err)
	for _, rel := range rels {
		switch {
		case rel.External:
		case master && ns.IsRel(rel.Type, ns.RelTheme) && l.theme == nil:
			l.theme = p.theme(rel.Target)
		case !master && ns.IsRel(rel.Type, ns.RelSlideMaster) && l.master == nil:
			l.master = p.sheet(rel.Target, true)
		}
	}
	if l.master != nil {
		l.theme, l.cmap = l.master.theme, l.master.cmap
	}
	pg.sheet(l, rels, master)
	p.mu.Lock()
	if kept := p.sheets[key]; kept != nil {
		l = kept
	} else {
		p.sheets[key] = l
		p.sheetOrder = append(p.sheetOrder, key)
	}
	p.mu.Unlock()
	return l
}

// group is the group of shapes being read: how its children's
// coordinates become the page's, and what holds for all of them.
type group struct {
	m    dml.Matrix
	hide bool     // the group is marked hidden
	top  bool     // the page's own shape tree
	ids  [3]int64 // the identifiers of the groups it is in, innermost first
	// actions is what the group's own actions that start a program,
	// open a file or run a macro do (props.actions); acted says it has
	// such actions.
	actions dml.ActionLines
	acted   bool
	// actFrom and actEnd are where its action elements start and end in
	// the part, for the place of what they do in the stored part.
	actFrom, actEnd int64
}

// props is what is known of the shape being read.
type props struct {
	id   int64 // the number animations refer to it by
	ph   phRef
	alt  string
	name string // the name the file gives it, which a chart or a table takes
	// nameOver is how many bytes the name was longer than it is kept.
	nameOver int64
	hide     bool
	media    bool // it plays sound or video
	clipOut  bool // its clip is outside the file, and counted
	xfrm     dml.Xfrm
	font     dml.Color
	blip     string // a picture: the relationship of its image
	hasBlip  bool
	// href is where the shape links to when clicked (media.Links): a
	// picture's is its Image.Href. Not an action that starts a
	// program, opens a file or runs a macro, which is active content.
	href string
	// actions is what such actions of the shape do, given after its
	// blocks (giveActions); acted says it has such actions.
	actions dml.ActionLines
	acted   bool
	// actFrom and actEnd are where its action elements start and end in
	// the part, for the place of what they do in the stored part.
	actFrom, actEnd int64

	// Worked out by place.
	placed  bool
	in      *placeholder
	box     dml.Rect
	boxed   bool
	upright bool
	reasons gofastcore.Display // what the file declares about its display
}

// shape is a shape that has been read, for ordering the page.
type shape struct {
	box        dml.Rect
	boxed      bool
	first, end int  // its blocks
	unit       int  // the top-level shape or group it is part of
	title      bool // the slide's title
}

// page reads one part that holds a tree of shapes: a slide, a layout, a
// master, a notes page, the notes master or the handout master. A worker keeps one and reads slide after slide
// with it, so its buffers are reused.
type page struct {
	p    *presentation
	role role
	name string
	s    xmlscan.Scanner
	text dml.Text
	full bool // the document has taken all the text it may hold
	// acts is what the actions of a master's or layout's placeholders do,
	// which no slide shows, for the stored part (giveActions).
	acts []gofastcore.Block
	pal  dml.Palette

	rels map[string]opc.Rel
	// notesRels names a notes page whose relationships are not yet read:
	// they are read when a link asks for its address, and only for that
	// (nothing on a notes page is counted as referring outside the file).
	notesRels string
	relScan   xmlscan.Scanner        // scratch: for those relationships
	parent    *layout                // a slide's layout, a layout's master, a notes page's notes master
	master    *layout                // the master in force, if any
	styles    *[3]*dml.ListStyle     // the master's text styles
	number    string                 // what a slide-number field shows
	fonts     dml.ListStyle          // scratch: the colour a shape's style gives its text
	chain     [5]*dml.ListStyle      // scratch
	lines     blocktext.Lines        // scratch: a title of several paragraphs
	link      func(id []byte) string // set once

	// What the part says of itself.
	hidden     bool // show="0"
	showMaster bool
	cSldName   string        // the name the part gives its shapes (p:cSld name)
	found      *dml.ColorMap // a colour map the part states

	shapes []shape
	blocks []gofastcore.Block
	phs    []placeholder
	unit   int

	// What a comment may be anchored to, kept while a slide that has
	// comments is read (anchors): the shapes and groups that gave blocks,
	// and where each block of a shape's text begins in that text.
	anchors bool
	ids     []idRange
	texts   []textAt
	targets []target // after arrange: where those blocks went
	moves   []move   // the comments read, and what each is anchored to

	title    string
	sawImage bool
	unread   map[string]int
	charts   []opc.Rel // what the charts read embed: their workbooks
	damaged  []string
	external int            // places of the charts and diagrams read that refer outside the document
	places   outside.Places // places of the part's own content that do
	programs int
	exceeded bool      // the decompression budget ran out
	cut      string    // why the part was cut short, if it was
	cells    int64     // table cells taken from the shared allowance
	lost     warn.Lost // what the fixed bounds left out of the part
	failure  error     // why the part itself could not be read
	// Of a notes master or handout: whether its header [0] and footer [1]
	// are shown, and the blocks of each, as pairs of from and to.
	hf      [2]bool
	hfBlock [2][]int
	// Of a notes page: the blocks of its own header and footer, as pairs
	// of from and to in hfBlock[0], which follow its notes; and whether it
	// has a header [0] and a footer [1] of its own, in place of the notes
	// master's.
	ownHF [2]bool
}

// reset makes the page ready to read a part, or to read it again.
func (pg *page) reset() {
	pg.hidden, pg.showMaster, pg.found, pg.cSldName = false, true, nil, ""
	pg.shapes, pg.blocks, pg.phs = pg.shapes[:0], pg.blocks[:0], nil
	pg.acts = pg.acts[:0]
	pg.ids, pg.texts = pg.ids[:0], pg.texts[:0]
	pg.unit = 0
	pg.hf, pg.hfBlock, pg.ownHF = [2]bool{true, true}, [2][]int{}, [2]bool{}
	pg.title, pg.sawImage, pg.unread, pg.charts = "", false, nil, pg.charts[:0]
	pg.external, pg.programs, pg.cut, pg.failure = 0, 0, "", nil
	pg.places.Reset()
	pg.text.Removed, pg.text.Unmapped, pg.text.Programs, pg.text.NotText = 0, 0, 0, 0
	if pg.cells > 0 {
		pg.p.cells.Add(pg.cells) // given back: the part is read again
		pg.cells = 0
	}
	if pg.link == nil {
		pg.link = func(id []byte) string {
			if pg.notesRels != "" {
				pg.readNotesRels()
			}
			if rel, ok := pg.rels[string(id)]; ok && rel.External {
				return rel.Target // cleaned when the relationships were read
			}
			return ""
		}
	}
}

// target returns the target of the relationship id names, inside the
// package or outside: what an action starts or opens (dml.Text.Target).
func (pg *page) target(id []byte) string {
	if pg.notesRels != "" {
		pg.readNotesRels()
	}
	return pg.rels[string(id)].Target // cleaned when the relationships were read
}

// giveActions gives what the shape's actions that start a program, open
// a file or run a macro do as a block (dml.ActionLines), after what the
// shape gave, at its place, as a shape of its own in the same unit, so
// that it stays beside the shape in reading order. It gives them once:
// a shape whose blocks are placed before it returns (sp) has them given
// there.
//
// A master's, a layout's, the notes master's and the handout master's
// are given with the shape's blocks, which every slide or printed page
// that shows the shape repeats, as its text is, at the place of the
// action elements in the part (and of the shape on the slide); but a
// placeholder of a layout or master is on no slide, and its actions go
// to the stored part (onNoSlide, Deck.readSheets). Actions that name
// nothing of what they run as text give no block, and are counted in
// input.unread_content (warn.UnreadActions).
func (pg *page) giveActions(sh *props) {
	if !sh.acted {
		return
	}
	sh.acted = false
	if len(sh.actions) == 0 {
		pg.count(warn.UnreadActions)
		return
	}
	b := sh.actions.Block()
	if pg.sheetRole() {
		b.Loc = partLoc(pg.p.pkg, pg.name, sh.actFrom, sh.actEnd)
		if pg.onNoSlide(sh) {
			pg.acts = append(pg.acts, b)
			return
		}
	}
	if !pg.role.paper() && sh.placed {
		b.Loc.BBox = bbox(sh)
	}
	first := len(pg.blocks)
	pg.blocks = append(pg.blocks, b)
	pg.shapes = append(pg.shapes, shape{box: sh.box, boxed: sh.boxed, first: first, end: len(pg.blocks), unit: pg.unit})
}

// sheetRole reports whether the page is a master, a layout, the notes
// master or the handout master: read once, with its places in its part
// kept (Loc.Path and the bytes of each shape), for every slide or
// printed page that shows it.
func (pg *page) sheetRole() bool { return pg.role != roleSlide && pg.role != roleNotes }

// onNoSlide reports whether the shape is a placeholder of a layout or a
// master, which no slide shows: a slide's own placeholder takes after
// it. What its actions do goes to the stored part.
func (pg *page) onNoSlide(sh *props) bool {
	return sh.ph.has && (pg.role == roleLayout || pg.role == roleMaster)
}

// inPart gives the blocks of a shape of a master, a layout, the notes
// master or the handout master (from first on) its place in the part:
// the part's name and the bytes of the shape's element, from from to
// the scanner's offset, beside the box on the slide it has. A block
// with a place of its own (what an action does) keeps it.
func (pg *page) inPart(first int, from int64) {
	if !pg.sheetRole() || first >= len(pg.blocks) {
		return
	}
	at := partLoc(pg.p.pkg, pg.name, from, pg.s.Offset())
	for i := first; i < len(pg.blocks); i++ {
		b := &pg.blocks[i]
		if b.Loc.Path != "" || b.Loc.Length != 0 {
			continue
		}
		b.Loc.Path, b.Loc.Offset, b.Loc.Length = at.Path, at.Offset, at.Length
	}
}

// giveText gives what the actions of a text body or table do (t.Actions,
// each at the place of its run's action elements), at the shape's
// place, and counts those that name nothing as text. A master's or
// layout's are given as a slide's are, with their place in the part,
// but a placeholder's go to the stored part (onNoSlide).
func (pg *page) giveText(sh *props, blocks []gofastcore.Block, notText int) {
	pg.countN(warn.UnreadActions, notText)
	for _, b := range blocks {
		at := gofastcore.Location{}
		if pg.sheetRole() {
			if n := b.Loc.Length; n > 0 {
				at = partLoc(pg.p.pkg, pg.name, b.Loc.Offset, b.Loc.Offset+n)
			}
			if pg.onNoSlide(sh) {
				b.Loc = at
				pg.acts = append(pg.acts, b)
				continue
			}
		}
		if !pg.role.paper() {
			at.BBox = bbox(sh)
		}
		b.Loc = at
		pg.blocks = append(pg.blocks, b)
	}
}

// readNotesRels reads the relationships of the notes page being read,
// for the addresses of its links.
func (pg *page) readNotesRels() {
	name := pg.notesRels
	pg.notesRels = ""
	rels, err := pg.p.pkg.RelsWith(name, &pg.relScan)
	pg.fail(opc.RelsName(name), err, false)
	pg.index(rels)
}

// fail records why reading a part stopped, if it did. own says the part
// is the page's own and not one that supports it.
func (pg *page) fail(name string, err error, own bool) {
	switch {
	case err == nil:
	case errors.Is(err, opc.ErrBudget):
		pg.exceeded = true
		pg.p.exceeded.Store(true)
	case errors.Is(err, warn.ErrText):
		pg.full = true
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
	case own:
		pg.failure = err
	default:
		pg.damaged = append(pg.damaged, name)
	}
}

// count notes content that is present and not read.
func (pg *page) count(kind string) { pg.countN(kind, 1) }

// countN notes n pieces of content of a kind that is not read.
func (pg *page) countN(kind string, n int) {
	if n <= 0 {
		return
	}
	if pg.unread == nil {
		pg.unread = map[string]int{}
	}
	pg.unread[kind] += n
}

// read reads the page's part with the colour map m in force, and reports
// the map the part itself states, if it states one.
func (pg *page) read(m dml.ColorMap) {
	pg.reset()
	pg.pal.Map = m
	opts := scanOptions
	if pg.sheetRole() {
		// A master's or layout's blocks and what its actions do are
		// given with their place in the part (inPart, giveActions);
		// it is read once.
		opts = spanOptions
	}
	c, err := pg.p.pkg.Scan(pg.name, &pg.s, opts)
	if err != nil {
		pg.fail(pg.name, err, true)
		return
	}
	pg.part()
	for pg.p.pkg.Again(c) {
		pg.part()
	}
	c.Close()
	pg.fail(pg.name, pg.s.Err(), true)
}

// part reads the part the scanner is at the start of.
func (pg *page) part() {
	s := &pg.s
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch s.Depth() {
		case 1:
			if pg.role == roleNotes && !s.Is(ns.Pres, "notes") {
				return // a part named as the notes that is not a notes page
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "show"); ok {
				pg.hidden = !isTrue(v)
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "showMasterSp"); ok {
				pg.showMaster = isTrue(v)
			}
		case 2:
			switch {
			case s.Is(ns.Pres, "cSld"):
				// The name of a layout or master no slide uses, for
				// the stored part (Deck.readUnused).
				if v, ok := s.Attr(xmlscan.NoSpace, "name"); ok && pg.p.storing && pg.sheetRole() {
					pg.cSldName, _ = clean.String(v, clean.Prose)
				}
			case s.Is(ns.Pres, "clrMapOvr"), s.Is(ns.Pres, "txStyles"):
				// Read as their content comes.
			case s.Is(ns.Pres, "clrMap"):
				m := dml.ReadColorMap(s)
				pg.found = &m
				s.Skip()
			case s.Is(ns.Pres, "timing"):
				return // nothing that is read comes after it
			case s.Is(ns.Pres, "extLst") && pg.role != roleMaster:
				return
			case s.Is(ns.Pres, "hf"):
				// Which of the header, footer, date and number a notes
				// page or handout shows. Shown unless it says not.
				for i, name := range [2]string{"hdr", "ftr"} {
					if v, ok := s.Attr(xmlscan.NoSpace, name); ok && (string(v) == "0" || string(v) == "false") {
						pg.hf[i] = false
					}
				}
				s.Skip()
			default:
				s.Skip()
			}
		case 3:
			switch {
			case s.Is(ns.Pres, "spTree"):
				g := group{m: dml.Identity, top: true}
				pg.items(&g)
			case s.Is(ns.Draw, "overrideClrMapping"):
				m := dml.ReadColorMap(s)
				pg.found = &m
				s.Skip()
			case pg.role == roleMaster && s.Is(ns.Pres, "titleStyle"):
				pg.styles[styleTitle] = dml.ReadListStyle(s)
			case pg.role == roleMaster && s.Is(ns.Pres, "bodyStyle"):
				pg.styles[styleBody] = dml.ReadListStyle(s)
			case pg.role == roleMaster && s.Is(ns.Pres, "otherStyle"):
				pg.styles[styleOther] = dml.ReadListStyle(s)
			case s.Is(ns.Pres, "bg"):
				// The background: a picture that fills it is a place.
				pg.places.Skip(s, pg.rels)
			default:
				s.Skip()
			}
		default:
			s.Skip()
		}
	}
}

// items reads the shapes in the element whose Start token is current: a
// shape tree, a group, or one of two alternative forms of a shape.
func (pg *page) items(g *group) {
	s := &pg.s
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if g.top {
			pg.unit++
		}
		switch {
		case s.Is(ns.Pres, "sp"):
			pg.sp(g)
		case s.Is(ns.Pres, "pic"):
			pg.pic(g)
		case s.Is(ns.Pres, "graphicFrame"):
			pg.frame(g)
		case (s.Is(ns.Pres, "grpSp") || s.Is(ns.MC, "AlternateContent")) && s.Depth() > warn.MaxGroupDepth:
			pg.flat(g)
		case s.Is(ns.Pres, "grpSp"):
			inner := group{m: g.m, hide: g.hide, ids: [3]int64{0, g.ids[0], g.ids[1]}}
			first, shapes := len(pg.blocks), len(pg.shapes)
			pg.items(&inner)
			if inner.acted {
				// The group's own actions, after its shapes, at the place
				// of all of them.
				sh := props{actions: inner.actions, acted: true, placed: true, actFrom: inner.actFrom, actEnd: inner.actEnd}
				for _, in := range pg.shapes[shapes:] {
					switch {
					case !in.boxed:
					case !sh.boxed:
						sh.box, sh.boxed = in.box, true
					default:
						sh.box = dml.Rect{X0: min(sh.box.X0, in.box.X0), Y0: min(sh.box.Y0, in.box.Y0), X1: max(sh.box.X1, in.box.X1), Y1: max(sh.box.Y1, in.box.Y1)}
					}
				}
				pg.giveActions(&sh)
			}
			if pg.anchors && len(pg.blocks) > first {
				pg.ids = append(pg.ids, idRange{id: inner.ids[0], first: first, end: len(pg.blocks)})
			}
		case s.Is(ns.Pres, "nvGrpSpPr"):
			var sh props
			pg.nonVisual(&sh, false)
			g.hide = g.hide || sh.hide
			if !g.top {
				g.ids[0] = sh.id
			}
			if g.top {
				pg.giveActions(&sh) // the page's own: at no place
			} else {
				g.actions, g.acted, g.actFrom, g.actEnd = sh.actions, sh.acted, sh.actFrom, sh.actEnd
			}
		case s.Is(ns.Pres, "grpSpPr"):
			outer := g.m
			inside := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= inside {
				if s.Kind() != xmlscan.Start {
					continue
				}
				if s.Is(ns.Draw, "xfrm") {
					if x := dml.ReadXfrm(s); x.Set {
						g.m = x.Children().Then(outer)
					}
					continue
				}
				pg.places.Skip(s, pg.rels) // a picture that fills the group is a place
			}
		case s.Is(ns.MC, "AlternateContent"):
			pg.alternate(g)
		default:
			s.Skip() // connectors, ink
		}
	}
}

// flat reads a group or alternate content that starts deeper in the part
// than warn.MaxGroupDepth elements, whose Start is current, to its end
// without recursion: the shapes, pictures and frames in it, at any depth,
// are read as those of g are, placed by g's transform, the transforms of
// the groups in it not applied; a group in it that the file marks hidden
// hides what it holds, and its actions are given where its properties
// are, before its shapes, at no place; of the alternate content in it
// every choice is read and none of its fallbacks. The groups and
// alternate content in it are counted, it among them (CapGroupDepth).
// The page reads no deeper than the bound, however deep the part nests.
func (pg *page) flat(g *group) {
	s := &pg.s
	n := int64(1)
	defer func() { pg.lost.Add(warn.CapGroupDepth, n) }()
	in := group{m: g.m, hide: g.hide, ids: g.ids}
	hiddenAt := 0 // the depth of the outermost group marked hidden that is open, or 0
	depth := s.Depth()
	for {
		k := s.Next()
		if k == xmlscan.EOF || k == xmlscan.End && s.Depth() < depth {
			return
		}
		if k == xmlscan.End {
			if s.Depth() < hiddenAt {
				hiddenAt, in.hide = 0, g.hide
			}
			continue
		}
		if k != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Pres, "sp"):
			pg.sp(&in)
		case s.Is(ns.Pres, "pic"):
			pg.pic(&in)
		case s.Is(ns.Pres, "graphicFrame"):
			pg.frame(&in)
		case s.Is(ns.Pres, "grpSp"), s.Is(ns.MC, "AlternateContent"):
			n++
		case s.Is(ns.MC, "Choice"):
			// Read for what it holds.
		case s.Is(ns.Pres, "nvGrpSpPr"):
			// The group is the element around its properties, open at
			// the depth their End leaves.
			var sh props
			pg.nonVisual(&sh, false)
			if sh.hide && hiddenAt == 0 {
				hiddenAt, in.hide = s.Depth(), true
			}
			pg.giveActions(&sh)
		default:
			// A group's other properties, a fallback, connectors, ink.
			s.Skip()
		}
	}
}

// alternate reads mc:AlternateContent: the same content in a form for
// programs that know some extension and in a form for those that do not.
// Exactly one is read: the first that yields anything.
func (pg *page) alternate(g *group) {
	s := &pg.s
	depth := s.Depth()
	done := false
	// A form read after another holds the same pictures and objects:
	// they are counted once (outside.Places.Again).
	mark, first := pg.places.Mark(), true
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if done || !(s.Is(ns.MC, "Choice") || s.Is(ns.MC, "Fallback")) {
			s.Skip()
			continue
		}
		before := pg.yield()
		inner := group{m: g.m, hide: g.hide, ids: g.ids}
		if first {
			pg.items(&inner)
		} else {
			held := pg.places.Again(mark)
			pg.items(&inner)
			pg.places.Restore(held)
		}
		first = false
		done = pg.yield() != before
	}
}

// yield is a number that grows whenever reading yields anything.
func (pg *page) yield() int {
	n := len(pg.shapes) + len(pg.blocks) + len(pg.phs)
	for _, k := range pg.unread {
		n += k
	}
	return n
}

// nonVisual reads the properties of a shape that are not about how it
// looks (p:nvSpPr and its like): its description, whether it is hidden,
// what placeholder it is.
func (pg *page) nonVisual(sh *props, alt bool) {
	s := &pg.s
	// The shape's actions that start a program, open a file or run a
	// macro, on a click and on the mouse passing over it, are one.
	acted := false
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Pres, "cNvPr"):
			if id, ok := intAttr(s, "id"); ok {
				sh.id = id
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "hidden"); ok {
				sh.hide = isTrue(v)
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "name"); ok {
				sh.name, sh.nameOver = clean.Name(string(v)), warn.Over(string(v))
			}
			if v, ok := s.Attr(xmlscan.NoSpace, "descr"); ok && alt && len(v) > 0 {
				var removed int
				sh.alt, removed = clean.String(v, clean.Prose)
				pg.text.Removed += removed
			}
		case s.Is(ns.Draw, "hlinkClick"), s.Is(ns.Draw, "hlinkHover"):
			action, _ := s.Attr(xmlscan.NoSpace, "action")
			switch {
			case dml.StartsProgram(action):
				if !acted {
					pg.programs++
					acted, sh.acted = true, true
					sh.actFrom, _ = s.Span()
				}
				// What it does, as text: both actions in the one block.
				target := ""
				if id, ok := s.Attr(ns.Rel, "id"); ok && len(id) > 0 {
					target = pg.target(id)
				}
				pg.text.Removed += sh.actions.Add(action, target)
				s.Skip()
				sh.actEnd = s.Offset()
				continue
			case s.Is(ns.Draw, "hlinkClick") && media.Links(pg.p.opts) && sh.href == "":
				if id, ok := s.Attr(ns.Rel, "id"); ok && len(id) > 0 {
					sh.href = pg.link(id)
				}
			}
			s.Skip()
		case s.Is(ns.Pres, "ph"):
			sh.ph = readPh(s)
			s.Skip()
		case s.Space() == ns.Draw:
			switch string(s.Local()) {
			case "videoFile", "audioFile", "wavAudioFile", "quickTimeFile", "audioCd":
				sh.media = true
				pg.clip(sh)
			}
			s.Skip()
		case s.Is(ns.Pres2010, "media"):
			// PowerPoint 2010's own reference to the clip, beside the
			// older one: the same clip.
			pg.clip(sh)
			s.Skip()
		}
	}
}

// clip counts the sound or video clip of a shape (the current element,
// a:videoFile and its like or p14:media) as one place that refers
// outside the document if it names a relationship that counts, once for
// the shape however many of its elements name one.
func (pg *page) clip(sh *props) {
	s := &pg.s
	embed, _ := s.Attr(ns.Rel, "embed")
	link, _ := s.Attr(ns.Rel, "link")
	if sh.clipOut {
		pg.places.Named(pg.rels, embed, link)
		return
	}
	sh.clipOut = pg.places.Use(pg.rels, embed, link)
}

// shapeProps reads p:spPr: where the shape is, and the picture that
// fills it, if one does, as a place (outside.Places.Skip).
func (pg *page) shapeProps(sh *props) {
	s := &pg.s
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Is(ns.Draw, "xfrm") {
			sh.xfrm = dml.ReadXfrm(s)
			continue
		}
		// How it looks: a picture that fills it is a place.
		pg.places.Skip(s, pg.rels)
	}
}

// shapeStyle reads p:style: the text colour the shape takes from the
// theme unless it has its own.
func (pg *page) shapeStyle(sh *props) {
	s := &pg.s
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Is(ns.Draw, "fontRef") {
			sh.font = dml.ReadColor(s)
			continue
		}
		s.Skip()
	}
}

// place works out where the shape is, the placeholder it takes after,
// and whether the file declares it hidden.
func (pg *page) place(sh *props, g *group) {
	if sh.placed {
		return
	}
	sh.placed = true
	if sh.ph.has && pg.role != roleMaster {
		if pg.parent != nil {
			sh.in = match(pg.parent.phs, sh.ph, pg.role == roleSlide || pg.role == roleNotes)
			if sh.in == nil && pg.parent.master != nil {
				sh.in = match(pg.parent.master.phs, sh.ph, false)
			}
		}
	}
	if sh.xfrm.Set {
		sh.box, sh.upright, sh.boxed = sh.xfrm.Local().Then(g.m).Bounds(sh.xfrm.W, sh.xfrm.H)
	} else {
		for in := sh.in; in != nil; in = in.up {
			if in.boxed {
				sh.box, sh.boxed, sh.upright = in.box, true, true
				break
			}
		}
	}
	if sh.hide || g.hide {
		sh.reasons |= gofastcore.DisplayHidden
	}
}

// add records a shape that has been read.
func (pg *page) add(sh *props, g *group, first int, title bool) {
	pg.shapes = append(pg.shapes, shape{box: sh.box, boxed: sh.boxed, first: first, end: len(pg.blocks), unit: pg.unit, title: title})
	if pg.anchors && len(pg.blocks) > first {
		pg.ids = append(pg.ids, idRange{id: sh.id, first: first, end: len(pg.blocks)})
	}
}

// idRange is a shape or group that gave blocks: the identifier the file
// gives it (cNvPr's id), and its blocks as read.
type idRange struct {
	id         int64
	first, end int
}

// textAt is a block of a shape's text: the shape, the block as read, and
// where the block's first paragraph begins in the shape's text.
type textAt struct {
	id    int64
	block int
	start int
}

// sp reads a shape (p:sp).
func (pg *page) sp(g *group) {
	s := &pg.s
	var sh props
	defer pg.giveActions(&sh)
	first := len(pg.blocks)
	from, _ := s.Span() // the shape's element, for a master's blocks (inPart)
	title := false
	var list *dml.ListStyle // of its text
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Pres, "nvSpPr"):
			pg.nonVisual(&sh, false)
		case s.Is(ns.Pres, "spPr"):
			pg.shapeProps(&sh)
		case s.Is(ns.Pres, "style"):
			pg.shapeStyle(&sh)
		case s.Is(ns.Pres, "txBody"):
			pg.place(&sh, g)
			title = pg.body(&sh) || title
			list = pg.text.Own()
		default:
			s.Skip()
		}
	}
	pg.place(&sh, g)
	if pg.sheetRole() {
		// A master's shape: its blocks have their place in the part, and
		// what its actions do follows them, in the same header or footer.
		pg.inPart(first, from)
		pg.giveActions(&sh)
	}
	if (pg.role == roleNotesMaster || pg.role == roleHandout) && sh.ph.has && len(pg.blocks) > first {
		// The blocks of the header or footer, which the page may not show.
		which := 1
		if sh.ph.typ == phHeader {
			which = 0
		}
		pg.hfBlock[which] = append(pg.hfBlock[which], first, len(pg.blocks))
	}
	switch {
	case pg.role == roleNotesMaster && sh.ph.has:
		// Where the notes pages' placeholders are, which take their
		// places from it.
		if len(pg.phs) < maxPlaceholders {
			pg.phs = append(pg.phs, placeholder{ref: sh.ph, box: sh.box, boxed: sh.boxed})
		}
		return
	case pg.role == roleNotes:
		switch {
		case len(pg.blocks) == first:
		case sh.ph.has && (sh.ph.typ == phHeader || sh.ph.typ == phFooter):
			// The page's own header and footer follow its notes.
			pg.hfBlock[0] = append(pg.hfBlock[0], first, len(pg.blocks))
		default:
			pg.add(&sh, g, first, false)
		}
		return
	case pg.role.paper():
		return
	}
	if sh.ph.has && pg.role != roleSlide {
		// A placeholder of a layout or master is not shown on a slide; it
		// is what the slide's own placeholder takes after.
		ph := placeholder{ref: sh.ph, box: sh.box, boxed: sh.boxed, list: list}
		if sh.in != nil {
			ph.up = sh.in
		}
		if len(pg.phs) < maxPlaceholders {
			pg.phs = append(pg.phs, ph)
		} else {
			pg.lost.Add(warn.CapPlaceholders, 1)
		}
		return
	}
	if len(pg.blocks) > first {
		pg.add(&sh, g, first, title)
	}
}

// maxPlaceholders bounds the placeholders kept from a layout or master.
// Each placeholder of a slide is looked up among them.
const maxPlaceholders = warn.MaxPlaceholders

// kindOf says what a placeholder's text is: its kind of block, its
// heading level, and whether its paragraphs are joined into one block.
func kindOf(t phType) (kind gofastcore.Kind, level uint8, joined bool) {
	switch t {
	case phTitle, phCtrTitle:
		return gofastcore.KindHeading, 1, true
	case phSubTitle:
		return gofastcore.KindHeading, 2, true
	case phDate, phFooter, phNumber:
		return gofastcore.KindFooter, 0, false
	case phHeader:
		return gofastcore.KindHeader, 0, false
	}
	return gofastcore.KindParagraph, 0, false
}
