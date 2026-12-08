package sml

import (
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
)

// A sheet's page headers and footers (headerFooter: oddHeader, oddFooter,
// evenHeader, evenFooter, firstHeader, firstFooter) are what it prints at
// the top and the bottom of each page. They are header and footer blocks
// of the sheet's part, the headers before its cells and the footers
// after, as a Word document's are, which the renderers leave out unless
// asked for. Their text is written in a code of its own (headerText).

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
		text, removed := clean.String([]byte(headerText(string(sh.raw))), clean.Prose)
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

// headerText reads the code of a sheet's header or footer: its left,
// centre and right sections (&L, &C, &R; text before any is the centre's)
// given in that order, a tab between two, with the fields Excel fills in
// as its own dialog names them (&P "&[Page]", &N "&[Pages]", &D
// "&[Date]", &T "&[Time]", &F "&[File]", &A "&[Tab]", &Z "&[Path]", &G
// "&[Picture]"), "&&" a single "&", and what sets how the text looks
// (fonts, sizes, colours, bold and the like) left out.
func headerText(code string) string {
	var sections [3]strings.Builder
	cur := 1
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c != '&' || i+1 == len(code) {
			sections[cur].WriteByte(c)
			continue
		}
		i++
		switch d := code[i]; {
		case d == '&':
			sections[cur].WriteByte('&')
		case d == 'L':
			cur = 0
		case d == 'C':
			cur = 1
		case d == 'R':
			cur = 2
		case d == '"':
			// A font: &"name,style".
			if j := strings.IndexByte(code[i+1:], '"'); j >= 0 {
				i += j + 1
			} else {
				i = len(code)
			}
		case d >= '0' && d <= '9':
			// A size in points.
			for i+1 < len(code) && code[i+1] >= '0' && code[i+1] <= '9' {
				i++
			}
		case d == 'K':
			// A colour: six hexadecimal digits, or a theme colour and
			// a tint (01+050).
			i += min(6, len(code)-i-1)
		default:
			if f, ok := headerFields[d]; ok {
				sections[cur].WriteString(f)
			}
			// Anything else sets how the text looks: bold (&B), italic
			// (&I), underlined (&U, &E), struck (&S), raised (&X),
			// lowered (&Y), outlined (&O), shadowed (&H).
		}
	}
	var parts []string
	for i := range sections {
		if t := strings.TrimSpace(sections[i].String()); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\t")
}

// headerFields are the fields of a header's code, as Excel's dialog
// writes them.
var headerFields = map[byte]string{
	'P': "&[Page]", 'N': "&[Pages]", 'D': "&[Date]", 'T': "&[Time]",
	'F': "&[File]", 'A': "&[Tab]", 'Z': "&[Path]", 'G': "&[Picture]",
}
