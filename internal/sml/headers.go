package sml

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/headercode"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
)

// A sheet's page headers and footers (headerFooter: oddHeader, oddFooter,
// evenHeader, evenFooter, firstHeader, firstFooter) are what it prints at
// the top and the bottom of each page. They are header and footer blocks
// of the sheet's part, the headers before its cells and the footers
// after, as a Word document's are, which the renderers leave out unless
// asked for. Their text is written in a code of its own, which
// go-fast-core's headercode reads.

// pageText is a header or footer of a sheet.
type pageText struct {
	kind   gofastcore.Kind
	text   string
	hidden bool // the sheet does not use it: an even page's where odd and even pages do not differ
}

// readHeaderFooter reads headerFooter, whose Start is current.
func (sh *sheet) readHeaderFooter(s *xmlscan.Scanner) {
	differOddEven, differFirst := false, false
	if v, ok := s.Attr(xmlscan.NoSpace, "differentOddEven"); ok {
		differOddEven = isTrue(v)
	}
	if v, ok := s.Attr(xmlscan.NoSpace, "differentFirst"); ok {
		differFirst = isTrue(v)
	}
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start || s.Space() != ns.Sheet {
			continue
		}
		local := string(s.Local())
		var t pageText
		switch local {
		case "oddHeader", "evenHeader", "firstHeader":
			t.kind = gofastcore.KindHeader
		case "oddFooter", "evenFooter", "firstFooter":
			t.kind = gofastcore.KindFooter
		default:
			s.Skip()
			continue
		}
		t.hidden = strings.HasPrefix(local, "even") && !differOddEven || strings.HasPrefix(local, "first") && !differFirst
		sh.raw = s.AppendText(sh.raw[:0])
		text, removed := clean.String([]byte(headercode.Text(string(sh.raw))), clean.Prose)
		sh.removed += removed
		if t.text = text; t.text != "" {
			sh.pageTexts = append(sh.pageTexts, t)
		}
	}
}

// pageBlocks returns the sheet's headers and footers as blocks, each
// taken from the text the document may hold.
func (sh *sheet) pageBlocks(kind gofastcore.Kind) []gofastcore.Block {
	var out []gofastcore.Block
	for _, t := range sh.pageTexts {
		if t.kind != kind {
			continue
		}
		if !sh.room.Take(gofastcore.BlockCost + len(t.text)) {
			if sh.cut == "" {
				sh.cut = gofastcore.TextLimitMessage("")
			}
			break
		}
		b := gofastcore.Block{Kind: kind, Text: t.text}
		if t.hidden {
			b.SetDisplayWhole(gofastcore.DisplayHidden)
		}
		out = append(out, b)
	}
	return out
}
