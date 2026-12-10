package opc

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// A part the scanner stops at, at a document type declaration with an
// internal subset before any token, is read again from its start with
// Markup (Again): the reader reads it as the first time, and is given
// the same tokens a part without the declaration gives, but for the
// comments, processing instructions and declaration it passes over. The
// declaration is counted once, and the comments' and processing
// instructions' bytes are not counted as text. A part read to its end,
// or one the scanner stopped in for another reason, is not read again.
func TestAgain(t *testing.T) {
	part := func(name, xml string) string {
		return `<pkg:part pkg:name="/` + name + `" pkg:contentType="x"><pkg:xmlData>` + xml + `</pkg:xmlData></pkg:part>`
	}
	flat := `<pkg:package ` + pkgNS + `>` +
		part("dtd.xml", `<!-- \xff --><!DOCTYPE a [<!ENTITY e "x"><!-- ]> -->]><?p q?><a>t &e;<!-- c --><b/></a>`) +
		part("plain.xml", `<!-- c --><a>t &e;<b/></a>`) +
		part("broken.xml", `<a><b></a>`) + `</pkg:package>`
	flat = strings.Replace(flat, `\xff`, "\xff", 1)
	var r Replaced
	p := openFlat(t, flat, noLimits)
	p.CountReplaced(&r)
	read := func(name string) (tokens string, again int) {
		var s xmlscan.Scanner
		c, err := p.Scan(name, &s, nil)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for {
			b.Reset()
			for k := s.Next(); k != xmlscan.EOF; k = s.Next() {
				switch k {
				case xmlscan.Start:
					b.WriteString("<" + string(s.Local()) + ">")
				case xmlscan.End:
					b.WriteString("</>")
				case xmlscan.Text:
					b.Write(s.Text())
				}
			}
			if !p.Again(c) {
				break
			}
			again++
		}
		c.Close()
		return b.String(), again
	}
	if got, again := read("dtd.xml"); got != "<a>t &e;<b></></>" || again != 1 {
		t.Errorf("a declaration: %q, read again %d times", got, again)
	}
	if got := r.Total(); got.Doctypes != 1 || got.Malformed[xmlscan.RuleEntity] != 1 || got.InvalidUTF8 != 0 {
		t.Errorf("counts %+v", got)
	}
	if got, again := read("plain.xml"); got != "<a>t &e;<b></></>" || again != 0 {
		t.Errorf("no declaration: %q, read again %d times", got, again)
	}
	if _, again := read("broken.xml"); again != 0 {
		t.Errorf("malformed: read again %d times", again)
	}
	// The part counts once however often it is read.
	read("dtd.xml")
	if got := r.Total(); got.Doctypes != 1 {
		t.Errorf("read twice: %d declarations", got.Doctypes)
	}
}
