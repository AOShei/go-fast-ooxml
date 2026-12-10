package xmlroot

import (
	"strings"
	"testing"
)

// A document type declaration before the root element is passed over,
// one that declares anything too (up to v0.14.0 such a file was said to
// be XML with a declaration, and refused).
func TestDetectPastDoctype(t *testing.T) {
	for _, c := range []struct {
		xml  string
		kind Kind
		root string
	}{
		{`<?xml version="1.0"?><!DOCTYPE r><r/>`, OtherXML, "r"},
		{`<?xml version="1.0"?><!-- c --><!DOCTYPE r [<!ENTITY e "x"><!-- ]> -->]><r>&e;</r>`, OtherXML, "r"},
		{`<!DOCTYPE Workbook [<!ENTITY e "x">]><Workbook xmlns="` + SpreadsheetMLNS + `"/>`, SpreadsheetML, ""},
		{`<!DOCTYPE p [<!ENTITY e "x">]><pkg:package xmlns:pkg="` + PackageNS + `"/>`, FlatOPC, ""},
	} {
		if kind, root := Detect(strings.NewReader(c.xml)); kind != c.kind || root != c.root {
			t.Errorf("%s: %v %q, want %v %q", c.xml, kind, root, c.kind, c.root)
		}
	}
}
