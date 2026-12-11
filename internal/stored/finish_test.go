package stored

import (
	"context"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// A stored part that holds pictures and no text says part.image_only,
// as a slide of pictures does; one that holds nothing, part.no_text; one
// with text, neither (A15: a master no slide uses may hold pictures
// alone).
func TestFinishSaysWhatThePartHolds(t *testing.T) {
	for _, c := range []struct {
		name   string
		blocks []gofastcore.Block
		want   string
	}{
		{"pictures", []gofastcore.Block{{Kind: gofastcore.KindImage, Image: &gofastcore.Image{ID: "a"}}}, gofastcore.WarnPartImageOnly},
		{"nothing", nil, gofastcore.WarnPartNoText},
		{"text", []gofastcore.Block{{Kind: gofastcore.KindImage, Image: &gofastcore.Image{ID: "a"}}, {Kind: gofastcore.KindFooter, Text: "x"}}, ""},
	} {
		p := NewPart(context.Background(), 2)
		p.Blocks = c.blocks
		p.Finish()
		got := ""
		for _, w := range p.Warnings {
			got += w.Code
		}
		if got != c.want {
			t.Errorf("%s: warnings %q, want %q", c.name, got, c.want)
		}
	}
}
