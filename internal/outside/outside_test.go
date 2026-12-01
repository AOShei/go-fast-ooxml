package outside

import (
	"testing"

	"github.com/AOShei/go-fast-ooxml/internal/opc"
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
