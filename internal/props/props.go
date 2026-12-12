// Package props reads the document properties of an Office Open XML
// package into the shared model's Metadata.
package props

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// Bounds on the custom properties read.
const (
	maxCustom     = warn.MaxCustomProps
	maxValueBytes = warn.MaxPropertyValue
	maxCustomName = warn.MaxPropertyName

	conventionCore = "docprops/core.xml"
	conventionApp  = "docprops/app.xml"
	conventionCust = "docprops/custom.xml"
)

// Result is what Read found.
type Result struct {
	Metadata gofastcore.Metadata
	// Removed counts control characters taken out of property values.
	Removed int
	// Damaged names property parts that could not be read to the end.
	// What was read before the damage is kept.
	Damaged []string
	// What the bounds left out: values cut at their size bound and the
	// bytes cut off them, custom property names likewise, and custom
	// properties past the bound on their number.
	ValuesCut, ValueBytes int64
	NamesCut, NameBytes   int64
	CustomPast            int64
	// Pages is the number of pages the extended properties say the
	// document had when it was saved (Pages), 0 if they say none. It is
	// not metadata given in the output: a Word document's pages, as
	// Location.Page gives them, are checked against it.
	Pages int
	// Custom holds the custom properties (Custom), in the order of the
	// file: a property the author or a program defined, which
	// go-fast-core gives as stored data (custom_property).
	Custom []Prop
	// Dates are the dates that are not dates that can be read, each kept
	// as written in Metadata.Extra, in the order of the file.
	Dates []KeptDate
}

// KeptDate is a date of the properties that is not a date that can be
// read: What names it in a message, and Key is its key in
// Metadata.Extra.
type KeptDate struct {
	What, Key string
}

// Prop is a custom property: its name as the file writes it, and its
// value as text.
type Prop struct{ Name, Value string }

// Warnings returns what the bounds left out as limit.exceeded warnings,
// one per bound.
func (r *Result) Warnings() []gofastcore.Warning {
	var l warn.Lost
	l.AddCut(warn.CapPropertyValue, r.ValuesCut, r.ValueBytes)
	l.AddCut(warn.CapPropertyName, r.NamesCut, r.NameBytes)
	l.Add(warn.CapCustomProps, r.CustomPast)
	w := l.Warnings()
	for _, d := range r.Dates {
		w = append(w, gofastcore.Warning{Code: gofastcore.WarnInputRepaired, Severity: gofastcore.SeverityInfo,
			Message: fmt.Sprintf("%s is not a date that can be read; it is kept as written in Metadata.Extra[%q]", d.What, d.Key)})
	}
	return w
}

// scanOptions give elements nested deeper than the scanner's bound as
// tokens with their names, their end tags counted and not matched to their
// start tags, counted in the warning of what the scanners' bounds cut
// (xmlscan's DeepNames): the reader reads them as any other, and the text
// in them with them.
var scanOptions = &xmlscan.Options{Spaces: ns.Spaces, DeepNames: true}

// Read fills a Metadata from the package's core and extended property
// parts. The parts are found through the package's relationships, then
// in their conventional places. A package with no properties gives an
// empty Metadata. The custom properties are stored data, read by Custom.
//
// The only error returned is opc.ErrBudget: a damaged properties part costs
// that part's values, not the document.
func Read(p *opc.Package) (Result, error) {
	var res Result
	core, app := conventionCore, conventionApp
	rels, err := p.RootRels()
	if errors.Is(err, opc.ErrBudget) {
		return res, err
	}
	for _, r := range rels {
		switch {
		case r.External:
		case ns.IsRel(r.Type, ns.RelCoreProps):
			core = r.Target
		case ns.IsRel(r.Type, ns.RelExtProps, ns.RelExtPropsStrict):
			app = r.Target
		}
	}
	return read(p, res, partReader{core, readCore}, partReader{app, readApp})
}

// Custom reads the package's custom properties into Result.Custom: the
// part the package's relationships name, else the one in its
// conventional place, else, in a document of 2003's XML formats,
// o:CustomDocumentProperties. Its counts of what was cut and removed
// are the custom properties'.
func Custom(p *opc.Package) (Result, error) {
	var res Result
	custom := conventionCust
	rels, err := p.RootRels()
	if errors.Is(err, opc.ErrBudget) {
		return res, err
	}
	for _, r := range rels {
		if !r.External && ns.IsRel(r.Type, ns.RelCustomProps, ns.RelCustomStrict) {
			custom = r.Target
		}
	}
	if !p.Has(custom) && p.Has(custom2003) {
		return read(p, res, partReader{custom2003, readCustom2003})
	}
	return read(p, res, partReader{custom, readCustom})
}

// custom2003 is the part WordprocessingML and SpreadsheetML 2003 keep
// their o:CustomDocumentProperties in (wordml.Custom, sml.SSCustom).
const custom2003 = "customdocumentproperties"

// partReader is a part and what reads it.
type partReader struct {
	name string
	read func(*xmlscan.Scanner, *Result)
}

// read reads each part that is there into res. A part that cannot be
// read to its end is named in res.Damaged, what was read before kept;
// the only error is opc.ErrBudget.
func read(p *opc.Package, res Result, parts ...partReader) (Result, error) {
	for _, part := range parts {
		if !p.Has(part.name) {
			continue
		}
		var s xmlscan.Scanner
		c, err := p.Scan(part.name, &s, scanOptions)
		if err != nil {
			res.Damaged = append(res.Damaged, part.name)
			continue
		}
		part.read(&s, &res)
		for p.Again(c) {
			part.read(&s, &res)
		}
		c.Close()
		if err := s.Err(); err != nil {
			if errors.Is(err, opc.ErrBudget) {
				return res, err
			}
			res.Damaged = append(res.Damaged, part.name)
		}
	}
	return res, nil
}

// value reads the text of the current element as a property value.
func value(s *xmlscan.Scanner, res *Result) string {
	var buf [256]byte
	text := s.AppendText(buf[:0])
	if len(text) > maxValueBytes {
		cut := charset.CutUTF8(text, maxValueBytes) // no character is cut in two
		res.ValuesCut++
		res.ValueBytes += int64(len(text) - len(cut))
		text = cut
	}
	// Property values are text to be read: ligatures are written as
	// their letters here as everywhere.
	v, removed := clean.String(text, clean.Prose)
	res.Removed += removed
	return v
}

func extra(m *gofastcore.Metadata, key, v string) {
	if v == "" {
		return
	}
	if m.Extra == nil {
		m.Extra = map[string]string{}
	}
	m.Extra[key] = v
}

func readCore(s *xmlscan.Scanner, res *Result) {
	m := &res.Metadata
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || s.Depth() != 2 {
			continue
		}
		space, local := s.Space(), string(s.Local())
		v := value(s, res)
		if v == "" {
			continue
		}
		switch {
		case space == ns.DC && local == "title":
			m.Title = v
		case space == ns.DC && local == "creator":
			// One entry, as written: the field is free text, and splitting
			// it on commas or semicolons would be a guess.
			m.Authors = []string{v}
		case space == ns.DC && local == "subject":
			m.Subject = v
		case space == ns.CoreProps && local == "keywords":
			m.Keywords = []string{v}
		case space == ns.DC && local == "language":
			m.Language = v
		case space == ns.DCTerms && local == "created":
			m.Created = res.date(v, "created", "the dcterms:created of the core properties")
		case space == ns.DCTerms && local == "modified":
			m.Modified = res.date(v, "modified", "the dcterms:modified of the core properties")
		case space == ns.DC && local == "description":
			extra(m, "description", v)
		case space == ns.CoreProps && local == "lastModifiedBy":
			extra(m, "last_modified_by", v)
		case space == ns.CoreProps && local == "revision":
			extra(m, "revision", v)
		case space == ns.CoreProps && local == "category":
			extra(m, "category", v)
		case space == ns.CoreProps && local == "contentStatus":
			extra(m, "content_status", v)
		}
	}
}

func readApp(s *xmlscan.Scanner, res *Result) {
	m := &res.Metadata
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || s.Depth() != 2 || s.Space() != ns.ExtProps {
			continue
		}
		switch string(s.Local()) {
		case "Application":
			m.Application = value(s, res)
		case "AppVersion":
			extra(m, "app_version", value(s, res))
		case "Company":
			extra(m, "company", value(s, res))
		case "Manager":
			extra(m, "manager", value(s, res))
		case "Template":
			extra(m, "template", value(s, res))
		case "Pages":
			if n, err := strconv.Atoi(strings.TrimSpace(value(s, res))); err == nil && n > 0 {
				res.Pages = n
			}
		default:
			s.Skip()
		}
	}
}

func readCustom(s *xmlscan.Scanner, res *Result) {
	n := 0
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || s.Depth() != 2 || !s.Is(ns.CustomProps, "property") {
			continue
		}
		raw, _ := s.Attr(xmlscan.NoSpace, "name")
		if len(raw) > maxCustomName {
			cut := charset.CutUTF8(raw, maxCustomName)
			res.NamesCut++
			res.NameBytes += int64(len(raw) - len(cut))
			raw = cut
		}
		name, removed := clean.String(raw, clean.Trim)
		res.Removed += removed
		v := value(s, res)
		if name == "" {
			continue
		}
		if n >= maxCustom {
			res.CustomPast++
			continue
		}
		n++
		res.Custom = append(res.Custom, Prop{Name: name, Value: v})
	}
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04",
	"2006-01-02",
	"2006-01",
	"2006",
}

// parseTime reads a W3CDTF date, the form the properties use; ok is false
// for anything else. A value without a zone is taken as UTC.
func parseTime(v string) (t time.Time, ok bool) {
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// date reads the date v of a property, which what names in a message.
// One that is not a date that can be read gives the zero time, and is
// kept as written in Metadata.Extra under key (the local name of the
// core property's element, in lower case), as go-fast-pdf and
// go-fast-odf keep theirs; Warnings says so.
func (res *Result) date(v, key, what string) time.Time {
	t, ok := parseTime(v)
	if !ok {
		extra(&res.Metadata, key, v)
		res.Dates = append(res.Dates, KeptDate{What: what, Key: key})
	}
	return t
}

// Read2003 fills a Metadata from the properties of a document of Office
// 2003's XML formats (WordprocessingML and SpreadsheetML 2003): the part
// props holds their o:DocumentProperties element; it may be missing. The
// keys are those of the .docx and .xlsx properties they correspond to.
// The custom properties are read by Custom.
func Read2003(p *opc.Package, props string) (Result, error) {
	return read(p, Result{}, partReader{props, read2003})
}

func read2003(s *xmlscan.Scanner, res *Result) {
	m := &res.Metadata
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || s.Depth() != 2 || s.Space() != ns.Office {
			continue
		}
		local := string(s.Local())
		v := value(s, res)
		if v == "" {
			continue
		}
		switch local {
		case "Title":
			m.Title = v
		case "Subject":
			m.Subject = v
		case "Author":
			m.Authors = []string{v}
		case "Keywords":
			m.Keywords = []string{v}
		case "Created":
			m.Created = res.date(v, "created", "the o:Created of the document properties")
		case "LastSaved":
			m.Modified = res.date(v, "modified", "the o:LastSaved of the document properties")
		case "Description":
			extra(m, "description", v)
		case "LastAuthor":
			extra(m, "last_modified_by", v)
		case "Revision":
			extra(m, "revision", v)
		case "Category":
			extra(m, "category", v)
		case "Company":
			extra(m, "company", v)
		case "Manager":
			extra(m, "manager", v)
		case "Version":
			extra(m, "app_version", v)
		case "Template":
			extra(m, "template", v)
		}
	}
}

// readCustom2003 reads o:CustomDocumentProperties, whose elements are
// named after the properties, with spaces and other characters a name
// cannot hold written as _xHHHH_.
func readCustom2003(s *xmlscan.Scanner, res *Result) {
	n := 0
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || s.Depth() != 2 {
			continue
		}
		raw := unescapeName(s.Local())
		if len(raw) > maxCustomName {
			cut := charset.CutUTF8(raw, maxCustomName)
			res.NamesCut++
			res.NameBytes += int64(len(raw) - len(cut))
			raw = cut
		}
		name, removed := clean.String(raw, clean.Trim)
		res.Removed += removed
		v := value(s, res)
		if name == "" {
			continue
		}
		if n >= maxCustom {
			res.CustomPast++
			continue
		}
		n++
		res.Custom = append(res.Custom, Prop{Name: name, Value: v})
	}
}

// unescapeName decodes _xHHHH_ in an element's name.
func unescapeName(b []byte) []byte {
	if !bytes.Contains(b, []byte("_x")) {
		return append([]byte(nil), b...)
	}
	var out []byte
	for i := 0; i < len(b); i++ {
		if i+7 <= len(b) && b[i] == '_' && b[i+1] == 'x' && b[i+6] == '_' {
			if v, err := strconv.ParseUint(string(b[i+2:i+6]), 16, 16); err == nil && v != 0 {
				out = utf8.AppendRune(out, rune(v))
				i += 6
				continue
			}
		}
		out = append(out, b[i])
	}
	return out
}
