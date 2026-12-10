package wml

import (
	"bytes"
	"context"
	"strconv"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/dml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/stored"
	"github.com/go-fast-docs/go-fast-ooxml/internal/theme"
	"github.com/go-fast-docs/go-fast-ooxml/internal/unit"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// The glossary document (w:glossaryDocument) holds the building blocks a
// document or template keeps for its author to insert and does not show
// in its body: AutoText, cover pages, text boxes, the placeholder text of
// content controls. They are content: each is read as the body is read,
// with the glossary's own styles and numbering, into the stored part, its
// blocks marked stored building_block, with the block's name
// (w:docPartPr/w:name) and gallery (w:category/w:gallery: "placeholder",
// "coverPg", "autoTxt", "txtBox" and the others) as Attrs.

// findGlossary returns the glossary document the main part names, if it
// holds a building block with text (a w:t that is not all spaces), or "".
// It reads the glossary only up to the first such text.
func findGlossary(pkg *opc.Package, rels []opc.Rel) string {
	for _, rel := range rels {
		if rel.External || !ns.IsRel(rel.Type, ns.RelGlossary) || !pkg.Has(rel.Target) {
			continue
		}
		var s xmlscan.Scanner
		c, err := pkg.Scan(rel.Target, &s, scanOptions)
		if err != nil {
			return ""
		}
		defer c.Close()
		var buf []byte
		for {
			for s.Next() != xmlscan.EOF {
				if s.Kind() == xmlscan.Start && s.Is(ns.Word, "t") {
					if buf = s.AppendText(buf[:0]); len(bytes.TrimSpace(buf)) > 0 {
						return rel.Target
					}
				}
			}
			if !pkg.Again(c) {
				break
			}
		}
		return ""
	}
	return ""
}

// buildingBlocks reads the building blocks of the glossary document into
// the stored part. What they hold that is counted (pictures and objects
// outside the file, DDE fields, content of kinds not read) is counted in
// res as the body's is.
func (b *Body) buildingBlocks(ctx context.Context, p *stored.Part, res *unit.Result) {
	doc := &gofastcore.Document{}
	r := &reader{drawn: dml.Palette{Map: dml.DefaultMap},
		ctx: ctx, pkg: b.pkg, main: b.glossary, opts: b.opts, doc: doc, text: p.Room(),
		part:          &gofastcore.Part{Kind: gofastcore.PartStored},
		seenFurniture: map[string]bool{},
		usedNotes:     map[string]bool{},
		images:        map[string]*gofastcore.Image{},
		delivered:     map[string]bool{},
		children:      map[string]bool{},
	}
	rels, err := b.pkg.Rels(b.glossary)
	r.noteErr(opc.RelsName(b.glossary), err)
	byID := make(map[string]opc.Rel, len(rels))
	stylesPart := ""
	for _, rel := range rels {
		if !rel.External && ns.IsRel(rel.Type, ns.RelTheme) {
			r.load(rel.Target, func(s *xmlscan.Scanner) { r.drawn.Theme = theme.Read(s) })
		}
	}
	for _, rel := range rels {
		byID[rel.ID] = rel
		switch {
		case rel.External:
		case ns.IsRel(rel.Type, ns.RelStyles):
			stylesPart = rel.Target
		case ns.IsRel(rel.Type, ns.RelNumbering):
			r.load(rel.Target, func(s *xmlscan.Scanner) {
				var cut int
				r.numbering, cut = readNumbering(s)
				r.lost.Add(warn.CapListLabel, int64(cut))
			})
		}
	}
	if stylesPart != "" {
		r.load(stylesPart, func(s *xmlscan.Scanner) { r.styles = readStyles(s) })
	}
	par := r.newParser(b.glossary, byID)
	r.loadWith(b.glossary, &par.s, func() { par.docParts(&p.Blocks) })
	r.external += par.places.Total(byID)

	// What the parser counted, as the body says it.
	if r.damaged.Len() > 0 {
		p.Damaged = append(p.Damaged, b.glossary)
	}
	p.Lost.Merge(&r.lost)
	switch {
	case r.budget:
		p.Note(b.glossary, opc.ErrBudget)
	case r.textCut || r.text.Spent():
		p.Cut()
	}
	if r.removed > 0 {
		p.Warn(gofastcore.SeverityInfo, gofastcore.WarnTextControlCharactersRemoved, strconv.Itoa(r.removed)+" in building blocks")
	}
	if r.unmapped > 0 {
		p.Warn(gofastcore.SeverityWarning, gofastcore.WarnTextUnmappedGlyphs, warn.Unmapped(r.unmapped))
	}
	res.External += r.external
	res.Programs += r.active
	res.Actions += r.actions
	res.FormMacros += r.formMacros
	res.MacroButtons += r.buttons
	res.ScriptLinks += r.scripts
	res.PrintFields += r.prints
	for kind, n := range r.unread {
		if res.Unread == nil {
			res.Unread = map[string]int{}
		}
		res.Unread[kind] += n
	}
}

// docParts reads w:glossaryDocument: each building block's body, as the
// body of a document is read, its blocks marked as a building block's.
func (p *parser) docParts(out *[]gofastcore.Block) {
	s := &p.s
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || !s.Is(ns.Word, "docPart") {
			continue
		}
		var name, gallery string
		depth := s.Depth()
		for s.Next() != xmlscan.EOF && s.Depth() >= depth {
			if s.Kind() != xmlscan.Start || s.Depth() != depth+1 {
				continue
			}
			switch {
			case s.Is(ns.Word, "docPartPr"):
				name, gallery = p.docPartProps()
			case s.Is(ns.Word, "docPartBody"):
				// The block's own: code paragraphs one after another are
				// joined within a building block, not across two.
				var blocks blockList
				emit := func(b gofastcore.Block) {
					if b.Attrs[gofastcore.AttrStored] != "" {
						// Stored data of its own (a field's code) stays
						// what it is, after the block it belongs to.
						p.emitBody(&blocks, b)
						return
					}
					if b.Attrs == nil {
						b.Attrs = map[string]string{}
					}
					b.Attrs[gofastcore.AttrStored] = gofastcore.StoredBuildingBlock
					if name != "" {
						b.Attrs[gofastcore.AttrName] = name
					}
					if gallery != "" {
						b.Attrs[gofastcore.AttrGallery] = gallery
					}
					p.emitBody(&blocks, b)
				}
				p.container(emit)
				p.flush(emit)
				*out = append(*out, blocks.blocks()...)
			default:
				s.Skip()
			}
		}
		if p.cancelled() {
			return
		}
	}
}

// docPartProps reads w:docPartPr, whose Start is current: the building
// block's name and its gallery.
func (p *parser) docPartProps() (name, gallery string) {
	s := &p.s
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		switch {
		case s.Is(ns.Word, "name") && s.Depth() == depth+1:
			if v, ok := s.Attr(ns.Word, "val"); ok {
				name = p.r.lost.Name(string(v))
			}
		case s.Is(ns.Word, "gallery"):
			if v, ok := s.Attr(ns.Word, "val"); ok {
				gallery = clean.Label(string(v))
			}
		}
	}
	return name, gallery
}
