// Package media reads what a document carries besides its text: pictures
// and embedded files. Word, Excel, PowerPoint and Visio packages hold both
// the same way.
package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif" // sizes of pictures are read from their headers
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/cfb"
	"github.com/go-fast-docs/go-fast-core/oleobject"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/opc"
)

// Image describes the picture in the named part: its name in the archive,
// its type, its size in pixels where the format is one the standard
// library can read a header of, and with ImagesData its bytes as stored.
// The error is opc.ErrBudget if the decompression budget ran out, and nil
// otherwise: a picture that cannot be read is still named.
func Image(pkg *opc.Package, name string, mode gofastcore.ImageMode) (*gofastcore.Image, error) {
	img := &gofastcore.Image{ID: pkg.Label(pkg.Written(name)), MIME: pkg.Label(pkg.ContentType(name))}
	if !pkg.Has(name) {
		return img, nil
	}
	rc, err := pkg.Open(name)
	if err != nil {
		return img, nil
	}
	defer rc.Close()
	if mode == gofastcore.ImagesData {
		data, err := io.ReadAll(rc)
		if err != nil {
			return img, budget(err)
		}
		img.Data = data
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			img.Width, img.Height = cfg.Width, cfg.Height
		}
		return img, nil
	}
	// Only the header is needed for the size.
	cfg, _, err := image.DecodeConfig(io.LimitReader(rc, 1<<20))
	if err == nil {
		img.Width, img.Height = cfg.Width, cfg.Height
	}
	return img, budget(err)
}

func budget(err error) error {
	if errors.Is(err, opc.ErrBudget) {
		return opc.ErrBudget
	}
	return nil
}

// listed is an embedded file that is named and not read, because a limit
// was reached before it. The child extractor is not called for it: there
// is nothing to give it.
func listed(name, mime string, size int64) *gofastcore.Document {
	doc := gofastcore.New("")
	doc.Source.Name, doc.Source.MIME, doc.Source.Size = name, mime, size
	doc.Warn(gofastcore.SeverityWarning, gofastcore.WarnChildNotExtracted, "a limit was reached before this file could be read")
	return doc
}

// Embedded hands the files a part embeds (another document, an OLE
// object) to the caller's child extractor and returns the results. seen
// records the parts already handed over, so that a file embedded from two
// places is given once. With no child extractor, or with read false, each
// is listed without being read. An OLE object (an oleObject*.bin part, a
// compound file) is unwrapped by go-fast-core's oleobject: the file it
// holds is handed on, with its own name and media type; an equation
// (Equation Editor, MathType) is not a file, and is counted in equations
// (input.unread_content). An ActiveX control (a relationship to its part
// in an activeX folder) is handed on as the binary of its state that its
// part names, as an OLE object is, as go-fast-rtf hands on the object of
// \objocx. The error is opc.ErrBudget if the budget ran out while
// reading one.
func Embedded(ctx context.Context, pkg *opc.Package, opts *gofastcore.Options, rels []opc.Rel, seen map[string]bool, read bool) (out []*gofastcore.Document, damaged []string, equations int, err error) {
	var failure error
	rels, budgetErr := controls(pkg, rels, &damaged)
	if budgetErr {
		failure = opc.ErrBudget
	}
	for _, rel := range rels {
		// Each document handed on stands in the package as its member
		// (Source.Origin; the caller gives the part that embeds it).
		add := func(d *gofastcore.Document) {
			if path := pkg.Written(rel.Target); d != nil && d.Source.Origin == nil && gofastcore.PathOK(path) {
				d.Source.Origin = &gofastcore.ChildPlace{Loc: gofastcore.Location{Path: path}} // as the file names it
			}
			out = append(out, d)
		}
		if rel.External || !ns.IsRel(rel.Type, ns.RelOLEObject, ns.RelPackage, ns.RelAltChunk, ns.RelActiveXBinary) {
			continue
		}
		if seen[rel.Target] || !pkg.Has(rel.Target) {
			continue
		}
		seen[rel.Target] = true
		name, mime, size := pkg.Label(path.Base(pkg.Written(rel.Target))), pkg.Label(pkg.ContentType(rel.Target)), pkg.Size(rel.Target)
		// An OLE object is read to be unwrapped even with nobody to
		// read the file it holds: what it is, and its name, are known so.
		object := ns.IsRel(rel.Type, ns.RelOLEObject, ns.RelActiveXBinary)
		if opts.Child == nil && (!object || !read || failure != nil) {
			// Listed, not read: there is nobody to read it.
			add(opts.ExtractChild(ctx, name, mime, nil, size))
			continue
		}
		if !read || failure != nil {
			add(listed(name, mime, size))
			continue
		}
		rc, err := pkg.Open(rel.Target)
		if err != nil {
			damaged = append(damaged, rel.Target)
			continue
		}
		var data []byte
		if object && opts.Child == nil {
			// Nobody reads the file: it is named, typed and measured from
			// as little of the object as that needs (olename.go).
			l := &lazyAt{r: rc}
			limit := func(read int64) int64 { return pkg.Remaining() - (size - read) }
			if n, m, sz, equation, ok := nameObject(l, name, mime, size, limit); ok {
				rc.Close()
				if equation {
					equations++
				} else {
					add(opts.ExtractChild(ctx, n, m, nil, sz))
				}
				continue
			}
			data, err = l.all() // not sure without the whole object
		} else {
			data, err = io.ReadAll(rc)
		}
		rc.Close()
		if err != nil {
			if errors.Is(err, opc.ErrBudget) {
				failure = opc.ErrBudget
				add(listed(name, mime, size))
				continue
			}
			damaged = append(damaged, rel.Target)
		}
		if object {
			var equation bool
			name, mime, data, equation = unwrap(name, mime, data, pkg.Remaining())
			if equation {
				equations++
				continue
			}
			if opts.Child == nil {
				add(opts.ExtractChild(ctx, name, mime, nil, int64(len(data))))
				continue
			}
		}
		// The limit on decompressed bytes is the document's and its
		// embedded files' together. The package has counted what the
		// document read so far; the budget the child draws on is brought
		// to that, and what the child used is then taken from what the
		// package may still read.
		decoded := gofastcore.DecodeBudgetFrom(ctx)
		decoded.Settle(pkg.Budget())
		// data was read for this object alone (io.ReadAll, lazyAt's
		// buffer, or what unwrap took out of it), so the child is given
		// it, not a copy.
		add(opts.ExtractChild(ctx, name, mime, gofastcore.OwnedBytes(data), int64(len(data))))
		if left := decoded.Left(); left < pkg.Budget() {
			pkg.Restore(max(left, 0))
		}
	}
	return out, damaged, equations, failure
}

// unwrap takes the file out of an OLE object, named name with the media
// type mime as a part (oleObject1.bin): the file the object packager
// wrapped, with the name it was given; an Office Open XML file in a
// Package stream or what the program wrote in a CONTENTS stream, with
// no media type, as their bytes say what they are; a Word, Excel or
// PowerPoint 97-2003 document, which is the compound file itself, named
// with its extension and media type. An equation is reported, and is no
// file. An object that is not a compound file, or that cannot be
// unwrapped within limit bytes, is handed on as it is.
func unwrap(name, mime string, data []byte, limit int64) (string, string, []byte, bool) {
	if !bytes.HasPrefix(data, cfbSignature) {
		return name, mime, data, false
	}
	f, err := cfb.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return name, mime, data, false
	}
	label := strings.TrimSuffix(name, path.Ext(name))
	o := oleobject.Inspect(f, label)
	inner, file, _, err := o.Read(f, limit)
	switch {
	case errors.Is(err, oleobject.ErrEquation):
		return name, mime, nil, true
	case errors.Is(err, oleobject.ErrWhole):
		if o.Kind == oleobject.Storage {
			return name, mime, data, false // a program's own storage: as it is
		}
		return o.Name, o.MIME, data, false
	case err != nil && len(file) == 0:
		return name, mime, data, false
	}
	return inner, o.MIME, file, false
}

// controls returns rels with, in place of each relationship to an ActiveX
// control's part, the relationships of that part to the binary of the
// control's state. A part whose relationships cannot be read is added to
// damaged; budget is set if the budget ran out while reading them.
func controls(pkg *opc.Package, rels []opc.Rel, damaged *[]string) (out []opc.Rel, budget bool) {
	found := false
	for _, rel := range rels {
		if !rel.External && ns.IsRel(rel.Type, ns.RelControl) {
			found = true
			break
		}
	}
	if !found {
		return rels, false
	}
	out = make([]opc.Rel, 0, len(rels))
	for _, rel := range rels {
		if rel.External || !ns.IsRel(rel.Type, ns.RelControl) {
			out = append(out, rel)
			continue
		}
		if !pkg.Has(rel.Target) {
			continue
		}
		own, err := pkg.Rels(rel.Target)
		switch {
		case errors.Is(err, opc.ErrBudget):
			budget = true
		case err != nil:
			*damaged = append(*damaged, opc.RelsName(rel.Target))
		}
		for _, r := range own {
			if ns.IsRel(r.Type, ns.RelActiveXBinary) {
				out = append(out, r)
			}
		}
	}
	return out, budget
}

// cfbSignature begins a compound file.
var cfbSignature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// Links reports whether a picture that is itself a link gives where it
// links to (Image.Href). It does whatever Options.Spans says, as
// go-fast-rtf gives it: Image.Href is a field of the image, not a span,
// and Spans asks for "inline formatting and links in Block.Spans". The
// readers of all four formats ask here, so that the rule is decided in
// this one place: to give it only with Spans, return opts.Spans.
func Links(opts *gofastcore.Options) bool { return true }
