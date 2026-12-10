package xmlindex

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

func read(t *testing.T, xml string, opts Options) *Index {
	t.Helper()
	x, err := Read(strings.NewReader(xml), int64(len(xml)), opts)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func section(t *testing.T, x *Index, e *Element) string {
	t.Helper()
	b, err := io.ReadAll(x.Section(e))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestElements(t *testing.T) {
	xml := `<?xml version="1.0"?><!-- before --><r:root xmlns:r="urn:r" xmlns="urn:d" a="1">` +
		`<sheet xmlns:x="urn:x" Name="One &amp; Two"><x:opts><x:a/></x:opts><table><![CDATA[</table>]]><row/></table></sheet>` +
		`text<r:empty/><sheet Name='2'>x</sheet></r:root>trailing`
	x := read(t, xml, Options{Descend: func(e *Element, depth int) bool { return e.Local == "sheet" }})
	root := x.Root
	if !root.Is("urn:r", "root") || len(root.Children) != 3 || x.Damage != nil {
		t.Fatalf("root %+v, damage %v", root, x.Damage)
	}
	if v, _ := root.Attr("", "a"); v != "1" {
		t.Errorf("attribute a: %q", v)
	}
	one := root.Children[0]
	if !one.Is("urn:d", "sheet") || len(one.Children) != 2 || !one.Children[0].Is("urn:x", "opts") {
		t.Errorf("first sheet: %+v", one)
	}
	if v, _ := one.Attr("", "Name"); v != "One & Two" {
		t.Errorf("name: %q", v)
	}
	if got := section(t, x, one.Children[1]); got != `<table><![CDATA[</table>]]><row/></table>` {
		t.Errorf("table: %s", got)
	}
	// The table is read with the namespaces around it.
	var s xmlscan.Scanner
	table := one.Children[1]
	s.Reset(x.Section(table), &xmlscan.Options{Spaces: map[string]xmlscan.Space{"urn:d": xmlscan.FirstSpace}, Bindings: table.Outer})
	if s.Next(); !s.Is(xmlscan.FirstSpace, "table") {
		t.Errorf("table read as %s in %d", s.Name(), s.Space())
	}
	if got := section(t, x, root.Children[2]); got != `<sheet Name='2'>x</sheet>` {
		t.Errorf("second sheet: %s", got)
	}
	if e := root.Children[1]; !e.Is("urn:r", "empty") || e.End-e.Start != int64(len(`<r:empty/>`)) {
		t.Errorf("empty element: %+v", e)
	}
}

func TestDamageAndRefusals(t *testing.T) {
	xml := `<root><a>1</a><b>2</b><c>3`
	x := read(t, xml, Options{})
	if x.Damage == nil || len(x.Root.Children) != 3 || x.Root.Children[1].End == 0 || x.Root.Children[2].End != 0 {
		t.Errorf("damage %v, children %d", x.Damage, len(x.Root.Children))
	}
	for name, c := range map[string]struct {
		xml string
		err error
	}{
		"empty":     {"", ErrNoRoot},
		"no root":   {`<?xml version="1.0"?><!-- c -->`, ErrNoRoot},
		"too many":  {`<r><a/><a/><a/></r>`, ErrTooMany},
		"too large": {"\xff\xfe<\x00r\x00r\x00r\x00/\x00>\x00", ErrTooLarge},
	} {
		_, err := Read(strings.NewReader(c.xml), int64(len(c.xml)), Options{MaxElements: 3, MaxCopy: 4})
		if !errors.Is(err, c.err) {
			t.Errorf("%s: %v, want %v", name, err, c.err)
		}
	}
	// A document type declaration that declares nothing is passed over,
	// as go-fast-core's xmlscan passes over it.
	for _, xml := range []string{`<!DOCTYPE r><r><a/></r>`, `<?xml version="1.0"?>
<!DOCTYPE r SYSTEM "r.dtd"><r><a/></r>`, `<!DOCTYPE r PUBLIC "-//X//[y]" '>'><r><a/></r>`} {
		if x := read(t, xml, Options{}); x.Damage != nil || x.Root == nil || len(x.Root.Children) != 1 {
			t.Errorf("%s: damage %v", xml, x.Damage)
		}
	}
	// A DTD inside an element not gone into is that element's to read.
	x = read(t, `<r><a><!DOCTYPE x></a><b/></r>`, Options{})
	if x.Damage != nil || len(x.Root.Children) != 2 {
		t.Errorf("damage %v", x.Damage)
	}
}

// TestDoctypePassedOver: a document type declaration that declares
// anything, and one out of place, is passed over as go-fast-core's
// xmlscan with Markup passes over it: its literals to their closing
// quote, its internal subset to its "]" with the comments and processing
// instructions in it, so that no "]" or ">" in them ends it, inside an
// element gone into or not. Up to v0.6.3 the file was refused
// (xmlscan.ErrDTD). Scan counts the declarations with an internal subset,
// and one out of place as such.
func TestDoctypePassedOver(t *testing.T) {
	subset := `<!DOCTYPE r [<!ENTITY e "]>"><!ENTITY f '<a>'><!-- ]> --><?pi ]>?>]>`
	for _, c := range []struct {
		name, xml string
		children  int
		doctypes  int
		misplaced int
	}{
		{"an internal subset", `<?xml version="1.0"?>` + subset + `<r><a/><b>&e;</b></r>`, 2, 1, 0},
		{"two before the root", `<!DOCTYPE r><!DOCTYPE r [<!ENTITY e "x">]><r><a/></r>`, 1, 1, 1},
		{"inside the root", `<r><a/>` + subset + `<b/></r>`, 2, 1, 1},
		{"inside an element not gone into", `<r><a>` + subset + `<x/></a><b/></r>`, 2, 0, 0},
	} {
		x := read(t, c.xml, Options{})
		if x.Damage != nil || x.Root == nil || len(x.Root.Children) != c.children {
			t.Errorf("%s: damage %v, root %+v", c.name, x.Damage, x.Root)
			continue
		}
		st, _, doctypes := x.Scan(false)
		if doctypes != c.doctypes || st.Malformed[xmlscan.RuleDoctype] != c.misplaced {
			t.Errorf("%s: %d declarations with an internal subset, %q; want %d, %d out of place", c.name, doctypes, st.Malformed.Message(), c.doctypes, c.misplaced)
		}
	}
}

// TestScan: what the index reads of the file itself is read again by
// xmlscan, and counted; the elements not gone into are left out, whole
// or, with content, all but their tags.
func TestScan(t *testing.T) {
	descend := Options{Descend: func(e *Element, depth int) bool { return e.Local == "sheet" }}
	for _, c := range []struct {
		name, xml string
		content   bool
		want      xmlscan.Malformed
		lenient   int
	}{
		{"well formed", `<?xml version="1.0"?><r><sheet a="1"><row/></sheet><t>x</t></r>`, false, xmlscan.Malformed{}, 0},
		{"attribute given twice, on an element gone into", `<r><sheet a="1" a="2"><row/></sheet></r>`, false,
			xmlscan.Malformed{xmlscan.RuleDuplicateAttr: 1}, 0},
		{"what is in an element not gone into is not read", `<r><sheet><t a="1" a="2">]]></t></sheet><t a="1" a="2">]]></t></r>`, false,
			xmlscan.Malformed{}, 0},
		{"with content, its tags are", `<r><t a="1" a="2">]]&gt;</t><u>]]></u></r>`, true,
			xmlscan.Malformed{xmlscan.RuleDuplicateAttr: 1}, 0},
		{"the prolog and what follows the root", `<?xml version="1.0" standalone="maybe"?><r/>]]>`, false,
			xmlscan.Malformed{xmlscan.RuleDeclarationSyntax: 1, xmlscan.RuleTextOutside: 1, xmlscan.RuleCDATAEnd: 1}, 0},
		{"an end tag with no start tag", `<r></x></r>`, false, xmlscan.Malformed{}, 1},
		// </x> closes nothing, and </r> closes <sheet> with <r>.
		{"an end tag that does not match the element open", `<r><sheet></x></r>`, false, xmlscan.Malformed{}, 2},
		{"a reference kept as written is not lenient", `<r><sheet>&nope; &</sheet></r>`, false,
			xmlscan.Malformed{xmlscan.RuleAmpersand: 1, xmlscan.RuleEntity: 1}, 0},
	} {
		x := read(t, c.xml, descend)
		st, lenient, _ := x.Scan(c.content)
		if st.Malformed != c.want || lenient != c.lenient {
			t.Errorf("%s: %q, %d lenient; want %q, %d", c.name, st.Malformed.Message(), lenient, c.want.Message(), c.lenient)
		}
	}
}

// TestScanDamage: of a file the index cannot read to its end, what is
// read stops where the markup it breaks off in begins, and the end of
// the elements open there is not counted.
func TestScanDamage(t *testing.T) {
	for _, xml := range []string{`<r a="1" a="2"><sheet>x</sheet><sheet`, `<r a="1" a="2"><sheet>x`, `<r a="1" a="2"><t>x</t>`} {
		x := read(t, xml, Options{Descend: func(e *Element, depth int) bool { return e.Local == "sheet" }})
		if x.Damage == nil {
			t.Fatalf("%q: no damage", xml)
		}
		st, lenient, _ := x.Scan(false)
		if st.Malformed != (xmlscan.Malformed{xmlscan.RuleDuplicateAttr: 1}) || lenient != 0 {
			t.Errorf("%q: %q, %d lenient", xml, st.Malformed.Message(), lenient)
		}
	}
}

// TestScanConverted: of a file converted to UTF-8, the XML declaration is
// read as it was written.
func TestScanConverted(t *testing.T) {
	var b []byte
	for _, r := range `<?xml version="1.0" encoding="UTF-16" standalone="maybe"?><r a="1" a="2"/>` {
		b = append(b, byte(r), 0)
	}
	b = append([]byte{0xFF, 0xFE}, b...)
	x, err := Read(strings.NewReader(string(b)), int64(len(b)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	st, lenient, _ := x.Scan(false)
	if want := (xmlscan.Malformed{xmlscan.RuleDuplicateAttr: 1, xmlscan.RuleDeclarationSyntax: 1}); st.Malformed != want || lenient != 0 {
		t.Errorf("%q, %d lenient", st.Malformed.Message(), lenient)
	}
}
