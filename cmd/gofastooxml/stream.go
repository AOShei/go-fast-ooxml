package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"strings"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml"
)

// streamJSON writes the document f holds as JSON a part at a time, as
// each is read, so that what is held is about one part and not the whole
// document. The bytes are those Document.AppendJSON writes for the
// document read whole (File.Document): HTML characters as they are (no
// JSONOptions.EscapeHTML), and two spaces to a level if p indents; the
// fields of a document put its parts before its children and warnings,
// which are known only once the parts have been read. The document's
// own fields, the parts and the blocks are encoded with AppendJSON, into
// p's buffer; the cells of a table are written as partWriter says.
//
// It returns the document's warnings, its own and its parts', for the
// remarks on standard error. written says whether any of the document has
// been written: an error after that leaves the output cut short.
func streamJSON(ctx context.Context, f *gofastooxml.File, p *partWriter) (warnings []gofastcore.Warning, written bool, err error) {
	defer p.done()
	w := p.w

	// The fields before the parts, from the document with its parts
	// empty: everything up to the [] of its parts. They stay at the start
	// of the buffer until the first part is read.
	head := gofastcore.Document{SchemaVersion: gofastcore.SchemaVersion, Source: f.Source(), Metadata: f.Metadata(), Outline: f.Outline(), Parts: []gofastcore.Part{}}
	b, err := head.AppendJSON(p.buf[:0], p.options(0))
	p.buf = b
	if err != nil {
		return nil, false, err
	}
	tail := "[]}"
	if p.indent {
		tail = "[]\n}"
	}
	if !bytes.HasSuffix(b, []byte(tail)) {
		return nil, false, errors.New("the fields of a document are not in the order this command writes them")
	}
	held := len(b) - len(tail)

	n := 0
	for part, err := range f.Parts(ctx) {
		if err != nil {
			return warnings, written, err
		}
		warnings = append(warnings, part.Warnings...)
		if n == 0 {
			w.Write(p.buf[:held])
			w.WriteByte('[')
			written = true
			held = 0
		} else {
			w.WriteByte(',')
		}
		p.line(2)
		// The part is written straight into the output a block at a time,
		// and a table a row at a time, not encoded whole first: a Word
		// document is one part, as large as the document, and a sheet can
		// be tens of megabytes.
		if err := p.part(&part, 2, held); err != nil {
			return warnings, written, err
		}
		n++
		// Each part goes out as it is done.
		if err := w.Flush(); err != nil {
			return warnings, written, err
		}
	}
	if n == 0 {
		// No part: the document as it would be read whole.
		w.Write(p.buf[:held])
		w.WriteString("[]")
	} else {
		p.line(1)
		w.WriteByte(']')
	}
	written = true

	children, err := f.Children(ctx)
	if err != nil {
		return warnings, written, err
	}
	own := f.Warnings()
	warnings = append(warnings, own...)
	// Each list as it stands after the parts of a document that has
	// nothing else after them, so that the one written before an error
	// in the other is written as before.
	if len(children) > 0 {
		if err := p.after(&gofastcore.Document{Parts: []gofastcore.Part{}, Children: children}); err != nil {
			return warnings, written, err
		}
	}
	if len(own) > 0 {
		if err := p.after(&gofastcore.Document{Parts: []gofastcore.Part{}, Warnings: own}); err != nil {
			return warnings, written, err
		}
	}
	p.line(0)
	w.WriteString("}\n")
	return warnings, written, nil
}

// partWriter writes a document's JSON into the output as it would stand
// in the document, without holding the whole of it encoded: a part a
// block at a time, and the rows of a table a row at a time. The frames
// of parts and blocks, and the blocks, are encoded with AppendJSON into
// buf; the cells of a row with AppendJSONString, into cell, so that
// they are in the form of the rest whatever the toolchain.
type partWriter struct {
	w      *bufio.Writer
	indent bool
	opts   gofastcore.JSONOptions
	// One buffer per worker, reused across documents; dropped after a
	// document that grew it past 64 MiB, so one huge document does not
	// keep its memory.
	buf []byte
	// cell holds a cell, encoded; it is kept and dropped as buf is.
	cell []byte
}

// maxKeptBuffer is the capacity above which the buffer is dropped after
// a document.
const maxKeptBuffer = 64 << 20

func newPartWriter(w *bufio.Writer, indent bool) *partWriter {
	p := &partWriter{w: w, indent: indent}
	if indent {
		p.opts.Indent = "  "
	}
	return p
}

// done ends a document: the buffers are kept for the next unless they
// have grown past maxKeptBuffer.
func (p *partWriter) done() {
	if cap(p.buf) > maxKeptBuffer {
		p.buf = nil
	}
	if cap(p.cell) > maxKeptBuffer {
		p.cell = nil
	}
}

// options are the options of AppendJSON for a value at the given depth:
// the first line not indented, the rest indented to it.
func (p *partWriter) options(depth int) *gofastcore.JSONOptions {
	if !p.indent {
		return nil
	}
	p.opts.Prefix = spaces(depth)
	return &p.opts
}

// spaces is the indentation of a level.
func spaces(depth int) string {
	const blank = "                                "
	if 2*depth <= len(blank) {
		return blank[:2*depth]
	}
	return strings.Repeat("  ", depth)
}

// line ends the line and indents the next to a level, where the output
// is indented.
func (p *partWriter) line(depth int) {
	if p.indent {
		p.w.WriteByte('\n')
		p.w.WriteString(spaces(depth))
	}
}

// split finds, in the frame encoded at buf[at:], a value in which a list
// has been emptied, the list: the field of the given name, at the given
// depth, written "[]". It returns where in buf the frame's text before
// the list ends (after its "[") and where the text after it begins
// (after its "]"). ok is false if the field is not found where it is
// looked for.
func (p *partWriter) split(at, depth int, name string) (before, after int, ok bool) {
	// A field's name cannot stand so in a string, where its quotes
	// would be escaped; the fields before it hold no list of this name.
	var mark string
	if p.indent {
		mark = "\n" + spaces(depth) + `"` + name + `": []`
	} else {
		mark = `"` + name + `":[]`
	}
	i := bytes.Index(p.buf[at:], []byte(mark))
	if i < 0 {
		return 0, 0, false
	}
	end := at + i + len(mark)
	return end - 1, end, true
}

// part writes a part at the given depth. What buf holds before at is
// kept; the part is encoded after it.
func (p *partWriter) part(part *gofastcore.Part, depth, at int) error {
	if len(part.Blocks) > 0 {
		frame := *part
		frame.Blocks = []gofastcore.Block{}
		b, err := frame.AppendJSON(p.buf[:at], p.options(depth))
		p.buf = b
		if err != nil {
			return err
		}
		if before, after, ok := p.split(at, depth+1, "blocks"); ok {
			// What follows the blocks stays in the buffer, and each block
			// is encoded after it.
			end := len(p.buf)
			p.w.Write(p.buf[at:before])
			for i := range part.Blocks {
				if i > 0 {
					p.w.WriteByte(',')
				}
				p.line(depth + 2)
				if err := p.block(&part.Blocks[i], depth+2, end); err != nil {
					return err
				}
			}
			p.line(depth + 1)
			p.w.WriteByte(']')
			_, err = p.w.Write(p.buf[after:end])
			return err
		}
	}
	b, err := part.AppendJSON(p.buf[:at], p.options(depth))
	p.buf = b
	if err != nil {
		return err
	}
	_, err = p.w.Write(b[at:])
	return err
}

// block writes a block at the given depth; of a table, its rows one
// after another. What buf holds before at is kept.
func (p *partWriter) block(block *gofastcore.Block, depth, at int) error {
	if block.Table != nil && len(block.Table.Rows) > 0 {
		frame := *block
		table := *block.Table
		table.Rows = [][]string{}
		frame.Table = &table
		b, err := frame.AppendJSON(p.buf[:at], p.options(depth))
		p.buf = b
		if err != nil {
			return err
		}
		if before, after, ok := p.split(at, depth+2, "rows"); ok {
			p.w.Write(p.buf[at:before])
			for i, row := range block.Table.Rows {
				if i > 0 {
					p.w.WriteByte(',')
				}
				p.line(depth + 3)
				if err := p.row(row, depth+3); err != nil {
					return err
				}
			}
			p.line(depth + 2)
			p.w.WriteByte(']')
			_, err = p.w.Write(p.buf[after:])
			return err
		}
	}
	b, err := block.AppendJSON(p.buf[:at], p.options(depth))
	p.buf = b
	if err != nil {
		return err
	}
	_, err = p.w.Write(b[at:])
	return err
}

// after writes what follows the [] of the parts of doc, a document with
// one field after its parts, as it stands at depth 0: a comma and the
// field, without the document's closing brace.
func (p *partWriter) after(doc *gofastcore.Document) error {
	b, err := doc.AppendJSON(p.buf[:0], p.options(0))
	p.buf = b
	if err != nil {
		return err
	}
	_, end, ok := p.split(0, 1, "parts")
	closing := "}"
	if p.indent {
		closing = "\n}"
	}
	if !ok || !bytes.HasSuffix(b, []byte(closing)) {
		return errors.New("the fields of a document are not in the order this command writes them")
	}
	_, err = p.w.Write(b[end : len(b)-len(closing)])
	return err
}

// row writes the cells of a row of a table.
func (p *partWriter) row(row []string, depth int) error {
	switch {
	case row == nil:
		_, err := p.w.WriteString("null")
		return err
	case len(row) == 0:
		_, err := p.w.WriteString("[]")
		return err
	}
	p.w.WriteByte('[')
	for i, cell := range row {
		if i > 0 {
			p.w.WriteByte(',')
		}
		p.line(depth + 1)
		// Encoded straight into the output's buffer where it has room,
		// else into cell.
		if len(cell)+2 <= p.w.Available() {
			p.w.Write(gofastcore.AppendJSONString(p.w.AvailableBuffer(), cell, nil))
			continue
		}
		p.cell = gofastcore.AppendJSONString(p.cell[:0], cell, nil)
		p.w.Write(p.cell)
	}
	p.line(depth)
	return p.w.WriteByte(']')
}
