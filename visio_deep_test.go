package gofastooxml_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// Visio groups nested more than 64 deep: the shapes in them are read
// without recursion, as shapes of the group 64 deep, in its coordinates
// (internal/vsd: reader.flat, page.walkFlat). On the main branch they were
// left out, with all they held.

// visioDeepWarning is the warning for n shapes in groups nested more than
// 64 deep.
func visioDeepWarning(n int) string {
	unit := "shapes"
	if n == 1 {
		unit = "shape"
	}
	return fmt.Sprintf("shapes in groups nested more than 64 deep were read without recursion: placed as the group 64 deep around them places its own shapes, without the transforms of the groups in it (%d %s)", n, unit)
}

// limitWarnings returns the messages of the part's limit.exceeded warnings.
func limitWarnings(p gofastcore.Part) []string {
	var out []string
	for _, w := range p.Warnings {
		if w.Code == gofastcore.WarnLimitExceeded {
			if w.Severity != gofastcore.SeverityError {
				out = append(out, "not an error: "+w.Message)
				continue
			}
			out = append(out, w.Message)
		}
	}
	return out
}

// The text of every level of groups nested 70 and 600 deep is read, in
// the order of the part, and a comment on a shape or group follows the
// blocks of the shapes it holds, at any depth. Each group k holds group
// k+1, then a shape "leaf k"; the innermost holds "deepest".
func TestVisioDeepGroups(t *testing.T) {
	for _, n := range []int{70, 600} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			inner := `<Shape ID="9999" Type="Shape"><Text>deepest</Text></Shape>`
			for k := n; k >= 1; k-- {
				inner = fmt.Sprintf(`<Shape ID="%d" Type="Group"><Text>group %d</Text><Shapes>%s<Shape ID="%d" Type="Shape"><Text>leaf %d</Text></Shape></Shapes></Shape>`, k, k, inner, 10000+k, k)
			}
			comments := `<AuthorList><AuthorEntry ID="0" Name="Ann" Initials="A"/></AuthorList><CommentList>` +
				`<CommentEntry AuthorID="0" PageID="0" ShapeID="66" Date="2026-12-11T10:00:00">On group 66.</CommentEntry>` +
				`<CommentEntry AuthorID="0" PageID="0" ShapeID="10065" Date="2026-12-11T10:00:00">On leaf 65.</CommentEntry>` +
				`<CommentEntry AuthorID="0" PageID="0" ShapeID="3" Date="2026-12-11T10:00:00">On group 3.</CommentEntry>` +
				`<CommentEntry AuthorID="0" PageID="0" ShapeID="9999" Date="2026-12-11T10:00:00">On the deepest.</CommentEntry></CommentList>`
			doc := visio(t, ooxmltest.Visio{Comments: comments, Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: inner}}}, nil)
			p := doc.Parts[0]
			var want []string
			for k := 1; k <= n; k++ {
				want = append(want, fmt.Sprintf("paragraph group %d", k))
			}
			want = append(want, "paragraph deepest", "note On the deepest.")
			for k := n; k >= 1; k-- {
				want = append(want, fmt.Sprintf("paragraph leaf %d", k))
				switch k {
				case 66:
					want = append(want, "note On group 66.")
				case 65:
					want = append(want, "note On leaf 65.")
				case 3:
					want = append(want, "note On group 3.")
				}
			}
			sameLines(t, "blocks", lines(p), want)
			// Shapes in more than 64 groups: groups 66 to n, the leaves of
			// groups 65 to n, and the deepest.
			sameLines(t, "limits", limitWarnings(p), []string{visioDeepWarning((n - 65) + (n - 64) + 1)})
		})
	}
}

// A shape past the bound is placed by the group 64 deep: the transforms
// of the groups 65 deep and more are not applied. Each group k is moved by
// a tenth of an inch from the one around it, and holds group k+1 and a
// shape "leaf k" at its lower left corner: leaf k is a tenth of an inch
// times k from the page's left edge to 64, and at 64 tenths past.
func TestVisioDeepGroupsPlaced(t *testing.T) {
	const n = 70
	inner := ""
	for k := n; k >= 1; k-- {
		inner = fmt.Sprintf(`<Shape ID="%d" Type="Group"><Cell N="PinX" V="0.1"/><Cell N="PinY" V="0.1"/><Cell N="Width" V="1"/><Cell N="Height" V="1"/><Cell N="LocPinX" V="0"/><Cell N="LocPinY" V="0"/><Shapes>%s%s</Shapes></Shape>`,
			k, inner, ooxmltest.VisioShape(1000+k, 0, 0, 0.1, 0.1, ooxmltest.VisioText(fmt.Sprintf("leaf %d", k))))
	}
	doc := visio(t, ooxmltest.Visio{Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: inner}}}, nil)
	p := doc.Parts[0]
	if len(p.Blocks) != n {
		t.Fatalf("%d blocks: %q", len(p.Blocks), lines(p))
	}
	for _, b := range p.Blocks {
		var k int
		if _, err := fmt.Sscanf(b.Text, "leaf %d", &k); err != nil {
			t.Fatalf("block %q", b.Text)
		}
		round := func(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }
		x := round(7.2 * float64(min(k, 64)))
		if got := b.Loc.BBox.X0; got != x || b.Loc.BBox.X1 != round(x+7.2) {
			t.Errorf("leaf %d at %+v, want from %g", k, b.Loc.BBox, x)
		}
	}
	sameLines(t, "limits", limitWarnings(p), []string{visioDeepWarning((n - 65) + (n - 64))})
}

// The shapes of instances of masters nested past the bound take after the
// shapes of their own master, not of the master of the group 64 deep or
// any other: group k is an instance of master k, whose one group holds a
// shape of the text "master k", but for k a multiple of 3, and 65, which
// are groups of no master, whose shape takes after the nearest instance
// around them (for 65 and 66, the group 64 deep: above the shapes read
// flat). Each holds a shape of its master's (MasterShape 2), then the
// next group. A drawing's master whose shapes nest 70 or 600 deep has an
// instance whose shapes take after its shapes at each depth.
func TestVisioDeepMasterGroups(t *testing.T) {
	for _, n := range []int{70, 600} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			instance := func(k int) bool { return k%3 != 0 && k != 65 }
			var masters []ooxmltest.VisioMaster
			for k := 1; k <= n; k++ {
				masters = append(masters, ooxmltest.VisioMaster{Name: fmt.Sprint("M", k),
					Shapes: fmt.Sprintf(`<Shape ID="1" Type="Group"><Shapes><Shape ID="2" Type="Shape"><Text>master %d</Text></Shape></Shapes></Shape>`, k)})
			}
			// Master n+1 nests n deep, a shape of the text "deep k" at
			// each depth k; its instance holds a shape after each.
			deep, sub := "", ""
			for k := n; k >= 1; k-- {
				deep = fmt.Sprintf(`<Shape ID="%d" Type="Group"><Text>deep %d</Text><Shapes>%s</Shapes></Shape>`, 100+k, k, deep)
			}
			for _, k := range []int{2, 64, 65, 66, n} {
				sub += fmt.Sprintf(`<Shape ID="%d" MasterShape="%d"/>`, 50000+k, 100+k)
			}
			masters = append(masters, ooxmltest.VisioMaster{Name: "Deep", Shapes: deep})

			inner := ""
			for k := n; k >= 1; k-- {
				m := ""
				if instance(k) {
					m = fmt.Sprintf(` Master="%d"`, k)
				}
				inner = fmt.Sprintf(`<Shape ID="%d" Type="Group"%s><Shapes><Shape ID="%d" MasterShape="2"/>%s</Shapes></Shape>`, 10*k, m, 10*k+1, inner)
			}
			page := inner + fmt.Sprintf(`<Shape ID="1" Type="Group" Master="%d"><Shapes>%s</Shapes></Shape>`, n+1, sub)
			doc := visio(t, ooxmltest.Visio{Masters: masters, Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: page}}}, nil)
			p := doc.Parts[0]
			var want []string
			for k := 1; k <= n; k++ {
				m := k
				for !instance(m) {
					m--
				}
				want = append(want, fmt.Sprintf("paragraph master %d", m))
			}
			want = append(want, "paragraph deep 1")
			for _, k := range []int{2, 64, 65, 66, n} {
				want = append(want, fmt.Sprintf("paragraph deep %d", k))
			}
			sameLines(t, "blocks", lines(p), want)
			// On the page, the groups 66 to n and the shapes in groups
			// 65 to n.
			sameLines(t, "limits", limitWarnings(p), []string{visioDeepWarning((n - 65) + (n - 64))})
			// The master's: depths 66 to n (the shape of depth k is in
			// k-1 groups).
			found := false
			for _, w := range doc.AllWarnings() {
				found = found || w.Message == visioDeepWarning(n-65)
			}
			if !found {
				t.Errorf("the deep master's shapes are not said: %+v", doc.AllWarnings())
			}
		})
	}
}

// TestVisioDeepGroupsHostile: groups nested a million elements deep (half
// a million groups, each a Shape and its Shapes) are read without the
// recursion of the reader growing with the depth, which would end the
// process. The bound on the shapes of a page (262,144) is reached first:
// the shape of a text "Deep" inside 200,000 groups is read, the innermost
// one is not, and the page says both bounds. What reading it allocates,
// garbage too, bounds what it held at once: no more than 16 MB, or than
// reading the same elements side by side, not nested, allocates, with an
// eighth to spare. It runs without the race detector, as
// TestDeepPartsHostile does.
func TestVisioDeepGroupsHostile(t *testing.T) {
	if underRace || testing.Short() {
		t.Skip("builds files of a million elements, read without the race detector")
	}
	const levels = 500_000
	build := func(nested bool) []byte {
		var b strings.Builder
		for k := 1; k <= levels; k++ {
			text := ""
			if k == 200_001 {
				text = `<Text>Deep</Text>`
			}
			fmt.Fprintf(&b, `<Shape ID="%d" Type="Group">%s<Shapes>`, k, text)
			if !nested {
				b.WriteString(`</Shapes></Shape>`)
			}
		}
		b.WriteString(`<Shape ID="0" Type="Shape"><Text>Inmost</Text></Shape>`)
		if nested {
			for k := 1; k <= levels; k++ {
				b.WriteString(`</Shapes></Shape>`)
			}
		}
		return ooxmltest.Visio{Pages: []ooxmltest.VisioPage{{Name: "P", Shapes: b.String()}}}.Package().Bytes()
	}
	read := func(data []byte) (*gofastcore.Document, uint64) {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		var doc *gofastcore.Document
		var err error
		within(t, 2*time.Minute, "nested groups", func() { doc, err = extract(t, data, nil) })
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Fatal(err)
		}
		return doc, after.TotalAlloc - before.TotalAlloc
	}
	data := build(true)
	doc, alloc := read(data)
	_, flat := read(build(false))
	t.Logf("%d levels, %d KB: %d MB allocated; side by side %d MB", levels, len(data)>>10, alloc>>20, flat>>20)
	if ceiling := max(16<<20, flat+flat/8); alloc > ceiling {
		t.Errorf("reading it allocated %d MB, more than %d MB", alloc>>20, ceiling>>20)
	}
	ooxmltest.CheckDocument(t, doc)
	p := doc.Parts[0]
	sameLines(t, "blocks", lines(p), []string{"paragraph Deep"})
	// The page's shapes are the groups 1 to 262,144, inside 0 to 262,143
	// groups; those inside 65 or more are read flat.
	sameLines(t, "limits", limitWarnings(p), []string{"shapes of a page or master past 262144 were not read (1 shape)", visioDeepWarning(262144 - 65)})
}
