package outside

import (
	"strconv"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
)

// A relationship outside the package counts unless it is a hyperlink or
// has no target: one with no target refers to nothing.
func TestCounts(t *testing.T) {
	const image = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"
	const link = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
	for _, c := range []struct {
		rel  opc.Rel
		want bool
	}{
		{opc.Rel{ID: "rId1", Type: image, Target: "file:///C:/logo.png", External: true}, true},
		{opc.Rel{ID: "rId1", Type: image, Target: "", External: true}, false},
		{opc.Rel{Type: image, External: true}, false},
		{opc.Rel{ID: "rId1", Type: link, Target: "https://example.org/", External: true}, false},
		{opc.Rel{ID: "rId1", Type: image, Target: "word/media/image1.png"}, false},
	} {
		if got := Counts(c.rel); got != c.want {
			t.Errorf("Counts(%+v) = %v, want %v", c.rel, got, c.want)
		}
	}
	rels := map[string]opc.Rel{
		"rId1": {ID: "rId1", Type: image, Target: "", External: true},
		"":     {Type: image, External: true},
	}
	var p Places
	if p.Use(rels, []byte("rId1")) || p.Total(rels) != 0 {
		t.Errorf("relationships with no target: %d places", p.Total(rels))
	}
}

// Content in two forms with many objects: each element of the second
// form that names one of the first form's relationships is not counted
// again, and the reading takes time in proportion to the elements, not
// to their square (100,000 objects took 6 to 17 s; now a twentieth of
// a second).
func TestAgainLongStretch(t *testing.T) {
	const object = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/oleObject"
	const n = 100_000
	rels := make(map[string]opc.Rel, n)
	ids := make([][]byte, n)
	for i := range ids {
		id := "rId" + strconv.Itoa(i+1)
		ids[i] = []byte(id)
		rels[id] = opc.Rel{ID: id, Type: object, Target: "file:///C:/books/" + id + ".xlsx", External: true}
	}
	start := time.Now()
	var p Places
	mark := p.Mark()
	for _, id := range ids {
		p.Use(rels, id) // the first form
	}
	held := p.Again(mark)
	for _, id := range ids {
		if p.Use(rels, id) { // the second form: the same objects
			t.Fatalf("%s counted again", id)
		}
	}
	p.Restore(held)
	if p.N() != n || p.Total(rels) != n {
		t.Errorf("%d places, total %d; want %d", p.N(), p.Total(rels), n)
	}
	// A relationship the first form did not name is a place of its own.
	rels["rIdNew"] = opc.Rel{ID: "rIdNew", Type: object, Target: "file:///C:/new.xlsx", External: true}
	held = p.Again(mark)
	if !p.Use(rels, []byte("rIdNew")) {
		t.Error("a new relationship in the second form was not counted")
	}
	p.Restore(held)
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("%d objects in two forms took %v", n, d)
	}
}
