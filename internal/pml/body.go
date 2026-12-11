package pml

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/dml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/outside"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// textInk is the colour of text that nothing gives a colour: the first
// text colour of the colour map.
var textInk, _ = dml.Scheme("tx1")

// bbox returns a shape's box as the model states it.
func bbox(sh *props) gofastcore.Rect {
	if !sh.boxed {
		return gofastcore.Rect{}
	}
	return gofastcore.Rect{X0: round(sh.box.X0), Y0: round(sh.box.Y0), X1: round(sh.box.X1), Y1: round(sh.box.Y1)}
}

// body reads the text of a shape (the txBody whose Start token is
// current) into blocks. It reports whether the text is the slide's
// title.
func (pg *page) body(sh *props) (title bool) {
	s, t := &pg.s, &pg.text
	if pg.role == roleNotes && sh.ph.has && (sh.ph.typ == phImage || sh.ph.typ == phDate || sh.ph.typ == phNumber) {
		// On a notes page the text of every shape is read as notes, and
		// the page's own header and footer as those: not the frame of the
		// picture of the slide, nor the date and the number, which
		// PowerPoint fills in when it prints.
		s.Skip()
		return false
	}
	if (pg.role == roleNotesMaster || pg.role == roleHandout) && sh.ph.has && sh.ph.typ != phHeader && sh.ph.typ != phFooter {
		// Of a notes master or handout, the header and footer and its own
		// text; not the frames the pages fill in, nor the date and number.
		s.Skip()
		return false
	}

	// What the text inherits, nearest first: the colour its shape's
	// style gives text, the placeholders it takes after, the master's
	// style for its kind of text, the presentation's defaults.
	n := 0
	if sh.font.IsSet() {
		for i := range pg.fonts {
			pg.fonts[i].Run.Ink = dml.Fill{Paint: dml.PaintSolid, Color: sh.font}
		}
		pg.chain[n] = &pg.fonts
		n++
	}
	for in := sh.in; in != nil && n < 3; in = in.up {
		if in.list != nil {
			pg.chain[n] = in.list
			n++
		}
	}
	if pg.styles != nil {
		style := styleOther
		if sh.ph.has {
			style = sh.ph.typ.style()
		}
		if ls := pg.styles[style]; ls != nil {
			pg.chain[n] = ls
			n++
		}
	}
	if pg.p.defaults != nil {
		pg.chain[n] = pg.p.defaults
		n++
	}
	t.Palette, t.Chain = &pg.pal, pg.chain[:n]
	t.Base = dml.RunProps{}
	if !pg.role.paper() {
		t.Base.Ink = dml.Fill{Paint: dml.PaintSolid, Color: textInk}
	}
	t.Styles, t.Link, t.SlideNumber = pg.p.opts.Spans, pg.link, pg.number
	t.Target = pg.target
	t.Cost = gofastcore.BlockCost
	t.Positions = pg.anchors
	t.Read(s)
	t.Positions = false
	pg.programs += t.Programs
	t.Programs = 0
	// What the actions of its text do, after its blocks, whether or not
	// its text is given.
	notText := t.NotText
	t.NotText = 0
	defer pg.giveText(sh, t.Actions, notText)

	if len(t.Paras) == 0 || (sh.ph.has && (pg.role == roleLayout || pg.role == roleMaster)) {
		return false
	}
	reasons := sh.reasons
	kind, level, joined := gofastcore.KindParagraph, uint8(0), false
	if sh.ph.has {
		kind, level, joined = kindOf(sh.ph.typ)
	}
	switch pg.role {
	case roleNotes:
		kind, level, joined = gofastcore.KindNote, 0, false
		switch {
		case sh.ph.typ == phHeader:
			kind, pg.ownHF[0] = gofastcore.KindHeader, true
		case sh.ph.typ == phFooter:
			kind, pg.ownHF[1] = gofastcore.KindFooter, true
		}
	case roleNotesMaster, roleHandout:
		// The header, the footer, and text of the page's own: at the top
		// of the printed page or at the bottom.
		kind, level, joined = gofastcore.KindFooter, 0, false
		switch {
		case sh.ph.has && sh.ph.typ == phHeader:
			kind = gofastcore.KindHeader
		case sh.ph.has:
		case sh.boxed && pg.p.paperHeight > 0 && (sh.box.Y0+sh.box.Y1)/2 < pg.p.paperHeight/2:
			kind = gofastcore.KindHeader
		}
	case roleLayout, roleMaster:
		// Text of the layout or master itself: it is on every slide that
		// uses it, at the top or at the bottom.
		kind, level, joined = gofastcore.KindFooter, 0, false
		if h := pg.p.height; sh.boxed && h > 0 && (sh.box.Y0+sh.box.Y1)/2 < h/2 {
			kind = gofastcore.KindHeader
		}
	}
	loc := gofastcore.Location{}
	if !pg.role.paper() {
		loc.BBox = bbox(sh) // a printed page's places are not the slide's
	}

	if joined {
		b := gofastcore.Block{Kind: kind, Level: level, Loc: loc}
		if len(t.Paras) == 1 {
			p := &t.Paras[0]
			b.Text, b.Spans, b.Display = p.Text, p.Spans, p.Display
		} else {
			// A title of several paragraphs is one heading.
			for i := range t.Paras {
				p := &t.Paras[i]
				para := gofastcore.Block{Spans: p.Spans, Display: p.Display}
				pg.lines.Add("", p.Text, p.Spans, para.DisplayWhole())
			}
			b.Text, b.Spans, b.Display = pg.lines.Finish()
		}
		b.SetDisplayWhole(reasons)
		if pg.anchors {
			pg.texts = append(pg.texts, textAt{id: sh.id, block: len(pg.blocks), start: t.Paras[0].Start})
		}
		pg.blocks = append(pg.blocks, b)
		if level == 1 && pg.role == roleSlide && pg.title == "" {
			pg.title = strings.Join(strings.Fields(b.Text), " ")
			return true
		}
		return false
	}
	for i := range t.Paras {
		p := &t.Paras[i]
		b := gofastcore.Block{Kind: kind, Text: p.Text, Spans: p.Spans, Display: p.Display, Loc: loc}
		b.SetDisplayWhole(reasons)
		switch {
		case kind == gofastcore.KindNote:
			b.Attrs = map[string]string{gofastcore.AttrNoteType: gofastcore.NoteSpeaker}
		case kind == gofastcore.KindParagraph && p.Listed:
			b.Kind, b.Level, b.Ordered, b.Marker = gofastcore.KindListItem, uint8(p.Level+1), p.Ordered, p.Marker
		}
		if pg.anchors {
			pg.texts = append(pg.texts, textAt{id: sh.id, block: len(pg.blocks), start: p.Start})
		}
		pg.blocks = append(pg.blocks, b)
	}
	return false
}

// said counts what a picture says, its alternative text or its address,
// against the text the document may hold, and reports whether there was
// room; if not, the reading of the page ends.
func (pg *page) said(n int) bool {
	if !pg.text.Budget.Take(n) {
		pg.s.Abort(warn.ErrText)
		return false
	}
	pg.text.Taken += int64(n)
	return true
}

// pic reads a picture (p:pic).
func (pg *page) pic(g *group) {
	s := &pg.s
	var sh props
	defer pg.giveActions(&sh)
	// A master's blocks have their place in the part: the bytes of the
	// shape's element (inPart), before what its actions do.
	shapeFirst := len(pg.blocks)
	from, _ := s.Span()
	defer pg.inPart(shapeFirst, from)
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Pres, "nvPicPr"):
			pg.nonVisual(&sh, true)
		case s.Is(ns.Pres, "spPr"):
			pg.shapeProps(&sh)
		case s.Is(ns.Pres, "blipFill"):
			// Read as its content comes.
		case s.Is(ns.Draw, "blip"):
			embed, ok := s.Attr(ns.Rel, "embed")
			link, linked := s.Attr(ns.Rel, "link")
			pg.places.Use(pg.rels, embed, link)
			id := embed
			if !ok {
				id, ok = link, linked
			}
			if ok && !sh.hasBlip {
				sh.blip, sh.hasBlip = string(id), true
			}
		default:
			s.Skip()
		}
	}
	pg.place(&sh, g)
	if pg.role.notes() {
		// Speaker notes are text: what else a notes page or the notes
		// master holds is counted, not read.
		switch {
		case sh.media:
			pg.count(unreadNotesMedia)
		case sh.hasBlip:
			pg.count(unreadNotesPicture)
		}
		return
	}
	if pg.role.paper() {
		return
	}
	if sh.media {
		pg.count(warn.UnreadMedia)
	}
	first := len(pg.blocks)
	// A picture on a slide, or one a layout or master puts on every slide
	// that shows it; not the empty frame of a placeholder there.
	shown := pg.role == roleSlide || !sh.ph.has
	if rel, found := pg.rels[sh.blip]; sh.hasBlip && found && shown {
		switch {
		case pg.p.opts.Images == gofastcore.ImagesNone:
			pg.sawImage = true
		case !pg.said(gofastcore.BlockCost + len(sh.alt) + len(sh.href)):
			// Where the picture links to counts as a link's address does.
			return
		case rel.External:
			// A picture that is not in the file: named, not fetched. Its
			// address counts as a link's does.
			if !pg.said(len(rel.Target)) {
				return
			}
			pg.blocks = append(pg.blocks, gofastcore.Block{Kind: gofastcore.KindImage, Text: sh.alt, Image: &gofastcore.Image{Href: sh.href},
				Attrs: map[string]string{"href": rel.Target}})
		default:
			found, err := pg.p.image(rel.Target)
			pg.fail(rel.Target, err, false)
			img := *found
			img.Href = sh.href
			pg.blocks = append(pg.blocks, gofastcore.Block{Kind: gofastcore.KindImage, Text: sh.alt, Image: &img})
		}
		if len(pg.blocks) > first {
			b := &pg.blocks[first]
			b.Display, b.Loc.BBox = sh.reasons, bbox(&sh)
		}
	}
	if pg.role == roleSlide {
		pg.add(&sh, g, first, false)
	}
}

// frame reads a graphic frame (p:graphicFrame): a table, a chart, a
// diagram or an embedded object.
func (pg *page) frame(g *group) {
	s := &pg.s
	var sh props
	defer pg.giveActions(&sh)
	// A master's blocks have their place in the part: the bytes of the
	// shape's element (inPart), before what its actions do.
	shapeFirst := len(pg.blocks)
	from, _ := s.Span()
	defer pg.inPart(shapeFirst, from)
	choice := -1
	object := false // it holds an OLE object
	// A fallback read after its choice holds the same object again: it
	// is counted once (outside.Places.Again).
	mark, held, holding := 0, outside.Hold{}, false
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Pres, "nvGraphicFramePr"):
			pg.nonVisual(&sh, false)
		case s.Is(ns.Pres, "xfrm"):
			sh.xfrm = dml.ReadXfrm(s)
		case s.Is(ns.Draw, "tbl"):
			pg.place(&sh, g)
			if pg.role != roleSlide && pg.role != roleNotes && !pg.ownOfSheet(&sh) {
				s.Skip()
				continue
			}
			at := len(pg.blocks)
			pg.table(&sh)
			if len(pg.blocks) > at {
				if pg.role == roleNotes {
					pg.blocks[at].Loc = gofastcore.Location{} // a printed page's places are not the slide's
				}
				pg.add(&sh, g, at, false)
			}
		case s.Is(ns.Chart, "chart"), s.Is(ns.ChartEx, "chart"):
			pg.chart(&sh, g)
		case s.Is(ns.Diagram, "relIds"):
			pg.diagram(&sh, g)
		case s.Is(ns.Pres, "oleObj"):
			// An object, embedded or linked to a file outside: one
			// place if it is linked. What it looks like follows.
			id, _ := s.Attr(ns.Rel, "id")
			pg.places.Use(pg.rels, id)
			object = true
		case s.Is(ns.Pres, "pic") && pg.role.notes():
			s.Skip() // what an object looks like: the object is counted
		case s.Is(ns.Pres, "pic"):
			pg.pic(g) // what an embedded object looks like on the slide
		case s.Is(ns.MC, "Choice"):
			choice, mark = pg.yield(), pg.places.Mark()
		case s.Is(ns.MC, "Fallback"):
			switch {
			case choice >= 0 && pg.yield() > choice:
				s.Skip()
			case choice >= 0 && !holding:
				held, holding = pg.places.Again(mark), true
			}
			choice = -1
		}
		// Anything else holds one of these.
	}
	if holding {
		pg.places.Restore(held)
	}
	pg.place(&sh, g)
	if object && pg.role.notes() {
		pg.count(unreadNotesObject) // once, in whichever forms it is given
	}
}
