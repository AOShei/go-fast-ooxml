package wml

import (
	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/numbering"
	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ns"
	"github.com/go-fast-docs/go-fast-ooxml/internal/warn"
)

// Word numbers list items and numbered headings itself: the file stores a
// definition ("level 2 is %1.%2, decimal, starting at 1") and which
// paragraphs use it, never the label. This file reads those definitions
// (w:numbering) into go-fast-core's numbering.Lists, whose Counter turns
// them back into the label a reader sees ("4.2"), which is content: a
// contract refers to "clause 4.2", not to "the second sub-item of the
// fourth item". go-fast-msbin and go-fast-rtf count with the same engine,
// so a document numbers its lists the same in .docx, .doc and .rtf.

// maxLabelText bounds the template of a list label.
const maxLabelText = warn.MaxListLabel

// readNumbering reads w:numbering: its definitions (w:abstractNum) and
// instances (w:num). cut counts the label templates longer than
// maxLabelText, cut there.
func readNumbering(s *xmlscan.Scanner) (n *numbering.Lists, cut int) {
	n = numbering.New()
	for s.Next() != xmlscan.EOF {
		if s.Kind() != xmlscan.Start || s.Depth() != 2 {
			continue
		}
		switch {
		case s.Is(ns.Word, "abstractNum"):
			id, ok := intAttr(s, "abstractNumId")
			d := &numbering.Definition{}
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() != xmlscan.Start || s.Depth() != depth+1 {
					continue
				}
				switch {
				case s.Is(ns.Word, "lvl"):
					if i, ok := intAttr(s, "ilvl"); ok && i < numbering.MaxLevels {
						cut += readLevel(s, &d.Levels[i])
					} else {
						s.Skip()
					}
				case s.Is(ns.Word, "styleLink"):
					v, _ := s.Attr(ns.Word, "val")
					d.StyleLink = string(v)
				case s.Is(ns.Word, "numStyleLink"):
					v, _ := s.Attr(ns.Word, "val")
					d.NumStyle = string(v)
				default:
					s.Skip()
				}
			}
			if ok {
				n.Definitions[id] = d
			}
		case s.Is(ns.Word, "num"):
			id, ok := intAttr(s, "numId")
			inst := &numbering.Instance{Definition: -1}
			depth := s.Depth()
			for s.Next() != xmlscan.EOF && s.Depth() >= depth {
				if s.Kind() != xmlscan.Start || s.Depth() != depth+1 {
					continue
				}
				switch {
				case s.Is(ns.Word, "abstractNumId"):
					if v, ok := intAttr(s, "val"); ok {
						inst.Definition = v
					}
				case s.Is(ns.Word, "lvlOverride"):
					i, okLevel := intAttr(s, "ilvl")
					inner := s.Depth()
					for s.Next() != xmlscan.EOF && s.Depth() >= inner {
						if s.Kind() != xmlscan.Start || s.Depth() != inner+1 || !okLevel || i >= numbering.MaxLevels {
							continue
						}
						switch {
						case s.Is(ns.Word, "startOverride"):
							if v, ok := intAttr(s, "val"); ok {
								inst.Override[i].Start, inst.Override[i].HasStart = v, true
							}
						case s.Is(ns.Word, "lvl"):
							lv := &numbering.Level{}
							cut += readLevel(s, lv)
							inst.Override[i].Level = lv
						default:
							s.Skip()
						}
					}
				default:
					s.Skip()
				}
			}
			if ok {
				n.Instances[id] = inst
			}
		default:
			s.Skip()
		}
	}
	// A definition that defers to a numbering style uses the definition
	// that style is linked to.
	n.LinkStyles()
	return n, cut
}

func intAttr(s *xmlscan.Scanner, name string) (int, bool) {
	v, ok := s.Attr(ns.Word, name)
	if !ok {
		return 0, false
	}
	return atoi(v)
}

// readLevel reads w:lvl, whose Start is current, into l, and returns 1 if
// its label template was cut.
func readLevel(s *xmlscan.Scanner, l *numbering.Level) (cut int) {
	*l = numbering.NewLevel()
	depth := s.Depth()
	for s.Next() != xmlscan.EOF && s.Depth() >= depth {
		if s.Kind() != xmlscan.Start {
			continue
		}
		if s.Depth() == depth+2 && s.Is(ns.Word, "rFonts") {
			if v, ok := s.Attr(ns.Word, "ascii"); ok {
				l.Font = string(v)
			}
			continue
		}
		if s.Depth() != depth+1 {
			continue
		}
		switch {
		case s.Is(ns.Word, "start"):
			if v, ok := intAttr(s, "val"); ok {
				l.Start = v
			}
		case s.Is(ns.Word, "numFmt"):
			v, _ := s.Attr(ns.Word, "val")
			l.Format = string(v)
		case s.Is(ns.Word, "lvlText"):
			// A label is a few characters. It is repeated on every item
			// of the list, so a long one is bounded here.
			// The cut does not split a character: the value is valid
			// UTF-8 from the scanner, and stays so.
			v, _ := s.Attr(ns.Word, "val")
			if len(v) > maxLabelText {
				v = charset.CutUTF8(v, maxLabelText)
				cut = 1
			}
			l.Text, _ = clean.String(v, clean.Ligatures)
		case s.Is(ns.Word, "lvlRestart"):
			if v, ok := intAttr(s, "val"); ok {
				l.Restart = v
			}
		case s.Is(ns.Word, "isLgl"):
			v, has := s.Attr(ns.Word, "val")
			l.Legal = !has || isOn(v)
		case s.Is(ns.Word, "pStyle"):
			v, _ := s.Attr(ns.Word, "val")
			l.Style = string(v)
		case s.Is(ns.Word, "rPr"):
			// read on: the font of the label is inside
		default:
			s.Skip()
		}
	}
	return cut
}
