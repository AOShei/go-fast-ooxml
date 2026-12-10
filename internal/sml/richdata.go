package sml

import (
	"bytes"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// A picture placed in a cell (Excel 365's "Place in Cell") is the cell's
// value: the cell names a value metadata record (vm), which names a rich
// value (xl/metadata.xml), whose structure says which of its values is
// the picture (_rvRel:LocalImageIdentifier, xl/richData), which names a
// relationship of richValueRel.xml, which names the image part. Older
// programs, and the cell's cached value, see #VALUE!. The picture is an
// image block at the cell, beside the cell's cached value.

// cellImage is a picture a value metadata record stands for.
type cellImage struct {
	target string // the image part
	alt    string // its alternative text, if the rich value has one
}

// maxRichValues bounds the rich values and records read.
const maxRichValues = warn.MaxRichValues

// loadCellImages reads, from the workbook's relationships, what each value
// metadata record that stands for a picture in a cell names: wb.cellImages
// by the record's number (vm, from 1). load reads a part; note notes what
// stopped a part's relationships being read to their end.
func (wb *workbook) loadCellImages(rels []opc.Rel, load func(string, func(*xmlscan.Scanner)), note func(string, error)) {
	var metadata, values, structures, valueRels string
	for _, rel := range rels {
		switch {
		case rel.External:
		case ns.IsRel(rel.Type, "sheetMetadata"):
			metadata = rel.Target
		case ns.IsRel(rel.Type, "rdRichValue"):
			values = rel.Target
		case ns.IsRel(rel.Type, "rdRichValueStructure"):
			structures = rel.Target
		case ns.IsRel(rel.Type, "richValueRel"):
			valueRels = rel.Target
		}
	}
	if metadata == "" || values == "" || structures == "" || valueRels == "" {
		return
	}
	// The structures: where the picture and its text are among a rich
	// value's values.
	type structure struct{ image, text int }
	var structs []structure
	load(structures, func(s *xmlscan.Scanner) {
		for s.Next() != xmlscan.EOF {
			if s.Kind() != xmlscan.Start || s.Depth() != 2 || len(structs) >= maxRichValues {
				continue
			}
			st := structure{image: -1, text: -1}
			depth, k := s.Depth(), 0
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() != xmlscan.Start || s.Depth() != depth+1 {
					continue
				}
				switch n, _ := s.Attr(xmlscan.NoSpace, "n"); string(n) {
				case "_rvRel:LocalImageIdentifier":
					st.image = k
				case "Text":
					st.text = k
				}
				k++
			}
			structs = append(structs, st)
		}
	})
	// The rich values that are pictures: the relationship's index and
	// the text, by the value's number (from 0).
	type picture struct {
		rel  int
		text string
	}
	pictures := map[int]picture{}
	load(values, func(s *xmlscan.Scanner) {
		n := -1
		for s.Next() != xmlscan.EOF {
			if s.Kind() != xmlscan.Start || s.Depth() != 2 {
				continue
			}
			n++
			if n >= maxRichValues {
				s.Skip()
				continue
			}
			sv, _ := s.Attr(xmlscan.NoSpace, "s")
			si, ok := atoi(sv)
			if !ok || si >= len(structs) || structs[si].image < 0 {
				s.Skip()
				continue
			}
			st := structs[si]
			p := picture{rel: -1}
			depth, k := s.Depth(), 0
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() != xmlscan.Start || s.Depth() != depth+1 {
					continue
				}
				switch k {
				case st.image:
					if i, ok := atoi(bytes.TrimSpace(s.AppendText(nil))); ok {
						p.rel = i
					}
				case st.text:
					p.text, _ = clean.String(s.AppendText(nil), clean.Prose)
				default:
					s.Skip()
				}
				k++
			}
			if p.rel >= 0 {
				pictures[n] = p
			}
		}
	})
	if len(pictures) == 0 {
		return
	}
	// The relationships the pictures name, in order.
	var ids []string
	load(valueRels, func(s *xmlscan.Scanner) {
		for s.Next() != xmlscan.EOF {
			if s.Kind() == xmlscan.Start && s.Depth() == 2 && len(ids) < maxRichValues {
				id, _ := s.Attr(ns.Rel, "id")
				ids = append(ids, string(id))
			}
		}
	})
	relList, err := wb.pkg.Rels(valueRels)
	note(opc.RelsName(valueRels), err)
	if len(relList) == 0 {
		return
	}
	byID := make(map[string]string, len(relList))
	for _, rel := range relList {
		if !rel.External {
			byID[rel.ID] = rel.Target
		}
	}
	// The records: those of type XLRICHVALUE name a rich value through
	// the future metadata of that name.
	var types []string
	var future []int // the rich value of each future metadata record
	images := map[int32]cellImage{}
	load(metadata, func(s *xmlscan.Scanner) {
		vm := int32(0)
		for s.Next() != xmlscan.EOF {
			if s.Kind() != xmlscan.Start {
				continue
			}
			switch {
			case s.Depth() == 3 && s.Is(ns.Sheet, "metadataType"):
				n, _ := s.Attr(xmlscan.NoSpace, "name")
				types = append(types, string(n))
			case s.Depth() == 2 && s.Is(ns.Sheet, "futureMetadata"):
				n, _ := s.Attr(xmlscan.NoSpace, "name")
				rich := string(n) == "XLRICHVALUE"
				depth := s.Depth()
				for s.Next() != xmlscan.EOF && s.Depth() >= depth {
					switch {
					case s.Kind() != xmlscan.Start:
					case s.Depth() == depth+1 && rich && len(future) < maxRichValues:
						future = append(future, -1)
					case rich && len(future) > 0 && string(s.Local()) == "rvb":
						if v, ok := s.Attr(xmlscan.NoSpace, "i"); ok {
							if i, ok := atoi(v); ok {
								future[len(future)-1] = i
							}
						}
					}
				}
			case s.Depth() == 2 && s.Is(ns.Sheet, "valueMetadata"):
				depth := s.Depth()
				for s.Next() != xmlscan.EOF && s.Depth() >= depth {
					switch {
					case s.Kind() != xmlscan.Start:
					case s.Depth() == depth+1:
						vm++ // a record (bk), numbered from 1
					case s.Is(ns.Sheet, "rc") && vm <= maxRichValues:
						t, _ := s.Attr(xmlscan.NoSpace, "t")
						v, _ := s.Attr(xmlscan.NoSpace, "v")
						ti, ok1 := atoi(t)
						vi, ok2 := atoi(v)
						if !ok1 || !ok2 || ti < 1 || ti > len(types) || types[ti-1] != "XLRICHVALUE" || vi >= len(future) {
							continue
						}
						p, ok := pictures[future[vi]]
						if !ok || p.rel >= len(ids) {
							continue
						}
						if target := byID[ids[p.rel]]; target != "" && wb.pkg.Has(target) {
							images[vm] = cellImage{target: target, alt: p.text}
						}
					}
				}
			}
		}
	})
	if len(images) > 0 {
		wb.cellImages = images
	}
}

// cellPicture is a picture placed in a cell of the sheet being read.
type cellPicture struct {
	row, col int32
	img      cellImage
}

// cellPictureBlocks returns the pictures placed in the sheet's cells as
// image blocks at their cells.
func (sh *sheet) cellPictureBlocks() (out []placed, saw bool) {
	for _, p := range sh.cellPictures {
		if sh.wb.opts.Images == gofastcore.ImagesNone {
			return nil, true
		}
		if !sh.room.Take(gofastcore.BlockCost + len(p.img.alt)) {
			if sh.cut == "" {
				sh.cut = gofastcore.TextLimitMessage("")
			}
			break
		}
		b, err := sh.wb.image(p.img.target, p.img.alt)
		sh.noteErr(p.img.target, err)
		b.Loc.Range = cellName(p.row, p.col)
		out = append(out, placed{row: p.row, col: p.col, block: b})
	}
	return out, false
}
