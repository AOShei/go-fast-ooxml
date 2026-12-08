package pml

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/order"
	"github.com/go-fast-docs/go-fast-ooxml/internal/dml"
)

type item = order.Item

// rank says where an item in the given box is, as far as order goes.
func (pg *page) rank(box dml.Rect, boxed bool) uint8 {
	if pg.role.paper() {
		return order.Rank(order.Rect(box), boxed, pg.p.paperWidth, pg.p.paperHeight)
	}
	return order.Rank(order.Rect(box), boxed, pg.p.width, pg.p.height)
}

// arrange returns the page's blocks in reading order: the title first,
// then the rest by where they are on the slide. A group is read as one
// thing, at the place of the group, and so is whatever a top-level shape
// holds.
func (pg *page) arrange() []gofastcore.Block {
	pg.targets = pg.targets[:0]
	if len(pg.blocks) == 0 {
		return nil
	}
	// The units: runs of shapes that belong to one top-level shape.
	var units, members []item
	title := -1
	for i := 0; i < len(pg.shapes); {
		j := i
		u := item{First: len(members)}
		boxed := false
		for ; j < len(pg.shapes) && pg.shapes[j].unit == pg.shapes[i].unit; j++ {
			sh := &pg.shapes[j]
			if sh.first == sh.end {
				continue
			}
			members = append(members, item{Box: order.Rect(sh.box), Rank: pg.rank(sh.box, sh.boxed), First: sh.first, End: sh.end})
			if sh.boxed {
				if !boxed {
					u.Box, boxed = order.Rect(sh.box), true
				} else {
					u.Box = order.Rect{X0: min(u.Box.X0, sh.box.X0), Y0: min(u.Box.Y0, sh.box.Y0), X1: max(u.Box.X1, sh.box.X1), Y1: max(u.Box.Y1, sh.box.Y1)}
				}
			}
			if sh.title && title < 0 {
				title = len(units)
			}
		}
		u.End, u.Rank = len(members), pg.rank(dml.Rect(u.Box), boxed)
		if u.End > u.First {
			units = append(units, u)
		}
		i = j
	}
	out := make([]gofastcore.Block, 0, len(pg.blocks))
	var at []int // where each block went, for comments anchored to shapes
	if pg.anchors {
		at = make([]int, len(pg.blocks))
		for i := range at {
			at[i] = -1
		}
	}
	emit := func(u item) {
		inside := members[u.First:u.End]
		if len(inside) > 1 {
			order.Sort(inside)
		}
		for _, m := range inside {
			if at != nil {
				for k := m.First; k < m.End; k++ {
					at[k] = len(out) + k - m.First
				}
			}
			out = append(out, pg.blocks[m.First:m.End]...)
		}
	}
	if title >= 0 {
		emit(units[title])
		units = append(units[:title], units[title+1:]...)
	}
	order.Sort(units)
	for _, u := range units {
		emit(u)
	}
	if at != nil {
		for _, r := range pg.ids {
			end := -1
			for k := r.first; k < r.end; k++ {
				end = max(end, at[k]+1)
			}
			if end > 0 {
				pg.targets = append(pg.targets, target{id: r.id, start: -1, end: end})
			}
		}
		for _, x := range pg.texts {
			if a := at[x.block]; a >= 0 {
				pg.targets = append(pg.targets, target{id: x.id, start: x.start, end: a + 1})
			}
		}
	}
	return out
}

// target is a place a comment anchored to a shape may go: after the last
// block of the shape or group with the identifier (start -1), or after
// a block of the shape's text that begins at start in that text. end is
// the place in the slide's blocks after it.
type target struct {
	id    int64
	start int
	end   int
}

// find returns the place in the slide's blocks after which a comment
// anchored to the shape or group goes, or -1 if nothing on the slide is
// that shape. A comment anchored to a range of the shape's text (cp
// at least 0) goes after the block that holds the range's first
// character; if no block of the text is found, after the shape.
func find(targets []target, id int64, cp int) int {
	whole, best, bestStart := -1, -1, -1
	for _, t := range targets {
		switch {
		case t.id != id:
		case t.start < 0:
			if whole < 0 {
				whole = t.end
			}
		case cp >= 0 && t.start <= cp && t.start >= bestStart:
			best, bestStart = t.end, t.start
		}
	}
	if best >= 0 {
		return best
	}
	return whole
}
