package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// whole is the JSON of the document read whole, as the command wrote it
// before it wrote a part at a time.
func whole(t testing.TB, e *gofastooxml.Extractor, path string, o *gofastcore.Options, indent bool) ([]byte, error) {
	doc, err := e.ExtractFile(context.Background(), path, o)
	if err != nil {
		return nil, err
	}
	var opts *gofastcore.JSONOptions
	if indent {
		opts = &gofastcore.JSONOptions{Indent: "  "}
	}
	out, err := doc.AppendJSON(nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	return append(out, '\n'), nil
}

// wholeRendered is the Markdown or text of the document read whole, as
// the command wrote it before it wrote a part at a time.
func wholeRendered(e *gofastooxml.Extractor, path string, o *gofastcore.Options, md bool, render *gofastcore.RenderOptions) ([]byte, error) {
	doc, err := e.ExtractFile(context.Background(), path, o)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if md {
		err = doc.WriteMarkdown(&buf, render)
	} else {
		err = doc.WriteText(&buf, render)
	}
	return buf.Bytes(), err
}

// streamed is what the command writes a part at a time: JSON, or with
// render set Markdown (md) or text.
func streamed(e *gofastooxml.Extractor, path string, o *gofastcore.Options, indent, md bool, render *gofastcore.RenderOptions) ([]byte, error) {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	open := func(head *gofastcore.Document) gofastcore.PartWriter {
		switch {
		case render != nil && md:
			return gofastcore.NewMarkdownRenderer(w, head, render)
		case render != nil:
			return gofastcore.NewTextRenderer(w, head, render)
		case indent:
			return gofastcore.NewJSONWriter(w, head, &gofastcore.JSONOptions{Indent: "  "})
		}
		return gofastcore.NewJSONWriter(w, head, nil)
	}
	_, _, err := streamFile(context.Background(), e, path, o, w, open, func() {})
	w.Flush()
	return buf.Bytes(), err
}

// sameJSON checks one file under one set of options: the same bytes, or
// the same error and nothing written.
func sameJSON(t *testing.T, path string, o gofastcore.Options, maxCells int64, indent bool) bool {
	t.Helper()
	e := &gofastooxml.Extractor{MaxCells: maxCells}
	o.Child = func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, co *gofastcore.Options) (*gofastcore.Document, error) {
		return e.Extract(ctx, r, size, co)
	}
	o.Name = filepath.Base(path)
	a, errA := whole(t, e, path, &o, indent)
	b, errB := streamed(e, path, &o, indent, false, nil)
	return same(t, path, o, fmt.Sprintf("JSON, indent %v", indent), a, b, errA, errB)
}

// sameRendered checks one file under one set of options as sameJSON
// does, in Markdown and in text.
func sameRendered(t *testing.T, path string, o gofastcore.Options, maxCells int64, render *gofastcore.RenderOptions) bool {
	t.Helper()
	e := &gofastooxml.Extractor{MaxCells: maxCells}
	o.Child = func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, co *gofastcore.Options) (*gofastcore.Document, error) {
		return e.Extract(ctx, r, size, co)
	}
	o.Name = filepath.Base(path)
	for _, md := range []bool{true, false} {
		a, errA := wholeRendered(e, path, &o, md, render)
		b, errB := streamed(e, path, &o, false, md, render)
		what := "text"
		if md {
			what = "Markdown"
		}
		if !same(t, path, o, fmt.Sprintf("%s, %+v", what, *render), a, b, errA, errB) {
			return false
		}
	}
	return true
}

// same reports whether a file gives the same bytes read whole (a) and a
// part at a time (b), or the same error and nothing written.
func same(t *testing.T, path string, o gofastcore.Options, what string, a, b []byte, errA, errB error) bool {
	t.Helper()
	switch {
	case (errA == nil) != (errB == nil):
		t.Errorf("%s %+v: read whole: %v; a part at a time: %v", path, o.Limits, errA, errB)
		return false
	case errA != nil:
		if errA.Error() != errB.Error() || len(b) > 0 {
			t.Errorf("%s: errors %q and %q, %d bytes written", path, errA, errB, len(b))
			return false
		}
		return true
	case !bytes.Equal(a, b):
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		from := max(i-80, 0)
		t.Errorf("%s (%s, workers %d, limits %+v): differ at byte %d of %d and %d:\nwhole:    %q\nstreamed: %q",
			path, what, o.Workers, o.Limits, i, len(a), len(b), a[from:min(i+80, len(a))], b[from:min(i+80, len(b))])
		return false
	}
	return true
}

// The JSON written a part at a time is the JSON of the document read
// whole, byte for byte: over the fixtures, and without -short over the
// corpus and the soak set, with one worker and with several, indented
// and on one line, and with limits low enough to be met.
func TestStreamedJSONIsTheSame(t *testing.T) {
	var files []string
	for _, f := range ooxmltest.LoadManifest(t, "fixtures.json") {
		files = append(files, f.AbsPath(t))
	}
	root, haveCorpus := ooxmltest.CorpusDir(t)
	if !testing.Short() && haveCorpus {
		filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && extensions[strings.ToLower(filepath.Ext(path))] {
				files = append(files, path)
			}
			return nil
		})
	}
	type variant struct {
		opts     gofastcore.Options
		maxCells int64
		indent   bool
	}
	variants := []variant{
		{opts: gofastcore.Options{Workers: 1}, indent: true},
		{opts: gofastcore.Options{}, indent: false},
		{opts: gofastcore.Options{Spans: true, Images: gofastcore.ImagesData, Parts: gofastcore.PartRange{First: 2, Last: 3}}, indent: true},
	}
	// Limits that a good share of files meet, in the parts or in the
	// files they embed.
	tight := gofastcore.Options{}
	tight.Limits.MaxTextBytes = 64 << 10
	tight.Limits.MaxDecodedBytes = 4 << 20
	variants = append(variants, variant{opts: tight, maxCells: 5000})
	differ := 0
	for _, path := range files {
		for _, v := range variants {
			if !sameJSON(t, path, v.opts, v.maxCells, v.indent) {
				differ++
				break
			}
		}
		if differ >= 10 {
			t.Fatal("stopping after 10 files that differ")
		}
	}
	t.Logf("%d files, %d variants each", len(files), len(variants))
	if !testing.Short() && !haveCorpus {
		ooxmltest.MissingCorpus(t, root, fmt.Sprintf("the %d files of the fixtures", len(files)))
	}
}

// The Markdown and text written a part at a time are those of the
// document read whole, byte for byte, over the same files as
// TestStreamedJSONIsTheSame, with the default options and with every
// option on, with one worker and with several, and with limits low
// enough to be met.
func TestStreamedMarkdownIsTheSame(t *testing.T) {
	var files []string
	for _, f := range ooxmltest.LoadManifest(t, "fixtures.json") {
		files = append(files, f.AbsPath(t))
	}
	root, haveCorpus := ooxmltest.CorpusDir(t)
	if !testing.Short() && haveCorpus {
		filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && extensions[strings.ToLower(filepath.Ext(path))] {
				files = append(files, path)
			}
			return nil
		})
	}
	every := &gofastcore.RenderOptions{Furniture: true, Stored: true, PartMarkers: true, LocMarkers: true, Children: true}
	type variant struct {
		opts     gofastcore.Options
		maxCells int64
		render   *gofastcore.RenderOptions
	}
	variants := []variant{
		{opts: gofastcore.Options{Workers: 1}, render: &gofastcore.RenderOptions{}},
		{opts: gofastcore.Options{Spans: true}, render: every},
		{opts: gofastcore.Options{Workers: 1, Parts: gofastcore.PartRange{First: 2, Last: 3}},
			render: &gofastcore.RenderOptions{Children: true, ExcludeDisplay: gofastcore.DisplayAny, StoredKinds: []string{gofastcore.StoredMacro}}},
	}
	tight := gofastcore.Options{}
	tight.Limits.MaxTextBytes = 64 << 10
	tight.Limits.MaxDecodedBytes = 4 << 20
	variants = append(variants, variant{opts: tight, maxCells: 5000, render: every})
	differ := 0
	for _, path := range files {
		for _, v := range variants {
			if !sameRendered(t, path, v.opts, v.maxCells, v.render) {
				differ++
				break
			}
		}
		if differ >= 10 {
			t.Fatal("stopping after 10 files that differ")
		}
	}
	t.Logf("%d files, %d variants each", len(files), len(variants))
	if !testing.Short() && !haveCorpus {
		ooxmltest.MissingCorpus(t, root, fmt.Sprintf("the %d files of the fixtures", len(files)))
	}
}

// The command's own output for one file is the indented JSON of the
// document read whole; for several, one line each.
func TestCommandJSONIsTheSame(t *testing.T) {
	a, b := fixture(t, "basic-pptx.pptx"), fixture(t, "lists.docx")
	e := &gofastooxml.Extractor{}
	opts := gofastcore.Options{}
	opts.Child = func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		return e.Extract(ctx, r, size, o)
	}
	want := func(path string, indent bool) string {
		o := opts
		o.Name = filepath.Base(path)
		out, err := whole(t, e, path, &o, indent)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if got, _, _ := command(t, "-quiet", a); got != want(a, true) {
		t.Errorf("one file:\n%s\nwant:\n%s", got, want(a, true))
	}
	if got, _, _ := command(t, "-quiet", a, b); got != want(a, false)+want(b, false) {
		t.Errorf("two files: %d bytes, want %d", len(got), len(want(a, false)+want(b, false)))
	}
}
