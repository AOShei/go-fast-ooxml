package pml

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-ooxml/internal/chart"
	"github.com/go-fast-docs/go-fast-ooxml/internal/diagram"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// chart reads the chart a graphic frame shows (c:chart or cx:chart, whose
// Start token is current): a caption with its title and tables of its
// data, at the frame's place. A layout's or master's chart of its own
// (not in a placeholder) is read, and shown on every slide that uses it,
// as its text and pictures are; one on a notes page or the notes master
// is counted as not read.
func (pg *page) chart(sh *props, g *group) {
	s := &pg.s
	v, ok := s.Attr(ns.Rel, "id")
	id := string(v) // copied before Skip reuses the scanner's buffer
	s.Skip()
	if pg.role.notes() {
		pg.count(unreadNotesChart)
	}
	if pg.role != roleSlide && !pg.ownOfSheet(sh) {
		return
	}
	rel, found := pg.rels[id]
	if !ok || !found || rel.External || !ns.IsRel(rel.Type, ns.RelChart, ns.RelChartEx) {
		// The chart is not in the file: the reference to it is broken.
		pg.damaged = append(pg.damaged, "the chart "+clean.Label(id))
		return
	}
	if !pg.p.pkg.Has(rel.Target) {
		pg.damaged = append(pg.damaged, rel.Target)
		return
	}
	c, err := chart.Read(pg.p.pkg, rel.Target)
	pg.fail(rel.Target, err, false)
	if c == nil {
		return
	}
	pg.text.Removed += c.Removed
	pg.external += c.External
	pg.fail(opc.RelsName(rel.Target), c.RelsErr, false)
	pg.fail(opc.RelsName(c.Shapes), c.ShapesRelsErr, false)
	pg.fail(c.Shapes, c.ShapesErr, false)
	for kind, n := range c.Unread {
		pg.countN(kind, n)
	}
	pg.charts = append(pg.charts, c.Rels...)
	pg.place(sh, g)
	at := len(pg.blocks)
	pg.lost.NameOver(sh.nameOver) // the chart takes the shape's name
	blocks, taken, cut := c.Blocks(pg.text.Budget, sh.name)
	pg.text.Taken += taken
	for i := range blocks {
		blocks[i].SetDisplayWhole(sh.reasons)
		blocks[i].Loc.BBox = bbox(sh)
	}
	pg.blocks = append(pg.blocks, blocks...)
	pg.lost.Merge(&c.Lost)
	if cut {
		s.Abort(warn.ErrText)
	}
	if len(pg.blocks) > at {
		pg.add(sh, g, at, false)
	}
}

// diagram reads the SmartArt diagram a graphic frame shows (dgm:relIds,
// whose Start token is current): the text of its nodes as list items,
// each at the shape the drawing shows it in, or at the frame. A layout's
// or master's diagram of its own is read, as its text is; one on a notes
// page or the notes master is counted as not read.
func (pg *page) diagram(sh *props, g *group) {
	s := &pg.s
	v, ok := s.Attr(ns.Rel, "dm")
	id := string(v) // copied before Skip reuses the scanner's buffer
	s.Skip()
	if pg.role.notes() {
		pg.count(unreadNotesDiagram)
	}
	if pg.role != roleSlide && !pg.ownOfSheet(sh) {
		return
	}
	rel, found := pg.rels[id]
	if !ok || !found || rel.External || !ns.IsRel(rel.Type, ns.RelDiagram) {
		pg.damaged = append(pg.damaged, "the diagram "+clean.Label(id))
		return
	}
	if !pg.p.pkg.Has(rel.Target) {
		pg.damaged = append(pg.damaged, rel.Target)
		return
	}
	d, err := diagram.Read(pg.p.pkg, rel.Target, pg.rels, &pg.pal)
	pg.fail(rel.Target, err, false)
	if d == nil {
		return
	}
	pg.fail(opc.RelsName(rel.Target), d.RelsErr, false)
	pg.text.Removed += d.Removed
	pg.external += d.External
	pg.lost.Merge(&d.Lost)
	pg.place(sh, g)
	frame := sh.xfrm.Local().Then(g.m)
	at := len(pg.blocks)
	blocks, taken, cut := d.Blocks(pg.text.Budget)
	pg.text.Taken += taken
	for i := range blocks {
		blocks[i].SetDisplayWhole(sh.reasons)
		blocks[i].Loc.BBox = bbox(sh)
		if box := d.Items[i].Box; box.Set && sh.xfrm.Set {
			if r, _, ok := box.Local().Then(frame).Bounds(box.W, box.H); ok {
				blocks[i].Loc.BBox = gofastcore.Rect{X0: round(r.X0), Y0: round(r.Y0), X1: round(r.X1), Y1: round(r.Y1)}
			}
		}
	}
	pg.blocks = append(pg.blocks, blocks...)
	// What the actions of its text do, read as text after it.
	pg.programs += d.Programs
	pg.giveText(sh, d.Actions, d.NotText)
	if cut {
		s.Abort(warn.ErrText)
	}
	if len(pg.blocks) > at {
		pg.add(sh, g, at, false)
	}
}

// ownOfSheet reports whether a shape is a layout's or a master's own (not
// a placeholder, which only says what a slide's takes after): its table,
// chart or diagram is read, and shown on every slide that uses the layout
// or master, as its text and pictures are.
func (pg *page) ownOfSheet(sh *props) bool {
	return (pg.role == roleLayout || pg.role == roleMaster) && !sh.ph.has
}
