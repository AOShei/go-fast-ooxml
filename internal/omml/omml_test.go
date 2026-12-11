package omml_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/omml"
)

const head = `<m:oMath xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math" xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`

func linear(t testing.TB, xml string) string {
	t.Helper()
	var s xmlscan.Scanner
	s.ResetBytes([]byte(xml), &xmlscan.Options{Spaces: ns.Spaces})
	for s.Next() != xmlscan.Start {
	}
	out := string(omml.Linear(&s, nil))
	if s.Err() != nil {
		t.Fatalf("%v", s.Err())
	}
	return out
}

func r(text string) string { return `<m:r><m:t>` + text + `</m:t></m:r>` }
func e(x string) string    { return `<m:e>` + x + `</m:e>` }

func TestLinear(t *testing.T) {
	cases := []struct{ name, xml, want string }{
		{"text", r("E=mc"), "E=mc"},
		{"exponent", `<m:sSup>` + e(r("x")) + `<m:sup>` + r("2") + `</m:sup></m:sSup>`, "x^2"},
		{"exponent of a sum", `<m:sSup>` + e(r("e")) + `<m:sup>` + r("-x") + `</m:sup></m:sSup>`, "e^(-x)"},
		{"subscript and exponent", `<m:sSubSup>` + e(r("x")) + `<m:sub>` + r("i") + `</m:sub><m:sup>` + r("10") + `</m:sup></m:sSubSup>`, "x_i^10"},
		{"two letters as a base", `<m:sSub>` + e(r("ab")) + `<m:sub>` + r("1") + `</m:sub></m:sSub>`, "(ab)_1"},
		{"fraction", `<m:f><m:num>` + r("a+b") + `</m:num><m:den>` + r("2") + `</m:den></m:f>`, "(a+b)/2"},
		// What is not one of a structure's arguments (an element of another
		// name, a second of one it has one of, a run directly inside it) is
		// kept in the file's order: with the argument before it, or before
		// the structure when none is.
		{"fraction with a part of no such name", `<m:f><m:nu>` + r("0") + `</m:nu></m:f>`, "0 /"},
		{"fraction with two numerators", `<m:f><m:num>` + r("a") + `</m:num><m:num>` + r("b") + `</m:num><m:den>` + r("c") + `</m:den></m:f>`, "(a b)/c"},
		{"subscript with an exponent", `<m:sSub>` + e(r("x")) + `<m:sub>` + r("i") + `</m:sub><m:sup>` + r("2") + `</m:sup></m:sSub>`, "x_(i 2)"},
		{"exponent with a run for a base", `<m:sSup>` + r("b") + `<m:sup>` + r("2") + `</m:sup></m:sSup>`, "b ^2"},
		{"exponent with an empty base and a run", `<m:sSup><m:e/>` + r("b") + `<m:sup>` + r("2") + `</m:sup></m:sSup>`, "b^2"},
		{"subscript and exponent with a run between", `<m:sSubSup>` + e(r("x")) + r("y") + `<m:sub>` + r("i") + `</m:sub><m:sup>` + r("2") + `</m:sup></m:sSubSup>`, "(x y)_i^2"},
		{"scripts before with a run first", `<m:sPre>` + r("y") + `<m:sub>` + r("i") + `</m:sub><m:sup>` + r("2") + `</m:sup>` + e(r("x")) + `</m:sPre>`, "y _i^2x"},
		{"sum with a run first", `<m:nary>` + r("k") + `<m:sub>` + r("i") + `</m:sub><m:sup>` + r("n") + `</m:sup>` + e(r("x")) + `</m:nary>`, "k ∫_i^n▒x"},
		{"root with a structure inside", `<m:rad><m:deg>` + r("n") + `</m:deg><m:f><m:num>` + r("1") + `</m:num><m:den>` + r("2") + `</m:den></m:f>` + e(r("x")) + `</m:rad>`, "√(n 1/2&x)"},
		{"exponent with a tracked insertion in it", `<m:sSup>` + e(r("x")) + `<w:ins w:id="1">` + r("y") + `</w:ins><m:sup>` + r("2") + `</m:sup></m:sSup>`, "(x y)^2"},
		{"exponent before its base", `<m:sSup><m:sup>` + r("2") + `</m:sup>` + e(r("x")) + `</m:sSup>`, "^(2 x)"},
		{"fraction in an element of no vocabulary", `<x:f xmlns:x="urn:example:x"><m:num>` + r("0") + `</m:num></x:f>`, "0"},
		{"run with a run in an unknown element", `<m:r><m:t>a</m:t><x:y xmlns:x="urn:example:x"><m:t>b</m:t></x:y></m:r>`, "ab"},
		{"deleted text", r("a") + `<w:del w:id="2">` + r("b") + `</w:del>`, "a"},
		{"limit with a run between", `<m:limLow>` + e(r("lim")) + r("s") + `<m:lim>` + r("0") + `</m:lim></m:limLow>`, "(lim s)┬0"},
		{"linear fraction", `<m:f><m:fPr><m:type m:val="lin"/></m:fPr><m:num>` + r("1") + `</m:num><m:den>` + r("n") + `</m:den></m:f>`, "1∕n"},
		{"binomial", `<m:d><m:e><m:f><m:fPr><m:type m:val="noBar"/></m:fPr><m:num>` + r("n") + `</m:num><m:den>` + r("k") + `</m:den></m:f></m:e></m:d>`, "(n¦k)"},
		{"square root", `<m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/>` + e(r("x+1")) + `</m:rad>`, "√(x+1)"},
		{"cube root", `<m:rad><m:deg>` + r("3") + `</m:deg>` + e(r("x")) + `</m:rad>`, "∛x"},
		{"nth root", `<m:rad><m:deg>` + r("n") + `</m:deg>` + e(r("x")) + `</m:rad>`, "√(n&x)"},
		{"sum", `<m:nary><m:naryPr><m:chr m:val="∑"/></m:naryPr><m:sub>` + r("i=1") + `</m:sub><m:sup>` + r("n") + `</m:sup>` +
			e(`<m:sSub>`+e(r("x"))+`<m:sub>`+r("i")+`</m:sub></m:sSub>`) + `</m:nary>`, "∑_(i=1)^n▒(x_i)"},
		{"integral", `<m:nary><m:naryPr><m:subHide m:val="1"/><m:supHide m:val="1"/></m:naryPr><m:sub/><m:sup/>` + e(r("f")) + `</m:nary>`, "∫▒f"},
		{"brackets", `<m:d><m:dPr><m:begChr m:val="["/><m:endChr m:val="]"/></m:dPr>` + e(r("a")) + e(r("b")) + `</m:d>`, "[a│b]"},
		{"no opening bracket", `<m:d><m:dPr><m:begChr m:val=""/><m:endChr m:val="}"/></m:dPr>` + e(r("x")) + `</m:d>`, "x}"},
		{"function", `<m:func><m:fName>` + r("sin") + `</m:fName>` + e(r("θ")) + `</m:func>`, "sin\u2061θ"},
		{"limit", `<m:func><m:fName><m:limLow>` + e(r("lim")) + `<m:lim>` + r("n→∞") + `</m:lim></m:limLow></m:fName>` + e(r("a")) + `</m:func>`,
			"lim┬(n→∞)\u2061a"},
		{"accent", `<m:acc>` + e(r("x")) + `</m:acc>`, "x\u0302"},
		{"overbar", `<m:bar><m:barPr><m:pos m:val="top"/></m:barPr>` + e(r("AB")) + `</m:bar>`, "¯(AB)"},
		{"matrix", `<m:m><m:mr>` + e(r("a")) + e(r("b")) + `</m:mr><m:mr>` + e(r("c")) + e(r("d")) + `</m:mr></m:m>`, "■(a&b@c&d)"},
		{"equation array", `<m:eqArr>` + e(r("x=1")) + e(r("y=2")) + `</m:eqArr>`, "█(x=1@y=2)"},
		{"ordinary text", `<m:r><m:rPr><m:nor/></m:rPr><m:t>if </m:t></m:r>` + r("x>0"), `"if "x>0`},
		{"a structure then a letter", `<m:sSup>` + e(r("x")) + `<m:sup>` + r("k") + `</m:sup></m:sSup><m:sSup>` + e(r("a")) + `<m:sup>` + r("n") + `</m:sup></m:sSup>` + r("+1"), "x^k a^n+1"},
		{"a fraction then brackets", `<m:f><m:num>` + r("1") + `</m:num><m:den>` + r("2") + `</m:den></m:f><m:d>` + e(r("α+β")) + `</m:d>`, "1/2 (α+β)"},
		{"properties are not text", `<m:ctrlPr><w:rPr><w:rFonts w:ascii="Cambria Math"/></w:rPr></m:ctrlPr>` + r("y"), "y"},
	}
	for _, c := range cases {
		if got := linear(t, head+c.xml+`</m:oMath>`); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// Equations of a display are on lines of their own.
	para := `<m:oMathPara xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"><m:oMathParaPr><m:jc m:val="center"/></m:oMathParaPr>` +
		`<m:oMath>` + r("a=1") + `</m:oMath><m:oMath>` + r("b=2") + `</m:oMath></m:oMathPara>`
	if got := linear(t, para); got != "a=1\nb=2" {
		t.Errorf("display: %q", got)
	}
}

// Every character of the equation's text is in its linear form, in order.
func FuzzLinear(f *testing.F) {
	f.Add(head + `<m:f><m:num>` + r("a") + `</m:num><m:den><m:sSup>` + e(r("b")) + `<m:sup>` + r("2") + `</m:sup></m:sSup></m:den></m:f></m:oMath>`)
	f.Add(head + `<m:nary><m:sub>` + r("i") + `</m:sub>` + e(`<m:d>`+e(r("x"))+`</m:d>`) + `</m:nary></m:oMath>`)
	f.Fuzz(func(t *testing.T, xml string) {
		var s xmlscan.Scanner
		s.ResetBytes([]byte(xml), &xmlscan.Options{Spaces: ns.Spaces})
		for k := s.Next(); k != xmlscan.Start; k = s.Next() {
			if k == xmlscan.EOF {
				return
			}
		}
		out := string(omml.Linear(&s, nil))
		if s.Err() != nil {
			return
		}
		// The text of the m:t elements in the element read, read again:
		// all of it but deleted text, whatever surrounds it.
		if inProps(xml) {
			return
		}
		var text strings.Builder
		var t2 xmlscan.Scanner
		t2.ResetBytes([]byte(xml), &xmlscan.Options{Spaces: ns.Spaces})
		for t2.Next() != xmlscan.Start {
		}
		mathText(&t2, &text)
		if !subsequence(text.String(), out) {
			t.Fatalf("%q is not in %q", text.String(), out)
		}
	})
}

// mathText appends the text of the m:t elements of the element whose
// Start is current, and reads to its end: all of them, wherever they are,
// but for those in deleted text (w:del, w:moveFrom, w:delText,
// w:delInstrText).
func mathText(s *xmlscan.Scanner, b *strings.Builder) {
	if s.Is(ns.Math, "t") {
		b.Write(s.AppendText(nil))
		return
	}
	if s.Space() == ns.Word && slices.Contains([]string{"del", "moveFrom", "delText", "delInstrText"}, string(s.Local())) {
		s.Skip()
		return
	}
	for depth := s.Depth(); s.Next() != xmlscan.EOF && s.Depth() >= depth; {
		if s.Kind() == xmlscan.Start {
			mathText(s, b)
		}
	}
}

// inProps leaves out inputs with property elements, whose text is not
// equation text.
func inProps(xml string) bool { return strings.Contains(xml, "Pr") }

func subsequence(sub, s string) bool {
	rs := []rune(s)
	i := 0
	for _, c := range sub {
		for i < len(rs) && rs[i] != c {
			i++
		}
		if i == len(rs) {
			return false
		}
		i++
	}
	return true
}

// deepOptions give elements past the scanner's bound, as the Word reader
// scans a body.
var deepOptions = &xmlscan.Options{Spaces: ns.Spaces, DeepNames: true}

// TestLinearDeep: an equation whose elements nest deeper than MaxDepth
// (and than the scanner's bound) is read as its structure to MaxDepth and
// as the text of its runs below, without recursion past it: deleted text
// and properties are not text there either, and the element read so is
// counted.
func TestLinearDeep(t *testing.T) {
	read := func(xml string) (string, int) {
		t.Helper()
		var s xmlscan.Scanner
		s.ResetBytes([]byte(xml), deepOptions)
		for s.Next() != xmlscan.Start {
		}
		out, flat := omml.LinearFlat(&s, nil)
		if s.Err() != nil {
			t.Fatalf("%v", s.Err())
		}
		return string(out), flat
	}
	// m:d and m:e alternate below the equation, the m:d at odd depths in
	// it: the 256th m:d is inside 511 elements, read as a structure, the
	// 257th inside 513, read as text.
	inner := r("x") + `<w:del w:id="1">` + r("gone") + `</w:del><m:rPr><m:sty m:val="p"/></m:rPr><m:sSup>` + e(r("y")) + `<m:sup>` + r("2") + `</m:sup></m:sSup>`
	for _, c := range []struct{ n, brackets, flat int }{
		{100, 100, 0},
		{omml.MaxDepth / 2, omml.MaxDepth / 2, 2}, // the m:r and the m:sSup in the 256th m:e, each inside 512
		{5000, omml.MaxDepth / 2, 1},              // the 257th m:d
	} {
		xml := head + strings.Repeat(`<m:d><m:e>`, c.n) + inner + strings.Repeat(`</m:e></m:d>`, c.n) + r("z") + `</m:oMath>`
		got, flat := read(xml)
		opened := strings.Count(got, "(")
		text := strings.Trim(strings.ReplaceAll(got, " ", ""), "()")
		if opened != c.brackets || strings.Count(got, ")") != opened || flat != c.flat || !strings.HasSuffix(got, ")z") {
			t.Errorf("%d deep: %d brackets, %q (%d read flat), want %d brackets, %d read flat", c.n, opened, got[opened:], flat, c.brackets, c.flat)
		}
		switch {
		case c.flat == 0:
			// Within the bound: the structure, every bracket.
			if want := strings.Repeat("(", c.n) + "xy^2" + strings.Repeat(")", c.n) + "z"; got != want {
				t.Errorf("%d deep: %q", c.n, got[opened:])
			}
		case !strings.HasPrefix(text, "xy2") || strings.Contains(got, "gone"):
			// Past it: the text of the runs, not the deleted text.
			t.Errorf("%d deep: %q", c.n, got[opened:])
		}
	}
	// A run whose text is the element at the bound.
	xml := head + strings.Repeat(`<m:d><m:e>`, omml.MaxDepth/2) + `<m:t>v</m:t>` + strings.Repeat(`</m:e></m:d>`, omml.MaxDepth/2) + `</m:oMath>`
	if got, flat := read(xml); !strings.Contains(got, "v") || flat != 1 {
		t.Errorf("text at the bound: %q (%d read flat)", got, flat)
	}
}

// FuzzLinearDeep: an equation read from a scanner that gives elements
// past its bound holds every character of its text, in order, as
// FuzzLinear's does; the seeds nest past MaxDepth.
func FuzzLinearDeep(f *testing.F) {
	f.Add(head + strings.Repeat(`<m:d><m:e>`, omml.MaxDepth) + r("a") + `<m:f><m:num>` + r("b") + `</m:num></m:f>` + strings.Repeat(`</m:e></m:d>`, omml.MaxDepth) + `</m:oMath>`)
	f.Add(head + strings.Repeat(`<m:sSup><m:e>`, omml.MaxDepth/2+1) + r("x") + strings.Repeat(`</m:e><m:sup>`+r("2")+`</m:sup></m:sSup>`, omml.MaxDepth/2+1) + `</m:oMath>`)
	f.Fuzz(func(t *testing.T, xml string) {
		var s xmlscan.Scanner
		s.ResetBytes([]byte(xml), deepOptions)
		for k := s.Next(); k != xmlscan.Start; k = s.Next() {
			if k == xmlscan.EOF {
				return
			}
		}
		out, _ := omml.LinearFlat(&s, nil)
		if s.Err() != nil || inProps(xml) {
			return
		}
		var text strings.Builder
		var t2 xmlscan.Scanner
		t2.ResetBytes([]byte(xml), deepOptions)
		for t2.Next() != xmlscan.Start {
		}
		mathText(&t2, &text)
		if !subsequence(text.String(), string(out)) {
			t.Fatalf("%q is not in %q", text.String(), out)
		}
	})
}
