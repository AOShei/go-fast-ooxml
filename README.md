# go-fast-ooxml

Extracts Word, Excel, PowerPoint and Visio files (`.docx`, `.xlsx`, `.pptx`,
`.vsdx`, their macro and template variants, Visio's stencils, Excel's
binary workbooks, `.xlsb`, any of these saved as one XML file, Flat OPC,
and Office 2003's XML formats, WordprocessingML 2003 and SpreadsheetML
2003) into the shared go-fast document model,
[`gofastcore.Document`](https://github.com/go-fast-docs/go-fast-core). Standard
library and go-fast modules only.

**Status: v0.15.0 (2026-12-10), on go-fast-core v0.6.4 (schema 0.4).** What changed in each release is in
[`CHANGELOG.md`](CHANGELOG.md). Changes not yet released are in [`changelog.d`](changelog.d), one file for each.
What it promises about files from strangers is in [`SECURITY.md`](SECURITY.md).

| Format | State |
|---|---|
| Word | Text and structure are extracted: headings, list items with their computed labels (counted by go-fast-core's `numbering`, the engine go-fast-msbin and go-fast-rtf use, so a document numbers its lists the same in .docx, .doc and .rtf; a numbered paragraph with no text gives no block but counts in its list; in a table cell its label is the cell's text, a numbered column's "1.", "2.", as go-fast-rtf gives it; a paragraph in a cell merged into the cell above it, `w:vMerge` continue, is neither numbered nor counted, as Word shows the column and go-fast-msbin gives it), tables with merged cells, footnotes and endnotes with the numbers the document's settings and sections give them, comments, tracked changes, headers and footers, text boxes, pictures, embedded files, the data of charts and the text of SmartArt diagrams. What a drawing holds follows the paragraph it is anchored in, shape by shape: a shape that shows a picture and holds text (a VML shape with `v:imagedata` and a text box, a shape filled with a picture with a text box) gives the picture first, then the text, as go-fast-odf gives a frame's and as an Excel or Visio shape gives them here. A signature line (`o:signatureline`, in the shape whose picture is the line) gives, after that picture, a `note` of type `attribute` for each of the suggested signer's name, title and e-mail and the instructions to the signer, `Attrs["attribute"]` naming the attribute (`o:suggestedsigner`, `o:suggestedsigner2`, `o:suggestedsigneremail`, `o:signinginstructions`), with no display reason and whatever `Options.Images` says, as go-fast-odf gives LibreOffice's. Word's Horizontal Line, a shape the file marks as one, is a `thematic_break` in the body (not in a table, text box, header or note); a paragraph that only has a border is not one, and section, page and column breaks are layout and give no block. What the file declares about the display of text is kept (see below). With `Options.Spans`, bold, italic, underline, strike-through, superscript, subscript and links are reported as spans. **Every block records its location**: the bytes of its element in its member (`Loc.Offset`/`Length`), the body's member named by `Part.Path` (`word/document.xml`) and a block from another member by `Loc.Path`, each named as the archive writes it, with its own capitals, so that a reader can open it by that name (a footnote, endnote or comment by its element in `word/footnotes.xml` and the like, a header's paragraph in `word/header1.xml`); a paragraph is its `w:p`, a table its `w:tbl` and each row its `w:tr` (`Table.RowLocs`), a picture its `w:drawing`, `w:pict` or `w:object`, a field's code note its field from begin to end mark (or its `w:fldSimple`), text a tracked change removed its `w:del`; Word's paragraph id is `Loc.Anchor` where the file has one. In a Flat OPC file the places are in the file itself (no path), but a part it holds in base64, whose place is in the part, named; a WordprocessingML 2003 file, translated into parts in memory, gives no byte place. `Loc.Page` is the page Word last laid the block out on (from its `w:lastRenderedPageBreak` marks and explicit page breaks), given only where those marks agree with the page count Word stored (`docProps/app.xml`): Word writes no mark where a page breaks between a table's rows, so a document whose marks fall short gets no page at all rather than wrong ones |
| Excel | Every sheet is a part; its cells are tables, with what each cell displays: numbers through their number formats, dates in ISO 8601, formulas as their stored results. Declared tables, pivot tables, merged cells, comments, drop-down lists, text in shapes, pictures, charts, chart sheets, SmartArt and embedded files are read. What the file declares about the display of text is kept (see below). Sheets are read in parallel. A binary workbook (`.xlsb`) gives what the same workbook as `.xlsx` gives, its formulas read back from their compiled form |
| Visio | Every page is a part, with the size of the page. Each shape's text is paragraphs or list items, at its place on the page, in reading order; a shape that is an instance of a master takes its text and its fields' values as Visio shows them. Pictures, comments, links and the text of background pages are read, and each shape's data is a stored table after its text. A stencil's masters are parts after its pages; the data recordsets a drawing keeps are tables in the stored part. What the file declares about the display of text is kept (see below). Pages are read in parallel |
| PowerPoint | Every slide is a part, with the size of the slide. Its title is a heading and the slide's name; body text is list items with their bullets or numbers, or paragraphs; tables keep their merged cells; pictures, charts, SmartArt, speaker's notes and comments are read, and so is what the layout and master put on every slide. Every block records its location on the slide, and one from a layout or master its place there too. What the file declares about the display of text is kept (see below). Slides are read in parallel |

## How fast

Against the Python tools in use for these formats, each reading the same
file once in a process of its own, on one machine (a 12-core Ryzen 9
9900X). The table is generated by `bench/compare.py`; the corpus results,
the method and the versions are in [`bench/comparison.md`](bench/comparison.md).

<!-- comparison:begin -->
| File | Tool | Time | Peak memory | Time against this library |
|---|---|---|---|---|
| `large.docx`: 1.5 million words | **this library**, all workers | 0.075 s | 45 MB |  |
|  | **this library**, one worker | 0.084 s | 41 MB | 1.1 times |
|  | docx2txt | 0.156 s | 154 MB | 2.1 times |
|  | markitdown | 3.71 s | 329 MB | 49 times |
|  | python-docx | 3.92 s | 203 MB | 52 times |
| `large.xlsx`: 2 million cells | **this library**, all workers | 0.223 s | 165 MB |  |
|  | **this library**, one worker | 0.557 s | 117 MB | 2.5 times |
|  | openpyxl-readonly | 9.45 s | 311 MB | 42 times |
|  | openpyxl | 12.31 s | 1,140 MB | 55 times |
|  | markitdown | 63.69 s | 1,395 MB | 286 times |
| `large.pptx`: 1,500 slides | **this library**, all workers | 0.019 s | 49 MB |  |
|  | **this library**, one worker | 0.050 s | 32 MB | 2.6 times |
|  | python-pptx | 0.360 s | 117 MB | 19 times |
|  | markitdown | 1.77 s | 220 MB | 93 times |
<!-- comparison:end -->

The time for this library is the whole run of its command, writing text;
for the others it leaves out importing the library. docx2txt gives the
text of a Word file and none of its structure. In the library itself,
without starting a process, the three files take 0.03, 0.13 and 0.01
seconds with all workers, and 0.06, 0.58 and 0.05 with one.

With more than one worker (`Options.Workers`, all the CPUs by default), a
Word body or a sheet of 1 MiB or more is decompressed on a goroutine of its
own, ahead of its reading. Since parts are inflated by go-fast-core's
decompressor, about twice as fast as `compress/flate`, this gains less
than it did: on 162 Word and Excel files whose largest body or sheet is
1 MiB or more, a Word file is read 1.04 to 1.18 times as fast, the larger
the more, and a workbook 1.06 to 1.11 times (it was 1.16 to 1.26); a sheet
read through `File.Rows` 1.36 times (it was 1.66). Under 1 MiB a part is
read as before. The document is the same with any number of workers
([`bench/README.md`](bench/README.md)).

On the 788 real files of the corpus, which include damaged, encrypted and
hostile ones, this library reads 774 and refuses 14 with a reason: seven
need a password, four are archives too damaged to read, and the rest are
other formats, a legacy `.xls` and a cipher other than AES. None makes it
crash or hang. The same holds for 5,915 more from other projects' test
suites ([`bench/README.md`](bench/README.md)).

### A batch of files in one process

On 1,980 Word, Excel and PowerPoint files from Common Crawl, read in one
process against the Rust and Python libraries for these formats
([`bench/batch`](bench/batch/README.md), measured with v0.13.3 on 2026-12-05):

| Batch | Workers | This library | Fastest other |
|---|---|---|---|
| All 1,980 files | 1 | 3.54 s, 66 MB | kreuzberg: 10.1 s, 4.1 GB |
|  | 24 | 0.46 s, 341 MB | kreuzberg: 3.50 s, 11.4 GB |
| 1,411 Word files | 1 | 1.54 s, 30 MB | kreuzberg: 1.66 s, 111 MB |
| 499 Excel files | 1 | 1.84 s, 72 MB | calamine: 4.26 s, 1.6 GB |
| 70 PowerPoint files | 1 | 0.11 s, 55 MB | kreuzberg: 0.10 s, 24 MB |

### Memory against speed: GOGC

The library leaves Go's garbage collector as it is set. A program that has
memory to spare can make the collector run less often, with the `GOGC`
environment variable or `debug.SetGCPercent`, and bound the heap with
`debug.SetMemoryLimit`. On the batch of all 1,980 files:

| GOGC | One worker | 24 workers |
|---|---|---|
| 100 (Go's default) | 3.54 s, 66 MB | 0.46 s, 341 MB |
| 200 | 3.34 s, 85 MB | 0.40 s, 547 MB |
| 400 | 3.23 s, 123 MB | 0.37 s, 845 MB |

The more workers, the more a larger setting saves, and the more memory it
costs. On one of the large generated files, `GOGC=400` saves 6 to 8%.

## Using it

```go
import (
    "github.com/go-fast-docs/go-fast-core"
    "github.com/go-fast-docs/go-fast-ooxml"
)

// The whole file as one document, in the model every go-fast library shares.
doc, err := gofastooxml.ExtractFile(ctx, "report.docx", nil)
doc, err := gofastooxml.Extract(ctx, readerAt, size, &gofastcore.Options{Spans: true})
fmt.Println(doc.Markdown())
```

`Extract` reads from anything that can be read at an offset (a file, bytes
in memory); the format is decided from the file itself, never from its
name. Options are `gofastcore.Options`; the settings only this library
has are fields of `Extractor` (`MaxCells`, `MaxArchiveMembers`,
`MaxSpinCount`), which implements `gofastcore.Extractor`. Errors wrap the
shared ones (`ErrMalformed`, `ErrUnsupported`, `ErrLimitExceeded`,
`ErrNoPartsSelected`, `ErrPasswordRequired`, `ErrWrongPassword`,
`ErrKeyRequired`). A file
that is damaged in part is not an error: what could be read is returned,
with warnings that say what could not.

- **Pictures are blocks.** Every picture is an `image` block with its
  place, its size and its alternative text, unless `Options.Images` is
  `ImagesNone`; `ImagesData` adds the bytes.
- **Word forms give their names and choices**, as go-fast-rtf and
  go-fast-odf give theirs: a drop-down list or combo box (a content
  control's `w:dropDownList` or `w:comboBox`, a legacy `FORMDROPDOWN`
  field's `w:ddList`) gives its entries as a `choices` note after the
  block it stands in, one to a line, with its name in `field` (the
  control's title, else its tag; the form field's `w:name`); the note of
  a legacy form field's code carries its name in `field` too, and the
  macros it runs when it is entered or left (`w:entryMacro`,
  `w:exitMacro`) in `entry_macro` and `exit_macro`, as go-fast-rtf names
  them; the field is counted once in `input.active_content` as a field
  that runs a macro, however many it names, as go-fast-rtf and
  go-fast-msbin count it; one whose field has no code, and so no note,
  is counted in `input.unread_content` too ("field that runs a macro
  (what it runs)", go-fast-rtf's words). What is
  chosen, or typed, is the text the document shows. A ticked check box
  gives a block `checked` after its paragraph, as go-fast-odf gives a form
  control's state, with its name in `field` and `control` `checkbox`: a
  legacy `FORMCHECKBOX` field (`w:ffData/w:checkBox`) and a check box
  content control (`w14:checkbox`). Excel's form controls do the same at
  their cell (`checked`, `mixed`; `control` `checkbox` or `radio`), and
  a list or combo box gives the entries of its range on the same sheet
  as a `choices` note; their labels are the text of their stand-in
  shapes, as before.
- **Word headers and footers stand around the body**: the headers
  (`header` blocks) before it and the footers (`footer` blocks) after
  it, in the order the document names them, each part once; one whose
  text is that of one already given and shown is not given again (each
  section may have parts of its own that say the same), as go-fast-msbin
  and go-fast-odf give them. One the document's settings switch off is
  given with the reason `hidden`.
- **WordArt is text** (`v:textpath string`; a watermark is one): the
  shape's text, a paragraph a line after the paragraph it is anchored
  in, a line of the header in a header, as go-fast-msbin and go-fast-rtf
  give it.
- **Word paragraph styles say what a paragraph is** by go-fast-core's
  table of style names (`KindOfStyle`), the same for .docx, .doc, .rtf
  and OpenDocument: Title and Subtitle are headings of level 1 and 2
  (`Attrs["style"]` `title`, `subtitle`), Heading 1 to 9 headings,
  Quote, Intense Quote, Quotations and Block Text quotes, Preformatted
  Text, HTML Preformatted, Plain Text, Source Code, Code and Macro Text
  code. A style's own outline level says more than its name.
- **Embedded files are children** (`Options.Child`), each once. An OLE
  object (an `oleObject*.bin` part, a compound file) is unwrapped by
  go-fast-core's `oleobject`, as go-fast-msbin, go-fast-odf and
  go-fast-rtf unwrap theirs: the file the object packager wrapped is
  handed on with its own name; an Office Open XML file (`Package`) or
  what a program wrote (`CONTENTS`) with no media type, their bytes
  saying what they are; a Word, Excel or PowerPoint 97-2003 document as
  the compound file, named with its extension (`oleObject2.doc`) and
  media type. An equation of Equation Editor or MathType (`Equation
  Native`) is no file: it is counted in `input.unread_content`
  ("equation"). An object is unwrapped even with no `Options.Child`, so
  that it is listed by the name of the file it holds.
- **A picture that is a link says where it links to** (`Image.Href`),
  whether or not `Options.Spans` is set: it is a field of the image, not
  a span (as go-fast-rtf gives it). It counts against the text a
  document may hold as a link's address does. In Word, a
  picture with a link of its own (`a:hlinkClick` of `wp:docPr` or of
  the picture's or shape's properties, a VML shape's `href`), else the
  hyperlink (`w:hyperlink`, `#name` for a bookmark) or the `HYPERLINK`
  field whose result it is in; in PowerPoint and Excel, a picture with a
  click link (`a:hlinkClick` of its `cNvPr`; Excel writes a place in the
  workbook as `#Sheet2!A1`), on a layout or master too; in Visio, a
  picture shape with a link, which is the shape's (its default link,
  else its first). An action that starts a program, opens a file or
  runs a macro, of a slide's shape or text or of a drawing in Word or
  Excel, is not a link: it is counted in `input.active_content`, and
  what it does is read as text (below). `Markdown()` writes the link around the
  picture. A picture not in the file is named by `Attrs["href"]`, which
  is apart from this.
- **Symbol fonts are translated.** Text in Symbol, Wingdings, Wingdings 2,
  Wingdings 3 or Webdings is codes of the font, not letters: "ü" in
  Wingdings is a check mark. It is written as the characters Unicode gives
  those symbols, in all three formats, whether the font is set on the run,
  its style or the cell, and for bullets. A code Unicode has no character
  for (the Windows logo) is U+FFFD, and the part says how many with
  `text.unmapped_glyphs`.
- **A character reference to no character** XML allows (`&#0;`, a
  surrogate, a number past U+10FFFF) is read as U+FFFD, in every format,
  and the document says how many with `text.unmapped_glyphs`. Every
  reference in the XML read is counted, also one in markup whose text
  does not reach the output; a part read twice is counted once.
- **A byte that is not part of a UTF-8 character,** in XML in UTF-8, is
  read as U+FFFD, one for each byte, in every format, and the document
  says how many with `text.unmapped_glyphs`: "N byte sequences are not
  valid UTF-8 and are read as U+FFFD". The bytes counted are those of the
  text and of the attribute values read, and of the names of elements,
  attributes and processing instructions, in all the markup read, also
  markup whose text does not reach the output; a name is counted once,
  an element's at its start tag, and a part read twice is counted once.
- **A file cut short** has lost the directory at the end of its archive.
  Its members are then found by their own headers, as far as they go: a
  file that lost only its directory gives the whole document, one cut
  inside its body gives the body up to there. The document carries
  `input.repaired`, which says how many members were found and which one
  breaks off. Where too little is left to tell what the file is, the
  error is `ErrMalformed`. The recovery is go-fast-core's `ziprecover`,
  shared by every go-fast library that reads zip archives, so a cut file
  is read the same way and reported in the same words in each.
- **A date of the document properties that is not a date that can be
  read** (`dcterms:created` or `dcterms:modified` not in the W3CDTF form;
  in Office 2003's XML formats `o:Created` or `o:LastSaved`) is kept as
  written in `Metadata.Extra`, under `created` or `modified`, and
  `Metadata.Created` or `Modified` stays empty. The document says so
  with `input.repaired`, severity info: "the dcterms:created of the core
  properties is not a date that can be read; it is kept as written in
  Metadata.Extra["created"]", as go-fast-pdf and go-fast-odf say it of
  theirs.
- **A document holds at most `Limits.MaxTextBytes` of text**, 256 MiB by
  default, counted as often as it occurs and together with the files
  embedded in it. A small file can say a long text many times (one string
  that every cell refers to); the part that reaches the limit is cut off
  there with `limit.exceeded`. Every block counts 128 bytes besides its
  text, and every cell of a table 16, empty or not (core's `BlockCost` and
  `CellCost`): a file decides how many there are as freely as how long a
  string is. A table with no room for all its rows keeps those that fit.
  The targets of links count as text does,
  each time a link is written: one address may be linked to any number of
  times. An address is kept whole up to 8 KiB. The other limits are in
  [`SECURITY.md`](SECURITY.md).
- **What a fixed bound leaves out is said.** Besides the limits a caller
  sets, the reader keeps to fixed bounds, far beyond what Office writes:
  16,384 columns of a slide's table, 64 KiB of a field code, 16,384
  defined names, 1,024 series of a chart (the list is in `SECURITY.md`).
  A file that goes past one keeps what fits, and the part says what was
  left out with `limit.exceeded`, severity error, once for each bound,
  with how many: "table cells past column 16384 were not read (3 cells)",
  and for text cut short, how many bytes: "(2 names, 90 bytes left out)".
  Names and labels that reach the output (authors, names of sheets and
  shapes, a cell's stored value) are kept to 4 KiB and said the same
  way. What belongs to no part (sheets past the 65,536th, links to other
  workbooks, document properties) is said on the document.
  `limit.exceeded` is the only code for a cut, so its absence means
  nothing was cut. What the XML scanner's own bounds cut (attributes past
  the 1,024th of one tag, values, names and namespace declarations cut,
  elements nested too deep, and tags, processing instructions, document
  type declarations and references longer than 16 MiB) is said on the
  document with go-fast-core's words, each with its number ("bounds of
  the XML scanner reached: 76 attributes past the most kept of one tag
  not read", "1 tag longer than the token limit cut"). In every part (a
  Word document's, a sheet, shared strings, comments, a drawing, a slide,
  notes, a layout or master, a chart, a diagram, a Visio page,
  WordprocessingML 2003), elements nested deeper than 512 are read as
  any other, their end tags counted and not matched to their start tags,
  and their number is in that warning ("57965 elements nested too deep
  read without their end tags matched to their start tags"); their text
  is read where the reader's own bounds do not cut it. The Word
  reader reads tables and text boxes inside one another as such to 64
  deep, rubies and alternate content to 64 and the elements of an
  equation inside 511 of its elements, and reads what is nested deeper
  without the structure around it, each said in `limit.exceeded` on the
  body with its count: a paragraph in tables past 64 is a line of the
  cell around them, one in text boxes past 64 a paragraph of plain text,
  a ruby past 64 the text of its runs, alternate content past 64 by
  every choice it holds and none of its fallbacks, an element of an
  equation inside 512 or more of its elements, with all it holds, the
  text of its runs. The PowerPoint reader reads groups and alternate
  content that start within 512 elements of a slide, notes page, layout
  or master as such, and those that start deeper without recursion, said
  in `limit.exceeded` on the part with their count: the shapes in them
  placed as the group around them places its own, without the
  transforms of the groups in them, the actions of those groups given
  before their shapes, and of alternate content every choice read and
  none of its fallbacks. The Visio reader reads groups to 64 deep as
  such, and the shapes in groups nested deeper without recursion, as
  shapes of the group 64 deep, said in `limit.exceeded` with their
  count: placed as that group places its own shapes,
  without the transforms of the groups in it; each still takes after the
  shape of its own master, and a comment on a group in it follows the
  shapes the group holds. WordprocessingML 2003 is translated without
  recursion, however deep it nests. Neither the stack nor the memory the
  readers take grows with the depth, but for a file of one XML (Flat
  OPC, SpreadsheetML and WordprocessingML 2003): it is indexed first
  (`internal/xmlindex`), which keeps the names of the elements open in
  what it passes over, and the translation of WordprocessingML 2003
  keeps those of the elements it copies that are open. Both keep elements
  of one name open inside one another as one name and a count; elements
  whose names alternate take some bytes each.
  A tag longer than 16 MiB (an attribute value that long) keeps its
  element's name and the attributes that fit, the rest of the tag passed
  over, and the element, what it holds and the rest of the part are read
  on. A reference that long is kept as written; a processing instruction
  or document type declaration that long is passed over, as the reader
  passes over one that fits.
- **A document type declaration is passed over: nothing it declares is
  read.** No entity is expanded but the five of XML, and nothing it names
  outside the file is fetched; a reference to an entity it declares is
  kept as written. go-fast-core's scanner stops at the first one, before
  the root element, if it declares anything (an internal subset): the
  part is then read again from its start, with the scanner giving comments,
  processing instructions and the declaration as tokens, which the
  readers pass over, so that the part is read whole. One out of place,
  inside the root element or after another, the scanner passes over
  where it is, and the part is read on. The document says so with `input.repaired` (severity warning), in
  go-fast-core's words: "1 document type declaration with an internal
  subset passed over: nothing it declares is read, so a reference to an
  entity it declares is kept as written and counted as one to an entity
  not declared", each part's declarations counted once. A file that is
  one XML file (Flat OPC, SpreadsheetML and WordprocessingML 2003) is read
  the same way. Up to v0.14.0 such a part was lost and such a file
  refused.
- **One warning for each shared code on a document**, as go-fast-core
  asks: `input.active_content` names every kind the file holds in core's
  words (`ActiveContentMessage`): "12 actions that start a program, open
  a file or run a macro, 1 VBA project (macros) (read as text into the
  stored part); none of it is run". The kinds are go-fast-msbin's: VBA
  project (macros), DDE field, action (of a slide, or of a drawing in
  Word or Excel), action named by other than text, macro sheet (Excel
  4.0 macros), address that runs a script (a Word `HYPERLINK` field, or
  a link of any of the four formats, to a `javascript:` or `vbscript:`
  address), field that sends code to the printer (a Word `PRINT`
  field), ActiveX control (go-fast-rtf's kind for `\objocx`); and
  go-fast-odf's field that runs a macro (a Word form field's entry or
  exit macros, or a Word `MACROBUTTON` field). What each runs is read
  as text: a VBA project's code and a macro sheet's formulas into the
  stored part, a DDE, `MACROBUTTON` or `PRINT` field's code as its
  field's note, a form field's macros on its note, a script's address
  as its link's, an action as a `macro` code block where it is (below),
  or in the stored part for the notes master's and the handout master's;
  an ActiveX control's code is not in the file (the binary of its state
  is handed to `Options.Child`). An
  action that names nothing of what it runs as text is counted in
  `input.unread_content` too ("action whose target is not text"), as
  go-fast-msbin counts it, and so is a VBA project whose code
  cannot be read, and so is
  each module of a project whose source text is empty ("VBA module with
  no source text (its compiled code not read)": removed, so that only
  its compiled code runs, or none at all), in every format. Two warnings of another code on the document become one:
  their numbers added, each kind with its own in brackets, or their
  messages joined. Only `limit.exceeded` is given once for each bound
  reached. The text and decode budgets word it with core's
  `TextLimitMessage` and `DecodeLimitMessage` ("the limit on text
  (Limits.MaxTextBytes) was reached; the sheet is cut off there").
- **`input.unread_content` is worded by core** (`UnreadContentMessage`),
  as in every go-fast library: each kind with its number, named for one
  or for more ("2 audio or video clips, 1 equation"), the most
  numerous first. The kinds of speaker notes are go-fast-msbin's word
  for word.
- **An event every go-fast library can meet has the shared code.**
  Control characters removed, content of a kind not read, a supporting
  part or the document properties damaged, a formula with no stored
  result, a sparse area of a sheet written a row at a time, a file
  decrypted: `text.control_characters_removed`, `input.unread_content`,
  `input.stream_damaged`, `table.formula_no_value`, `table.region_split`,
  `input.decrypted` (go-fast-core v0.1.2). Only `ooxml.table_flattened`
  and `ooxml.integrity_mismatch` are this library's own.
- **`input.external_reference` counts the places in a file that refer
  outside it**, as every go-fast library counts them: each picture,
  object, field or action that does, and each reference of the file
  itself (an attached template, a mail merge's data source, a link to
  another workbook, the source of a pivot cache outside the workbook)
  once. The same address used in two places counts
  twice. Nothing is fetched. The message is core's
  (`ExternalReferenceMessage`), the same in all four formats and in
  every go-fast library: "3 references to files or addresses outside
  the document; nothing was fetched". It names no kinds: what is
  counted is not told apart by kind. A part of an Office file names what is
  outside by relationships (hyperlinks are not counted, nor one with no
  target, empty or missing, which refers to nothing): each element of
  its content that names one is a place, where it is read. That is a
  picture (`a:blip`, `v:imagedata`) and a picture that fills a shape, a
  group, a table cell, a background, a part of a chart or a node of a
  SmartArt diagram (`a:blip` in a fill, `v:fill`); an OLE object, on a
  slide, in Word or on a sheet (`oleObject`); a sound or video clip; a
  Word subdocument (`w:subDoc`); the workbook of a chart linked to one
  (`c:externalData`); a Visio shape's foreign data. The two forms of
  alternate content (`mc:AlternateContent`) are one place, and a
  relationship that nothing read names is one place. A part is counted
  where it is read: in Word the body, headers, footers, footnotes,
  endnotes, comments and settings; in PowerPoint the presentation and
  the slides, and the layouts, masters, notes master and handout master
  once each, however many slides show them (speaker notes are text with
  its formatting, in `.pptx` as in `.ppt`: nothing on a notes page is
  counted, and its relationships are read only for the addresses of
  links); in Excel the workbook, each sheet and its drawings, and the
  definitions of the pivot caches; in Visio
  the pages, and the background pages and masters once each; in all
  four, the charts and SmartArt diagrams read. A Word field that brings
  in a file is a place, one with the picture or object of its result
  (see What a file stores and shows nowhere). What is not read is not
  counted: Excel's legacy VML drawings, the frames of a Word document
  saved as a web page (`webSettings`). An action that opens a file (`ppaction://hlinkfile`, or
  `ppaction://hlinkpres`, another presentation at one of its slides) is
  not counted here: it is counted in `input.active_content`, as an
  action that starts a program is, and on text its address is given as
  a link's.
- **A warning that could repeat is said once.** Parts that could not be
  read to their end, and drawings that name a chart or diagram the file
  does not have, are one `input.stream_damaged` warning each, with how many
  and the first eight: "12 parts could not be read to their end (a, b,
  …, and 4 more)". A relationships part that breaks off is one of
  them, named once, and the relationships read before the damage are
  used; the package's own (`_rels/.rels`) has a message of its own.
  Core keeps at most 1,000 warnings on a part or a
  document and counts the rest in `warnings.omitted`.

**A part at a time.** `Open` gives a `File`, which reads a part when it is
asked for: the body of a Word document, a sheet, a slide.

```go
f, err := gofastooxml.Open("deck.pptx", nil)   // also OpenBytes, OpenReaderAt
defer f.Close()
f.Format(); f.NumParts(); f.Metadata(); f.Sheets()

for part, err := range f.Parts(ctx) {          // gofastcore.Part, in order
    ...                                        // nothing holds on to it afterwards
}
part, err := f.Part(ctx, 12)                   // one part, by number
doc, err := f.Document(ctx)                    // everything: what Extract returns
f.Warnings(); f.Children(ctx)
```

The parts are the ones `Extract` returns, each complete, with its warnings
and what the file declares about the display of its text. With more than one worker, up to four parts a
worker are read ahead, and each is handed on as soon as it and those
before it are read; what is held does not grow with the number of parts. A `File`
is safe for concurrent use, and each pass over it counts the limits afresh.

**A sheet too long to hold** is read a band of rows at a time:

```go
for band, err := range f.Rows(ctx, sheetNumber, 1000) {
    for _, b := range band.Blocks { ... }      // the tables of these 1,000 rows
}
```

Each band is a part like any other, with the sheet's number and name and
what the file declares about the display of its cells. Two million cells are read in 20 to 25 MB,
where the sheet read whole takes over 100 (`bench/README.md`). The price:
the sheet's part is read twice, a table that runs past the end of a band is
cut there, at the band end the caller chose, and continues in the next band
as a table marked `Continued` (the pieces a caller asks for are the only
pieces of a table: go-fast is not a chunker, and reading a sheet whole
gives each table as one block), declared
tables are not looked up, and comments, drop-down lists, shapes and
pictures are left to `Part`. Bands follow the order of the rows in the
file; a damaged file that gives its rows out of order has them sorted
within a band, not across bands. With more than one worker
(`Options.Workers`, all the CPUs by default) the sheet is decompressed on a
goroutine of its own, ahead of the reading of its rows: about 1.4 times as
fast, with the same bands.

## The command

```sh
go install github.com/go-fast-docs/go-fast-ooxml/cmd/gofastooxml@latest

gofastooxml report.docx                      # the document as JSON
gofastooxml -format markdown deck.pptx       # or markdown, or text
gofastooxml -format text -exclude-display contract.docx
gofastooxml ./archive > documents.jsonl      # every Office file under a directory
```

A directory stands for the Office files in it and below it: those named as
the formats are (`.docx`, `.xlsx`, `.pptx`, `.vsdx`, their variants,
`.xlsb`), and
the `.xml` files that are Office files saved as XML, told by their root
element; other `.xml` files are passed over without a word. A file named
on the command line is read whatever its name, and refused, with the
exit status 1, if it is not an Office file.

JSON is written a part at a time, a sheet or a slide as soon as it is
read, and within a part a block at a time and a table a row at a time, so
the command holds about one part and not its encoding as well; the output
is the same bytes as for the document read whole. A workbook of 64 MB of
text (`poc-shared-strings.xlsx` in the corpus) peaks at about 19 MB rather
than 1.7 GB, `large.docx` at about 43 MB rather than 110. Markdown and text are
written a part at a time too, the same bytes as for the document read
whole. With `-children=separate` a document is read whole, and written
with each embedded file after it.

| Flag | |
|---|---|
| `-format json\|markdown\|text` | What to print. JSON is the shared document; with several inputs, or with `-children=separate`, each document is one line |
| `-o file` | Write there instead of standard output |
| `-parts 3`, `-parts 2-5` | Only those parts: sheets, slides or pages by number |
| `-images meta\|data\|none` | Pictures: a block for each, with its place, size and alternative text (the default); their bytes too; or not at all |
| `-spans` | Bold, italic and the like, and links, as spans |
| `-unused-masters` | In a presentation, also read the layouts and masters no slide uses, into the stored part as `master` (see [PowerPoint](#powerpoint-presentations)); `Options.UnusedMasters`. Off by default |
| `-exclude-display`, `-exclude-display=hidden` | In Markdown and text, leave out text the file declares not shown or drawn with no ink: all of it (also `=true`, `=all`), or what has the reasons named (`hidden`, `no_ink`, joined by `,` or `+`); `=false` or `=` leaves nothing out. JSON always has everything |
| `-furniture`, `-part-markers` | In Markdown and text: include running headers and footers; put a line before each part saying which it is |
| `-loc-markers` | In Markdown and text, put a line before each block saying where it is in the source (its part, then page, box, cell range, member, byte offset and length, characters, anchor), as the JSON's `loc` gives them |
| `-stored`, `-stored=field_code,macro` | In Markdown and text, include what the file stores and shows nowhere: all of it (also `=true`, `=all`), or only the kinds named (joined by `,` or `+`; see [What a file stores](#what-a-file-stores-and-shows-nowhere)); `=false` or `=` leaves it out |
| `-children` | In Markdown and text, the documents a file embeds, each after a line naming it (`[child 1: book.xlsx]`); on by default, `-children=false` leaves them out; `-children=separate` writes each, in every format, as a document of its own after its parent, its `source.origin` saying where it stands (JSON then a document a line) |
| `-workers n` | Sheets, slides or pages read at a time |
| `-max-cells n`, `-max-decoded-bytes n`, `-max-text-bytes n` | The limits; `-1` for none |
| `-password p` | The password of an encrypted file, and of encrypted files embedded in it |
| `-key file` | A private key (RSA; PEM or DER, PKCS #1 or #8) for a file encrypted for its certificate, and for encrypted files embedded in it; may be given more than once. An encrypted key file is not read |
| `-max-spin-count n` | Rounds of hashing an encrypted file may ask for when a password is tried |
| `-quiet`, `-version` | |

Only documents go to standard output. A file that cannot be read is
reported on standard error and makes the exit status 1; the other inputs
are still read. Unless `-quiet` is given, a line on standard error names
the files that have a warning of severity error. Office
files embedded in a document are extracted too, into its `children`.
Embedded files of other formats are listed only, with `child.unsupported`, whose message says so: the umbrella command `gofast` of [go-fast](https://github.com/go-fast-docs/go-fast) reads documents with files of other formats in them.

## Office files saved as XML

### Flat OPC

Word and PowerPoint can save a document as one XML file in place of a zip
archive ("Word XML Document", "PowerPoint XML Presentation"): Flat OPC,
whose root is `pkg:package` in the namespace
`http://schemas.microsoft.com/office/2006/xmlPackage`. Each part of the
package is an element stating its name and content type, with its XML
inline or its bytes in base64. Such a file is read as the package it
stands for, by the same readers, and gives the same document: its
`format` and `mime` are those of the package (`docx`, `xlsx` or `pptx`),
and `metadata.extra["packaging"]` is `flat_opc`. Every file of the corpus
and of the soak set written as Flat OPC gives the document the file
gives (`TestFlatOPCReadsAsItsPackage`, 6,502 files; the others are refused,
or read by a recovery path, as packages).

A part's XML is read where it is in the file, with the namespaces
declared around it; a binary part is decoded as it is read, and counts
against `Limits.MaxDecodedBytes` as a decompressed part does. One pass
over the file finds the parts, reading only the package's own elements
and skipping over the parts' content, so a part whose XML is malformed
fails as that part, as in an archive. A file cut short is read up to the
last complete part, with an `input.repaired` warning saying where it
breaks off. A file in UTF-16 or a single-byte encoding is converted to
UTF-8 in memory first (Office writes UTF-8). A document type declaration
is passed over, as in every part: nothing it declares is read.

### SpreadsheetML 2003

Excel 2002 and 2003 saved workbooks as "XML Spreadsheet 2003": one XML
file whose root is `Workbook` in the namespace
`urn:schemas-microsoft-com:office:spreadsheet`. It is a schema of its own,
older than `.xlsx`, but what it says of cells is what `.xlsx` says, and it
is read into the same sheets by the same code: number formats, dates in
ISO 8601, cell types, merged cells, hidden rows, columns and sheets,
comments, links (with `Options.Spans`), drop-down lists, defined names
(in the stored part), sparse regions as tables of one row
(`table.region_split`), limits, `File.Sheets` and
`File.Rows`. Its `format` is `spreadsheetml` and its `mime`
`application/vnd.ms-spreadsheetml`. Every workbook of the corpus written as
SpreadsheetML 2003 by the test harness shows the cells, merged ranges and
hidden rows and columns its `.xlsx` shows (`TestSpreadsheetMLReadsAsXlsx`,
1,776 workbooks; the others are refused or read past damage as `.xlsx`).
The 37 SpreadsheetML files in LibreOffice's, PhpSpreadsheet's and Tika's
test suites are read (one, malformed on purpose, up to where it breaks
off).

What the format does differently, and how it is read:

- **Positions.** Rows and cells follow one another; `ss:Index` (from 1)
  jumps ahead, and `ss:Span` repeats a row or column. A cell with no index
  comes after the cell before it, past the cells merged with it or with a
  cell above.
- **Styles** are named (`ss:StyleID`) and inherit through `ss:Parent`. A
  cell with none has its row's, then its column's, then the style named
  `Default`. Number formats are format codes, or the names Excel gives
  its built-in formats there ("General Number", "General Date", "Long
  Date", "Medium Date", "Short Date", "Long Time", "Medium Time", "Short
  Time", "Currency", "Euro Currency", "Fixed", "Standard", "Percent",
  "Scientific", "Yes/No", "True/False", "On/Off"), which are those of
  Visual Basic's `Format` function. A date's format decides only whether
  a date, a time or both are shown, since dates are given in ISO 8601.
- **Dates** are written as dates (`ss:Type="DateTime"`) and read into the
  serial numbers `.xlsx` holds, in the workbook's date system (1900, with
  Excel's 29 February 1900, or 1904). A date whose style is General is
  shown as a date and time.
- **Merged cells** are the extra cells a cell covers: `ss:MergeAcross`,
  `ss:MergeDown`.
- **Formulas** are in R1C1 notation (`=R[-1]C+1`); with `Options.Cells`
  they are given in A1 notation (`=B4+1`), as are defined names and the
  cells a drop-down list is for.
- **Comments** are inside their cells (`Comment`), links are a cell's
  `ss:HRef`. Rich text is HTML inside `ss:Data`; its text is read, and
  its formatting is not.
- The format holds no pictures, charts or shapes.

The file is indexed once, as Flat OPC is (`internal/xmlindex`): its
worksheets, styles, names and properties are elements, each read as a
part, so a worksheet whose XML is malformed fails alone, and a file cut
short gives the sheets complete before the cut, with an `input.repaired`
warning. Document properties come from `o:DocumentProperties`, under the
keys the `.xlsx` properties use, and its custom properties from
`o:CustomDocumentProperties`, into the stored part as `.xlsx`'s are.

Files of this format written by programs other than Office declare many
encodings. The scanner, go-fast-core's `xmlscan`, reads every encoding of
the WHATWG Encoding Standard but `replacement`, by any of its names, and the code page names
`cp874`, `cp932`, `cp936`, `cp949`, `cp950` and `cp10000`, in every
format; as in that standard, ISO 8859-1 is read as Windows-1252.

### WordprocessingML 2003

Word 2003 saved documents as "XML Document": one XML file whose root is
`w:wordDocument` in the namespace
`http://schemas.microsoft.com/office/word/2003/wordml`. It is the direct
ancestor of the WordprocessingML of `.docx`, and is read by translating it
into the parts of the `.docx` it corresponds to, which the Word reader
then reads as any other (`internal/wordml`): headings from styles and
their `basedOn` chains, lists with their computed labels, tables with
merged cells, footnotes and endnotes, comments, tracked changes (text
given with insertions accepted, deletions as notes), headers and footers,
links, fields, hidden text, pictures. Its `format` is `wordml` and its
`mime` `application/vnd.ms-wordml`.

What is translated:

- Names 2003 hyphenates are camel-cased (`sz-cs` is `szCs`, `line-rule`
  `lineRule`, `h-ansi` `hAnsi`); `fareast` is `eastAsia`, `vmerge`
  `vMerge`.
- Styles (`w:styles`), lists (`w:lists`) and settings (`w:docPr`) are in
  the document; they become their parts. A paragraph's `w:listPr`
  (`w:ilvl`, `w:ilfo`) is `w:numPr`; `w:listDef` and `w:list` are
  `w:abstractNum` and `w:num`; a level's number format is a number
  (`w:nfc`), translated into its name.
- Footnotes, endnotes and comments are written where they are cited;
  they go into their parts, with a reference where they were. Headers and
  footers are written in their section's `w:sectPr`; they become parts the
  section names (`odd` is `default`).
- Revisions, comments and bookmarks are `aml:annotation` elements:
  `Word.Insertion` is `w:ins`, `Word.Deletion` `w:del`, `Word.Comment` a
  comment with `Word.Comment.Start` and `.End` around its range,
  `Word.Bookmark.Start` and `.End` a bookmark. Formatting changes are left
  out.
- Links are `w:hlink`, with the address in `w:dest` and a place in the
  document in `w:bookmark`.
- Pictures are VML whose `v:imagedata` names a `w:binData`, the picture in
  base64, by a `wordml://` name; each becomes a media part, counted
  against `Limits.MaxDecodedBytes`.
- The VBA project is `w:docSuppData/w:binData` named `editdata.mso`, in
  base64: an ActiveMime container that holds, compressed, the compound
  file a `.docm` keeps as `word/vbaProject.bin`. It becomes that part, and
  its modules' code is read into the stored part as a `.docm`'s is. One
  that is not such a container, or whose compound file cannot be found,
  is counted in `input.active_content` and `input.unread_content` ("VBA
  project (macros) not read").
- `wx:sect` and `wx:sub-section`, which only group, are left out around
  what they hold, as are smart tags and other elements of namespaces the
  format does not define; Word's hints (`wx:`) are dropped.

Word 2003 has no charts or equations of its own kind: it saves a picture
of each, which is read as a picture. Tika's test suite has one document
saved both ways, as Word 2003 XML and as Flat OPC from a later Word; the
two give the same blocks but for those pictures, a move that 2003 records
as an insertion and a deletion, and two citation fields and the
bibliography's sources, which the 2003 file does not hold. LibreOffice
was asked to write 200 corpus documents as Word 2003 XML and wrote 189;
their words agree with their `.docx` documents' at 0.75 on average, and
each difference looked at (the documents that differ most, and those
whose headings differ) came from what LibreOffice's writing lost or
changed: the text of text boxes, tables and content controls, tabs,
charts and equations
written as objects, and heading styles under LibreOffice's own names with
no outline level.

A body whose XML is malformed, or that a cut file breaks off in, is read
up to that place, with an `input.repaired` warning.

The root element decides: XML of any other kind is refused with
`ErrUnsupported`, its root named in the message, so that XML sent here by
mistake is seen to be. Office's `<?mso-application?>` instruction is not
needed, and not trusted.

## Encrypted files

A file encrypted with a password is opened with `Options.Password`:

```go
doc, err := gofastooxml.ExtractFile(ctx, "accounts.xlsx", &gofastcore.Options{Password: "..."})
```

Both ways Office has of encrypting with a password are read: the one of
Office 2007 ("standard": AES, SHA-1), which LibreOffice still writes, and
the one of Office 2010 and later ("agile": AES-128, 192 or 256 with SHA-1,
SHA-256, SHA-384, SHA-512 or MD5). The document is the one the file would give
unencrypted, with `Metadata.Encrypted` set and an `input.decrypted`
warning that names the scheme and what opened it.

- **The password is verified before anything is decrypted.** Without one
  the error is `ErrPasswordRequired`; with one that does not open the file,
  `ErrWrongPassword`.
- **Excel's own password is tried without being asked for.** A workbook
  that is protected, but has no password to open it, is encrypted by Excel
  with a fixed password that Excel itself tries silently. Such a file
  opens with no password given, and the warning says that is how.
  `Metadata.Encrypted` is set all the same: it says what the file was,
  not who supplied the password.
- **Nothing is held decrypted.** The package is decrypted piece by piece
  as the parts are read, also from several workers at once.
- **A file that was changed after it was encrypted says so.** The agile
  scheme stores a keyed hash of the encrypted file; where it does not
  match, the document carries `ooxml.integrity_mismatch`, and is extracted
  all the same.
- **What a wrong guess costs is the file's to say**, as rounds of hashing:
  Office writes 100,000, about a hundredth of a second. `Extractor.MaxSpinCount`
  bounds it (a million by default); a file that asks for more is refused
  with `ErrLimitExceeded`. The check stops when the context is cancelled.
- An encrypted file embedded in a document is opened with the same
  password; if that does not open it, it is listed with `child.encrypted`.
  A document and everything embedded in it share one allowance for
  password checks, ten times `MaxSpinCount`, so that a document with
  thousands of encrypted attachments cannot cost thousands of checks; past
  it, further encrypted files are listed with `child.failed` and the
  reason.

**Encrypted for a certificate.** The agile scheme can encrypt the file's
key for certificates as well as for the password: whoever has the private
key of one opens the file without the password. Such a file is opened with
the key in `Options.Keys`, a `crypto.Decrypter`, so the key may be kept in
hardware or in another process:

```go
doc, err := gofastooxml.ExtractFile(ctx, "board.docx", &gofastcore.Options{Keys: []crypto.Decrypter{rsaKey}})
```

- A key is tried on the certificates whose public key is its own, and the
  file's verifier for the certificate is checked before anything is
  decrypted. The keys are RSA, the only kind the scheme uses. A key costs
  no rounds of hashing, and is tried before any password.
- The `input.decrypted` warning names the certificate that opened the
  file. Opened with the password, it says what certificates the key is also
  encrypted for.
- Opened with neither, the error wraps `ErrKeyRequired`, beside
  `ErrPasswordRequired` or `ErrWrongPassword` when the file can also be
  opened with a password, as the specification requires of every file. The
  message names the certificates (at most three).
- No file encrypted for a certificate by Office was at hand. The reader
  follows the published specification ([MS-OFFCRYPTO] 2.3.4.10), and is
  tested against an encryptor written for the tests from the same text.
  The specification does not say how the key is padded for RSA: PKCS #1
  v1.5, which Office's cryptographic interface gives by default, is tried
  first, then OAEP; the verifier decides. A mistake in this reading shows
  as a refusal, never as wrong text, because the verifier and the
  integrity check both fail on a wrong key.

**Not read:** files protected by rights management, ciphers other than
AES, and the legacy binary formats
(`.doc`, `.xls`, `.ppt`), which share the container of encrypted files:
each is refused with `ErrUnsupported` and a message that says which it is.
A file protected by rights management cannot be read here at all: its key
is in a licence that a rights-management server issues to the people the
document names, and this library contacts no server. The message says so,
and an embedded one is listed with `child.unsupported` and the same
message.

## Excel workbooks

**Cells are given as displayed.** A cell holding 1234.5 with the format
`#,##0.00` is `1,234.50`; 0.125 as `0.0%` is `12.5%`. The number-format
engine (go-fast-core's `numfmt`) handles sections for negative numbers,
zero and text, conditions, thousands and scaling, percent, scientific and
engineering notation, fractions, durations, currency and literal text. It
agrees with LibreOffice on a table of 7,392 pairs of a format and a value,
and on the cells of 446 real workbooks, apart from the differences
`bench/README.md` lists.

Four things are not as displayed, on purpose:

- **Dates and times are in ISO 8601** whatever the format: `2026-03-04`,
  `2026-03-04T14:30:00`, `14:30:00`. `03/04/2026` is two different days
  depending on where the file was made. What is written follows the value,
  so nothing it holds is lost: a cell formatted to show only the date still
  gives its time of day if it has one. Durations (`[h]:mm`) are not dates
  and are given as displayed.
- **General numbers keep all fifteen digits** a spreadsheet stores. Excel
  shows a number of twelve digits or more in scientific notation; an
  account number should not become `1.23457E+11`.
- **Padding is one space.** Formats can ask for blank space as wide as some
  character, or for a character repeated to fill the cell. Neither is
  reproduced, and the white space a format adds at the ends of a cell's
  text (the accounting formats' `_(@_)`) is not written (go-fast-core's
  `numfmt.Format.TextKept`).
- **A value its format displays as nothing is written out**, with the
  reason `hidden`, except zero: formats blank zeros as a matter of
  course.

**A cell's text is what the cell holds, white space at its ends
included**: `  au bord  ` is `"  au bord  "`, and a cell of white space
alone is a cell, as Excel counts it not blank. In an `.xlsx` the white
space at the ends of a text element (`t`) is the cell's where
`xml:space="preserve"` is in force there: on the element, or inherited
from its run, string, cell, row, `sheetData`, the worksheet or the
shared strings (`xml:space="default"` ends it). Elsewhere it is
dropped, as the Word reader drops a `w:t`'s. An `.xlsb`'s strings, which have no
such mark, and a SpreadsheetML 2003 workbook's `Data` are kept as
written, as is a formula's text result (`v`). An
error's code and a date stored as text (`t="e"`, `t="d"`) are values, not
text, and white space around them is not kept. Comments and the
messages and lists of drop-down lists are blocks or labels, with no white
space at their ends.

A formula gives its stored result. Formulas are not evaluated, and one
stored without a result is an empty cell, reported as
`table.formula_no_value`.

**What a cell holds besides its text** is in `Table.Cells`, an entry for
each cell that has something:

- with `Options.Spans`, where the cell links to: an address, or `#` and a
  place in the workbook;
- with `Options.Cells`, its formula as Excel shows it, without `=` (a
  formula a range of cells shares is moved to each cell, as Excel moves
  it), and the type of its value (`number`, `date`, `bool`, `error`,
  `text`) with the value where the text does not show it in full: 0.333 in
  a cell showing `33%`, a date's serial number. Across the 30,144 formulas
  and 1,326 links of the corpus's workbooks, these agree with openpyxl's
  (`TestExcelCellDetailsAsOpenpyxl`); openpyxl leaves out spaces some
  shared formulas have, which are kept here. On a sheet of numbers there
  is an entry for every cell: `large.xlsx` takes about half as long again
  to read with `Cells`, and allocates three times as much.

Markdown writes the links of cells; formulas and values are only in the
document, since a formula can hold text nobody sees on the sheet.

**What a workbook stores and shows on no sheet** is in a last part of
kind `stored`: its defined names (`Rate: 0.2`; a name
can stand for a text that appears nowhere else), the code of its Excel 4
macro sheets, one formula to a line, the code of its VBA project, the
records of pivot caches whose source is gone and the formulas of
calculated fields, and custom XML data (see
[What a file stores and shows nowhere](#what-a-file-stores-and-shows-nowhere)).
It is read as data, never evaluated, and comes with the whole document,
not with a range of parts.

**Drop-down lists** (data validations of type list) are `note` blocks of
type `choices` at the cells they are for, with those cells in `loc.range`:
the values of a list written out in the file, one per line, or the
reference a list is taken from (`=$D$1:$D$3`, `=Lists!$A$1:$A$12`), since
those values are in the text of their cells. A list whose arrow the file
hides, or whose cells are all in hidden rows or columns, has the reason
`hidden`. Both the older kind and the newer kind kept in the sheet's
extension list are read. The 56 lists of the corpus's workbooks agree with
openpyxl's (`TestExcelDropDownListsAsOpenpyxl`); openpyxl does not read
the newer kind. Other kinds of validation offer nothing to choose from and
are not read.

**Order.** A sheet's blocks follow the cells they sit at, row by row and,
in a row, from left to right:
- a table at its first cell;
- a comment at its cell, and a drop-down list at the first cell it is for;
- a shape, picture or chart at the cell it is anchored to.

At one cell, a table comes first, then notes, then what floats over the
sheet.

A picture placed in a cell (Excel 365's rich values: the cell's `vm`,
`xl/metadata.xml`, `xl/richData`) is an `image` block at that cell, with
the alternative text the rich value has; the cell keeps the value it
holds for older programs (`#VALUE!`).

A sheet's page headers and footers (`headerFooter`: odd, even and first
page) are `header` and `footer` blocks of its part, the headers before
its cells and the footers after them, which the renderers leave out
unless asked for, as a Word document's are. Their left, centre and right
sections are a tab apart; the fields Excel fills in are written as its
dialog names them (`&[Page]`, `&[Pages]`, `&[Date]`, `&[Time]`,
`&[File]`, `&[Tab]`, `&[Path]`, `&[Picture]`), and what sets how the text
looks (fonts, sizes, colours, bold) is left out, as go-fast-core's
`headercode` reads the code, the same for go-fast-msbin's `.xls` sheets.
An even page's where odd and even pages do not differ, and a first page's
where the first does not differ, are declared `hidden`.

The messages of a data validation (any kind, a list or a number range
or another) are `attribute` notes at the cells it is for: a note for each
of its input message's title and text and its error message's title and
text, the attribute's name (`promptTitle`, `prompt`, `errorTitle`,
`error`) in `attribute`, as go-fast-msbin gives a `.xls` file's.

A comment, a drop-down list or a validation's message on a cell of a table follows that table
directly instead, as a note in a cell follows its table in go-fast-core's
rules 8 and 9. The table's notes come in the order of their cells, and at
one cell comments come before lists.

A note on a cell outside every table stays at its cell. `loc.range` is
always the note's own cell or cells.

**Tables.** A table the workbook declares is one table block, with its
header row. The other cells are grouped into blocks separated by empty rows
and columns; those boundaries are a reading of the layout, so such tables
have `origin: inferred`. Every block records its location on the sheet in
`loc.range`, and a row for each row of it: row *i* of a table (from 0) is
the first row of its `loc.range` plus *i*, and so `Table.RowLocs` is left
empty for a workbook's tables (go-fast-msbin gives a `.xls` sheet's the
same way). An area whose cells are so scattered that the rectangle around
them is nearly all empty is written as one table per run of adjacent cells,
with `table.region_split`. A table is one block however large: nothing is
cut into pieces by size (go-fast is not a text splitter or chunker, as
go-fast-core's README says); what bounds it are the limits below, which
cut it off.

**Limits.** Besides the limits of `gofastcore.Options`, `Extractor.MaxCells`
bounds the cells kept from a workbook (20 million by default), and the text
of the cells is bounded by `Limits.MaxTextBytes`, counted each time it is
used: a long string that a million cells refer to is small in the file and
large in the result. A sheet that reaches a limit is cut off there, with
`limit.exceeded`: a table it reaches keeps the rows that fit, as one
block, and nothing after it continues.

A chart's table is not cells of the sheet: its `loc.range` is the cell the
chart is anchored to, and its role is `chart` (see
[Charts and SmartArt](#charts-and-smartart)). A chart sheet is a part with
no cells; its chart's blocks have no `loc.range`.

**Pivot tables.** A pivot table is the cells it fills, written when it was
last laid out: they are read as one table, like a declared table, with the
pivot table's name and `role` `pivot`, its header rows those above its
first row of values. A pivot table that is laid out only when the file is
opened has no cells yet, and gives no table. A pivot table is drawn from a cache, the records of its
source kept in the workbook. Where the source is a range or table of the
workbook, the records repeat cells that are read and are not read again.
Where it is another workbook, a connection to a database, scenarios, or a
sheet or name the workbook no longer has, the records are data the file
holds and shows nowhere: they are a table in the stored part, with
`stored` `pivot_cache`, the names of the cache's fields
as its header row and a row for each record (or, for a cache that keeps no
records, the values each field takes, a column each). Over the corpus and
the soak set, every pivot table openpyxl finds whose region has cells is
such a table, and every cache whose source is gone is in the stored part
with its fields and its number of records (`TestPivotsAsOpenpyxl`,
`GOFAST_PIVOTS_SOAK=1` for the soak set).

A cache whose source is outside the file counts once in
`input.external_reference`, as a reference of the workbook as a whole:
another workbook, named by a relationship of the cache's definition
(`worksheetSource` or the `rangeSet`s of a consolidation, however many
they name), or a connection (`connectionId`) to a database, an OLAP
cube, a web page or a file. A connection to the workbook's own data
model, to a range of it, or to a query it holds (Power Query, whose data
source is `$Workbook$`) is in the file and does not count; what such a
query reads is the query's, which is not read. A connection the workbook
does not list counts, the cache saying its source is outside. Two caches
drawn from one connection count twice. The connections of a binary
workbook (`connections.bin`) are records that are not read: its caches
drawn from one count only where it lists no connections. A relationship outside the file that a cache's definition has
and nothing in it names counts once, as in every part read.

**Binary workbooks (`.xlsb`).** Excel's binary format is the package of an
`.xlsx` file whose workbook, sheets, shared strings, styles, comments and
tables are records ([MS-XLSB](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xlsb/)) in place of XML; its theme, drawings and
charts are XML as in `.xlsx`. The records are read into what the XML
gives, so formats, dates, tables, display reasons, limits and reading by
bands are the same code for both: the same workbook written both ways
gives the same document (`TestXlsbAsXlsx`). The source's `format` is
`xlsx`, its `mime` that of `.xlsb`.

Formulas in this format are compiled: tokens in reverse Polish order,
functions by number. They are turned back into the text Excel shows:
cells' formulas (with `Options.Cells`), defined names, drop-down lists,
the code of macro sheets and the calculated fields of pivot caches. That
includes references to a table's columns by name (`Sales[Amount]`,
`Sales[[#This Row],[Amount]]`, `Sales[#All]`), to other workbooks by the
number of their link (`[1]Rates!A1`, `'[1]Q 2'!A1`, `[1]!Tax`), the
functions of add-ins by the name the workbook lists, and the functions and
commands of Excel 4 macro sheets (`GET.CELL`, `ALERT`), whose names are
those of the specification's tables. A formula that still cannot be read
back is left out and counted in `input.unread_content` ("3 binary
formulas not read back"): wrong text would be worse than none. That is one through
a DDE or OLE link, or that names a table, column, sheet or name the
workbook does not have.

How this is checked:

- Each feature is written as a workbook in both formats, and the two
  documents are compared whole (`TestXlsbAsXlsx`, `TestXlsbFormulasAsXlsx`,
  `TestXlsbPivotsAsXlsx`).
- Over the binary workbooks of the soak set, every cell pyxlsb reads holds
  the same here (905 cells, `TestXlsbAgainstPyxlsb`).
- Every formula read back is the one LibreOffice writes when it saves the
  workbook as `.xlsx` (324 formulas, `TestXlsbFormulasAgainstLibreOffice`).
  The exception is one reference to a workbook whose path the file
  records as missing: `[1]ab!C1` here, `#REF!` in LibreOffice.
- LibreOffice reads the test workbook's references to other workbooks
  with the same text, and resolves each reference to a table's columns to
  the same table, rows and columns, though it writes them as ranges of its
  own (`TestXlsbFormulasAgainstLibreOfficeToo`).
- LibreOffice reads neither another workbook's names nor the functions of
  macro sheets, so those two are checked against the specification only.

The pivot tables of the three soak-set workbooks that have them have the
same names and places as in LibreOffice's `.xlsx`, except one that
LibreOffice lays out again. Their calculated fields have the same
formulas, except that LibreOffice quotes every field's name.

**Not read:** dialog sheets (counted in `input.unread_content`), and the
formulas of a pivot table's calculated items. Macro sheets and VBA
projects are reported as `input.active_content`, and their code is read
as text, never run.

## PowerPoint presentations

**One part per slide**, in the order of the presentation, hidden slides
included. `Width` and `Height` are the size of the slide in points, and
every block that comes from a shape has `loc.bbox`: the shape's box on the
slide, after the groups it is in have moved, scaled, turned and mirrored
it. A placeholder that does not say where it is has the place of the
placeholder it takes after, on the layout or the master.

| On the slide | In the model |
|---|---|
| Title | `heading` level 1, and the part's `Name`. A title of several paragraphs is one heading |
| Subtitle | `heading` level 2 |
| Body text and text boxes | `list_item` where the paragraph has a bullet or a number, with its level, and the bullet or the number as shown in `Marker` (`•`, `3.`, `b)`, `IV.`); `paragraph` where it has none |
| Table | `table`, with merged cells, the first row as header where the table says it is one, and `Attrs["name"]` the name of its frame (`p:cNvPr`, "Table 3"), as go-fast-odf names a table in a frame |
| Picture | `image`, with its description as text, unless `Options.Images` asks for none |
| Date, footer and slide-number placeholders | `footer`. A slide-number field shows the slide's number |
| Text the layout or the master has of its own | `header` if it is in the upper half of the slide, `footer` if in the lower; on every slide that uses it, once where layout and master repeat each other in the same place; with the reason `hidden` on a slide that switches it off (below). A slide-number field shows the slide's number |
| Speaker's notes | The text of every shape of the slide's notes page, placeholders and text boxes alike: `note` blocks of type `speaker`, one for each paragraph, with its formatting and links (`Options.Spans`), in the order the shapes of a slide are read in (a placeholder that has no place of its own takes the notes master's). A table is a `table` block with the name of its frame, as on a slide. A slide-number field shows the slide's number. The frame of the picture of the slide, and the date and the page number, which PowerPoint fills in when it prints, are not read. go-fast-msbin reads the notes of a `.ppt` file the same way |
| Header and footer of the notes pages | `header` and `footer` blocks after a slide's notes: the notes page's own, or the notes master's, with the master's own text. A header or footer the master switches off (`p:hf`) has the reason `hidden`. A slide-number field in the notes master's header, footer or own text shows the number of the slide whose notes page it is behind, as go-fast-msbin fills it in; the handout master's shows what the file saved |
| Header and footer of the handouts | `header` and `footer` blocks from the handout master, once, after the first slide. A slide-number field in them shows the first slide's number, as go-fast-msbin fills a `.ppt` file's |
| Comments, in both the older and the threaded form | `note` blocks of type `comment`, with author and date; replies follow the comment. A threaded comment anchored to a shape or group follows that shape's or group's blocks. One anchored to a range of a shape's text follows the block holding the range's first character. Other comments come after the speaker's notes: those in the older form, placed at a point of the slide, those anchored to nothing, and those whose shape gives no block |

Whether a paragraph has a bullet, how large its text is and what colour it
has are often not said on the slide: they come from the placeholder on the
layout, from the one on the master, from the master's style for that kind
of text, or from the presentation's defaults. All of those are read. The
"Click to edit" text of the placeholders on layouts and masters is not on
any slide and is not extracted.

**Layouts and masters.** What a layout or master has of its own (not in
a placeholder) is on every slide that uses it: its text, its pictures,
and its tables, charts and SmartArt diagrams, read as a slide's are, and
what the actions of those shapes do (below), after the slide's own
shapes. Each such block records its location twice: its box on the slide
(`Loc.BBox`), and the bytes of its shape's element in the layout's or
master's part (`Loc.Path`, `Loc.Offset`, `Loc.Length`; what an action
does, the bytes of its action elements). A slide that switches off what
its layout and master put on it (`showMasterSp="0"`), or whose layout
switches off its master's, is given it all the same, with the reason
`hidden`, as the file declares; text the layout repeats from its master,
in the same place, is then given twice where one is shown and the other
not. A slide-number field in that text shows the number of the slide,
as on the slide itself and in the notes master's text; the file saves
"‹#›" there.

**Sections.** A presentation's sections (`p14:sectionLst`) are its own
table of contents: `Document.Outline`, each section's name (level 1)
with the number of its first slide, 0 for a section with none.

**Reading order.** Shapes are stored in the order they were drawn, not the
order they are read in. The blocks of a slide are given title first, then
from the top down, and from left to right among shapes that start beside
each other. A group is read as one thing, at the place of the group. Shapes
that lie wholly outside the slide come after those on it, then the layout's
and master's text and pictures, the notes and the comments not anchored to a shape. The order is a reading of
the layout; what each block is and where it ends are declared, so blocks
stay `origin: native`.

**Limits.** `Extractor.MaxCells` bounds the cells of tables as it does for
workbooks. The text of a master is on every slide that uses it, so a long
master and many slides can ask for much more than the file holds: at most
about a million blocks are repeated in this way over a presentation, and a
slide past that says so with `limit.exceeded`. What a limit leaves out is
the same for any number of workers.

**Not read:** sound and video clips, counted in `input.unread_content`;
what a notes page holds besides text and tables, counted there by kind
("picture in speaker notes", "chart in speaker notes", "SmartArt diagram
in speaker notes", "object in speaker notes", "audio or video clip in
speaker notes"), an object given in two forms once, and what the notes
master holds besides its text, counted with the same kinds once for the
notes master (it is read with the first notes page; a presentation
without notes does not count it);
the lists of programmable tags that add-ins and macros store on the
presentation, its slides, layouts, masters and shapes (`p:tagLst`, a
part each), all those the file holds counted there once, whichever
slides are read ("2 programmable tag lists"); animations. An action that
starts a program, opens a file (`ppaction://hlinkfile`; a link to another
presentation, `ppaction://hlinkpres`, is one too) or runs a macro
is reported as `input.active_content` (severity info, "3 actions that
start a program, open a file or run a macro; none of it is run", "1 action
that starts …" for one) and never
run; so is an object's verb (`ppaction://ole`), which asks the program
of an embedded object to open or run it. What each does is read as
text, as go-fast-pdf reads a Launch action's: a `code` block,
`stored=macro`, with no language, a line each, in go-fast-msbin's
words: "Action run macro: <name>", "Action start program: <target>",
"Action open file: <target>" (a file, or another presentation, with
" (slide <n>)" where the action names one of its slides), "Action OLE
verb: <n>", the target that of the action's relationship; a shape's
actions in one block, after the shape's blocks at its place (a group's
after its shapes, a table cell's after the table, a text's after its
paragraphs, a SmartArt diagram's text's after the diagram), whether or
not the shape gives text. The message says so ("read as text into the
stored part"). An action that names nothing of what it runs as text (a
macro with no name, a program or file with no relationship, an object
verb left empty) gives no block: it is counted as an "action that
starts a program, opens a file or runs a macro named by other than
text", and in `input.unread_content` ("action whose target is not
text"), as go-fast-msbin counts a `.ppt` file's. The same is true of a
shape or text of a drawing on a sheet (the note at the shape's cell),
of a Word drawing (after its blocks, an action Word writes on both
`wp:docPr` and the picture once), and of the text of a SmartArt
diagram in either. On text, the address of a file it opens is given as
a link's. Each
link counts once, as go-fast-msbin counts a `.ppt` file's: runs one
after another in a text body, across paragraphs too, with the same
action and relationship are one link however many runs it is written
in, and a shape's actions (on a click, on the mouse passing over it)
are one. The actions of the shapes of the layouts and masters the
slides use are on every slide that shows those shapes, those of the
notes master after its text on every notes page, and those of the
handout master with its text, after the first slide, as their text is
(go-fast-core's rule for a master's content), each block at the place
of its elements in the master's or layout's part (a text's from its
first run's element to its last's) and at the shape's on the slide;
each is counted once, however many slides show it, whichever slides
are asked for. The actions of a layout's or master's placeholder are on
no slide (a slide's own placeholder takes after its text and look, not
its actions): they are in the stored part. For that, each slide's relationships and the layout and
master it uses are read when the file is opened, and kept for its
slide, not read again: reading the whole presentation reads nothing
more than before.

**Layouts and masters no slide uses** are read only when
`Options.UnusedMasters` asks for them (`-unused-masters`), as
go-fast-msbin and go-fast-odf read a `.ppt`'s masters and an `.odp`'s
master pages: off by default, so that a presentation is read as fast as
without them. Without it they are not read, and nothing of them is
given or counted, the actions of their shapes neither. With it, a
layout or master the presentation lists (`p:sldMasterIdLst`, and each
master's layouts) that no slide uses, as a template's are, is read when
the file is opened, and its own text, pictures and tables are in the stored part, by
go-fast-core's stored kind `master`: as a slide that used it would be
given them (`header` or `footer` by the half of the slide, each block
with its box and the bytes of its shape's element in the part), a
master's before its layouts', each block with `stored=master` and its
name in `Attrs["name"]` (the layout's or master's `p:cSld name`, or for
a master that names none its theme's, which PowerPoint shows as the
master's name). What the actions of its shapes do is with them, as
`macro`, and what its placeholders' do with the other placeholders'.
Each counts once, in `input.active_content` and the other warnings, as
a used one's does. Its placeholders are filled only by a slide and are
not given, nor their prompt text; a slide-number field in its own text
shows what the file writes in it ("‹#›"). Reading them costs time: 27%
more instructions over the corpus's 116 dev presentations, most of it
decompressing and scanning parts a slide never reads; without the
option nothing of them is read, and reading costs what it did.

## Visio drawings

All six kinds of Visio package (Visio 2013 and later) are read: drawings
(`.vsdx`), drawings with macros (`.vsdm`), templates (`.vstx`, `.vstm`)
and stencils (`.vssx`, `.vssm`). `Source.Format` is `vsdx` for all of
them; `Source.MIME` says which kind the file is
(`application/vnd.ms-visio.drawing`,
`application/vnd.ms-visio.drawing.macroEnabled.12`,
`application/vnd.ms-visio.template`,
`application/vnd.ms-visio.template.macroEnabled.12`,
`application/vnd.ms-visio.stencil`,
`application/vnd.ms-visio.stencil.macroEnabled.12`). A Visio package
without a table of content types, which some programs write, is read by
the relationships that lead to its parts, with `input.repaired` (severity
info) saying so; any other zip archive without one is refused as before.

**One part of kind `page` per foreground page**, in the order of the
drawing, named by the page's name. `Width` and `Height` are the size of
the page in points, and every block that comes from a shape has
`loc.bbox`: the shape's box on the page, measured from its top left
corner, after the groups it is in have moved, turned and mirrored it. A
drawing with no pages has one part that says so.

| In the drawing | In the model |
|---|---|
| A shape's text | `paragraph` for each paragraph; `list_item` (level 1) where the paragraph's format has a bullet, with the bullet's characters (`BulletStr`) as `Marker`, `•` when it gives none |
| A field | The value Visio stored for it on that shape (the `Field` row's `Value`) |
| A picture | `image`, unless `Options.Images` asks for none |
| A shape's link | With `Options.Spans`, a span over the shape's text with its address (its default link, else its first; the place in the target after `#`) |
| A background page | Its text on every page it is behind, after the page's own: `header` if it starts in the upper half of the background page, `footer` if in the lower; pictures stay `image`. The background page behind that one follows, in turn |
| A background page behind no page | A part of its own, after the foreground pages, in the order of the drawing: a person can open it in Visio |
| A shape's data (the Shape Data window) | A `table` after the shape's text, at its place, `stored` `shape_data`, `name` the shape's name: a row for each item, its label then its value (see below) |
| Comments | `note` blocks of type `comment`, with author and date. One on a shape (`ShapeID`) follows that shape's blocks; for a group, also those of the shapes it holds. One on the page, or on a shape that gives no block, comes after the page's own text |
| An embedded object | A child, through `Options.Child` |
| A data recordset (`visio/data`) | A `table` in the stored part, `stored` `linked_data`, `name` the recordset's name (see below) |
| The VBA project of a `.vsdm` or `.vstm` | The stored part, as for Word, Excel and PowerPoint |

**Masters.** A shape dropped from a stencil is an instance of a master,
and says only what differs from it: its place, often its field values,
rarely its text. Whatever an instance does not set (a cell, a row of a
section, its text) is the master's, and is read from there, as Visio
shows it. A shape that has text of its own, even empty, does not show the
master's. The text's formats (bullets, bold and the like, transparency)
are also taken, after the shape and its master, from the style its text
takes after. The masters of a drawing or template are not parts: their
text is on every shape that uses them.

**Shape data.** The items of a shape's Shape Data window are its
`Property` rows: the master's first, in its order, with the shape's own
values over them and without the rows the shape deletes, then the
shape's own. Each is a row of two cells: the label, or the row's name
(`Port_A`) where the label is empty, and the value exactly as Visio saved
it (the `Value` cell's `V`: a date as `2026-11-26T00:00:00`, a number as
it is stored, not as its format shows it). An item with no value is kept
with an empty value; Visio saves one with the formula `No Formula`, and
its saved value is not read. A row the file declares invisible
(`Invisible` 1) is hidden, by a `DisplayCells` region over the row
(invisible rows one under another make one region). The
table is never drawn, so Markdown and text leave it out unless
`RenderOptions.Stored` or `StoredKinds` asks for it (`-stored`,
`-stored=shape_data`); JSON always has it.

**Data recordsets.** A drawing linked to outside data (a workbook, a
database, a list) keeps a copy of the data it last fetched, as Visio's
External Data window shows it. Each recordset is a table of the stored
part, its header row the names of the columns, then a row for each
record, a value it lacks empty. The data is never fetched again.

**Stencils.** In a stencil (`.vssx`, `.vssm`) each master, which the
Shapes pane shows, is a part of kind `page`, after the stencil's pages,
in the order of the stencil, named by its name and with the size of its
page: first the description the Shapes pane shows for it (its prompt),
then its shapes' text and data, read as on a page. A master the stencil
hides has the part's `display` `hidden`.

**Reading order.** As for slides: from the top of the page down, and from
left to right among shapes that start beside each other; a line or
connector stands at its start; a group is read as one thing, at the place
of the group, with its shapes in the same order inside it; shapes wholly
off the page come after those on it, then the background pages' text and
the comments.

**Limits.** A master's text and data are on every instance of it, and a
background page's on every page in front of it, so a small file can ask
for much more than it holds: at most about a million blocks and rows of
shape data are taken in this way over a drawing, and a page past that
says so with `limit.exceeded`. `Extractor.MaxCells` bounds the cells of
shape data and recordsets as it does for workbooks. Shapes past 262,144
on a page or master, rows of a section past 16,384, background pages
more than 16 behind a page, or that lead back to a page already shown,
recordsets past 1,024 and columns of a recordset past 16,384 are left
out, each with `limit.exceeded`. Shapes in groups nested more than 64
deep are read, placed by the group 64 deep, also with `limit.exceeded`
(under "What a fixed bound leaves out is said").

**Not read:** ink. Connections between shapes give no text.

## Charts and SmartArt

The same in all three formats.

**A chart** is its data, as the chart's cache holds it: a `caption` block
with its title, then a `table` block with `role` `chart`, the chart's
type in `chart` (`bar`, `line`, `pie`; several, space-separated, for a
chart that combines them; the newer kinds by their layout: `waterfall`,
`sunburst`, `treemap`, `funnel`, `boxwhisker`, `clusteredcolumn` for a
histogram), its name in `name`, and the titles of its axes in `x_axis` and
`y_axis`. The header row has the names of the series; the first columns,
with an empty header, the categories, outermost first; then a column of
values for each series, written through their number formats as the
chart labels them (a date as a date, in ISO 8601). A bubble chart has a
second column for each series, the sizes of its bubbles. Series that do
not share their categories, such as those of a scatter chart, are tables
of their own. A title with no text of its own is the name of the chart's
one series, as Office shows it.

- The cache is what the chart was drawn from when the file was saved. The
  workbook a chart in Word or PowerPoint embeds is handed to
  `Options.Child` as an embedded file: it may hold more than the chart
  shows. Excel keeps the data of its newer charts on the sheet and none in
  the chart: such a chart's table has the names of its series only.
- **Series a chart's filter leaves out** are in the file, declared not
  drawn: they are read, in a table of their own with the reason `hidden`.
- A chart holds at most about two million points; a larger one is cut off
  with `limit.exceeded`.
- The data labels with text of their own (`c:dLbl` with `c:tx/c:rich`)
  and the text boxes drawn on a chart (`c:userShapes`) are paragraphs
  after the chart's tables, one each, its lines a line break apart; at
  most 4,096 of a chart, past which `limit.exceeded`. A label that shows
  a value, a category, a series' name or a cell's text says nothing the
  tables do not, and is not given.
- Across 1,413 series in the corpus and the soak set, the names,
  categories and values agree with python-pptx and openpyxl
  (`TestChartsAsOracles`).

**A SmartArt diagram** is the text of its data model, in the order and
nesting the model declares: a `list_item` for each paragraph of a node,
its level the node's depth. Office also keeps the drawing it made of the
diagram; where the file has it, each item has the place of the shape it
is drawn in (on a slide), and what the drawing declares is kept: a shape
marked hidden, text drawn with no ink. A node the layout draws nowhere is
in the file and on no slide, but nothing in the file switches it off: it
is an item with no reason, like any other. A drawing that is
empty, or draws none of the model, is out of date and is not used.
Text on the connectors between nodes (an arrow's label) is an item
between the nodes it joins. Against LibreOffice, which imports the
drawing, over the 111 presentations with SmartArt in the corpus and the
soak set, all 961 diagram paragraphs it shows are in this library's text
(`TestSmartArtAsLibreOffice`, `GOFAST_SMARTART_SOAK=1` for the soak set).
Where a diagram has no drawing, LibreOffice lays the model out itself and
may leave text out; that text is given here.

## What a file stores and shows nowhere

A file can keep text that nobody who opens it sees. All of it is read as
data, never run or followed, and bounded by the limits. What belongs to
the file as a whole is in a last part of kind `stored`, which comes with
the whole document, not with a range of parts; each block says what it
is in `stored`. Word's field codes stay where their fields are, in the
body or a header or footer, marked `stored` all the same. The renderers
leave out the stored part, and every block marked `stored` wherever it is,
unless `RenderOptions.Stored` is set, or `RenderOptions.StoredKinds` names
its kind; a consumer can keep stored data from a model, or review it, by
its kind.

Being stored says where the text comes from. It sets no display reason:
the file declares nothing about the display of such data, and its length
is not judged.

| `stored` | What |
|---|---|
| `master` | With `Options.UnusedMasters`: what a PowerPoint layout or master no slide uses has of its own, its text, pictures and tables, with its name in `name` (see PowerPoint) |
| `macro` | What an action that starts a program, opens a file or runs a macro does, a `code` block with no language: where the action is, a PowerPoint master's or layout's on every slide that shows its shape (see PowerPoint); in the stored part for a layout's or master's placeholder, which no slide shows, and, with `Options.UnusedMasters`, for a layout or master no slide uses. The code of a VBA project, in all four formats: a `code` block for each module, `Language` `vba`, `name` the module's. Decompressed as [MS-OVBA] describes, and decoded from the project's code page by go-fast-core's `charset`: the Windows code pages 874, 932, 936, 949, 950 and 1250 to 1258, Mac Roman and the other code pages it knows (ISO 8859, KOI8, EUC-JP, GB 18030, UTF-8 and more), as the WHATWG Encoding Standard decodes them. A character a code page does not define, or text in a code page not known, is U+FFFD, counted by `text.unmapped_glyphs`. A project whose compound file is damaged in a way that can be read past is read, with an `input.repaired` warning. All 246 modules of the corpus and the soak set are the same as olevba's (`TestMacrosAsOlevba`, `GOFAST_MACROS_SOAK=1` for the soak set). In Excel also the formulas of Excel 4 macro sheets, `language` `excel4` |
| `custom_xml` | Custom XML data with text, in all four formats: a block for each part, a line for each element with text of its own (`Abstract: …`). Attribute values are not read. Data a content control is bound to is also in the body, where the control shows it |
| `custom_property` | The custom properties of the document (`docProps/custom.xml`, `o:CustomDocumentProperties` in 2003's XML formats), in all four formats: a block for each, `name: value`, with the name as written in `name`, in the order of the file; at most 256, names to 4 KiB and values to 64 KiB, with `limit.exceeded` on the stored part past that. As go-fast-core asks of every library; before v0.8.0 they were in `Metadata.Extra` (`custom.<name>`) |
| `document_variable` | Word's document variables, `name: value` |
| `building_block` | The building blocks of a Word document's glossary (`w:glossaryDocument`), which a document or template keeps for its author to insert and does not show in its body: AutoText, cover pages, headers and footers, text boxes, the text a content control shows while it is empty. Each is read as the body is, with the glossary's own styles and numbering, into blocks (paragraphs, lists, tables, pictures, notes) marked `building_block`, with the building block's name in `name` and its gallery in `gallery` (`placeholder`, `coverPg`, `autoTxt`, `hdrs`, `ftrs`, `txtBox`, `docParts` and the others, as Word names them); a block with stored data of its own (a field's code) keeps its kind. A building block with no text gives nothing. Andrew's decision: they are content. What they hold that is counted (pictures outside the file, DDE fields) is counted with the rest of the document |
| `defined_name` | Excel's defined names |
| `shape_data` | The data of a Visio shape, as a table after its text in its page (see Visio drawings) |
| `linked_data` | A Visio data recordset: a copy the drawing keeps of the outside data it links to, as a table in the stored part |
| `pivot_cache` | The records of an Excel pivot cache whose source is gone, as a table, and the formulas of calculated fields (`Margin: =Sales*0.1`) |
| `field_code` | Every code of a Word field: a `note` of type `field` after the paragraph its field ends in (see below) |
| `after_end` | Data appended after the end of the zip archive, where Office stops reading: its text, if it is text (UTF-8), up to 1 MiB. The stored part also carries `input.trailing_data`, which says how many bytes follow the end, whatever they are |

**Field codes** in Word are the instructions of fields, whose results are
the text: a page number (`PAGE`), a cross-reference, a table of contents,
a merge field, an index entry (`XE "…"`), the branches of `IF`, a citation
tool's data (`ADDIN`). The result is text where the field is. The code is
never shown, and every code is kept, whatever the field: a `note` block of
type `field` after the paragraph its field ends in, marked `stored`
`field_code`, so that rendered text has the results and not the codes
unless `RenderOptions.Stored` is set. A code has no display reason of its
own; one in a header or footer the document switches off takes the
header's or footer's. A field in another's code is written into that code
in braces, as Word shows it (`IF { MERGEFIELD Title } = "Dr" …`), and its
result, which nothing shows, is not text. An equation field (`EQ`) and a
macro button (`MACROBUTTON`) show their codes' text.

A field that refers outside the document or runs something is counted
by its type, the first word of its code, whatever its case, read by
go-fast-core's `fieldcode` as go-fast-rtf and go-fast-msbin read it in
`.rtf` and `.doc` files: the word ends at white space, at a backslash (a
switch) or at a quote (an argument), so `INCLUDETEXT"a.docx"` is an
`INCLUDETEXT` field, and a first word in quotes is the text between
them. A `.docx` stores no number for the type, as a `.doc` does, so the
word alone says it. An `INCLUDEPICTURE`,
`INCLUDETEXT`, `INCLUDE`, `LINK` or `IMPORT` field, a `DATABASE` field
(the result of a query of a database or another data source) and an
`RD` field (a file a table of contents or an index takes in) are
`input.external_reference`, and a `DDE` or `DDEAUTO` field is
`input.active_content`, severity info ("1 DDE field, which asks another
program for data; none of it is run"). A `MACROBUTTON` field, which runs
a macro when clicked, is `input.active_content` too, as go-fast-odf
counts a `text:execute-macro` field ("1 field that runs a macro; none of
it is run"); its code, which names the macro, is its note. A `HYPERLINK`
field whose address is `javascript:` or `vbscript:` runs a script when
followed: it is `input.active_content` as well, read by go-fast-core's
`fieldcode.ScriptLink` and counted as go-fast-html counts such a link ("1
address that runs a script (javascript:, vbscript:); none of it is run");
its code is its note, and the address the link's. A `PRINT` field,
which sends its code (printer escape codes, or PostScript with `\p`,
which the printer runs) to the printer when the document is printed, is
`input.active_content` too ("1 field that sends code to the printer;
none of it is run"); its code is its note. A `CONTROL` field shows an
ActiveX control, which is counted by its part (below), not again by the
field. Fields are counted in the body,
headers, footers, footnotes, endnotes and comments, a field in another's
code too. A linked picture that is the result of an `INCLUDEPICTURE`
field, and a `LINK` field whose object is itself a linked object, are
one place, counted once. Nothing is fetched or run.

A link to an address that runs a script (`javascript:` or `vbscript:`,
whatever its case, after any leading spaces: go-fast-core's
`fieldcode.ScriptAddress`) is `input.active_content` in each of the four
formats, counted as a `HYPERLINK` field to one is: a Word `w:hyperlink`,
a PowerPoint link of a shape or of text (`a:hlinkClick`,
`a:hlinkMouseOver`), an Excel cell's hyperlink or a link of a shape of a
sheet's drawing, each once for its relationship in the parts read,
however many elements name it; a Visio shape's link, each row of its
`Hyperlink` section, its own or its master's, once for each shape. The
address is the link's, as for any other. Nothing is followed.

An ActiveX control (a part of the package's `word/activeX`,
`ppt/activeX` or `xl/activeX` folder, of content type
`application/vnd.ms-office.activeX+xml`) is `input.active_content`,
counted once for each part as go-fast-rtf counts `\objocx` and
go-fast-msbin the object of one ("2 ActiveX controls; none of it is
run"): its code is not in the file, the program it names runs it. The
binary of its state that the part names (`activeXControlBinary`), if it
has one, is handed to `Options.Child` as an embedded file, unwrapped as
an OLE object is, as go-fast-rtf hands on the control's object; one
whose state is in the part (`persistPropertyBag`) has none.

## Equations

Equations in Word and PowerPoint are written in UnicodeMath, the linear
form Word shows when an equation is switched to linear (Unicode Technical
Note 28): `x=(-b±√(b^2-4ac))/(2a)`, `∑_(k=0)^n▒((n¦k)x^k a^(n-k))`,
`lim┬(n→∞)⁡a_n`, `■(a&b@c&d)`. Every character of the equation is kept, in
order. A Word paragraph that is a display equation and nothing else is a
`formula` block with `notation` `unicodemath`; an equation in a sentence
stays in the sentence.

## What the file declares

Everything a file holds is extracted. Where the file itself declares that
text is not shown, or that it is drawn with no ink, the block says so in
`Display` (JSON `display`), as go-fast-core defines it (its README, "What
the file declares"). This library reports declarations and nothing else:
it does not judge whether a reader could see the text, or whether it is
harmful, and a block with no reason says nothing about either. Threat
detection is outside this library.

| Reason | Meaning |
|---|---|
| `hidden` | The file switches the content off |
| `no_ink` | The file declares the text drawn with no paint |

A declaration is one switch or one value, found by following the file's
own inheritance (a style, a placeholder, a master). Nothing that needs two
values compared or a threshold is reported: not colour against what is
behind it, not text size, not a place off the page or slide, not a box too
small for its text, not a shape over the text, not conditional formatting.

What is reported, by format:

| Format | `hidden` | `no_ink` |
|---|---|---|
| Word | Hidden text (`w:vanish`, `w:specVanish`), on the run or through its character style, its paragraph's style or the document defaults; hidden text and a hidden paragraph style cancel, as in Word. A text box or picture anchored in hidden text (a footnote or comment whose reference is hidden is not: the run hides the reference, and the note is in a part of its own). Text a tracked change removed keeps its hidden runs in its note. A table row whose own `w:trPr` has `w:hidden`, by a region over the row; in a table written as text, its paragraph. A drawing whose `wp:docPr` is `hidden`; within a drawing, a legacy shape or group whose style says `visibility:hidden`, or a shape, group or picture whose `cNvPr` is `hidden`, with what it holds. A header or footer the document's own settings switch off: a first-page one where no section has a different first page, an even-page one where the document does not have different odd and even pages. (A header or footer part that no section names is used by nothing, and has no reason.) | A Word 2010 text fill (`w14:textFill`) of nothing, or fully transparent |
| Excel | A hidden or very hidden sheet: the part and all its blocks. Hidden rows and columns, filtered rows among them. A value its number format displays as nothing (`;;;`), other than zero. A shape or picture marked hidden; the hidden stand-in Excel writes for a form control kept in the legacy drawing is not one. A drop-down list whose arrow is hidden or whose cells are all hidden. The series a chart's filter leaves out | Shape text with no fill, or a fill of zero opacity |
| Visio | A shape's text it hides (`HideText`), its own or its master's. A shape on layers that are all switched off (`Visible` 0); a shape also on a layer that is shown is shown, and a layer that is only not printed says nothing | Text fully transparent (`ColorTrans` 1) |
| PowerPoint | A hidden slide (`show="0"`): the part and all its blocks, its notes included. A shape or group marked hidden. Text in a table cell that a merged cell covers. A notes or handout header or footer the master switches off (`p:hf`). What the layout and master put on a slide that switches it off (`showMasterSp="0"` on the slide, or on its layout for the master's). The series a chart's filter leaves out | Text with no fill and no outline, or a fill of zero opacity, through the run, its level, the placeholders it takes after, the master's styles and the presentation's defaults |

Where only part of a paragraph has a reason, a span over that part carries
it; in a table, regions of cells do (`table.display`). In Excel, cells
side by side with the same reasons are one region, and regions of the
same columns and reasons one under another are joined; hidden rows one
under another are one region, and so are hidden columns side by side, so
a hidden column is one entry however long it is. In Visio, invisible rows
one under another are one region. In Word and PowerPoint, each cell with
a reason is a region of its own, and so is each hidden Word row. A
part's reason (a hidden sheet or slide) is on all of its blocks.
`RenderOptions.ExcludeDisplay` leaves the text with the reasons named out
of rendered output; by default it is in.

Characters that display as nothing (Unicode tag characters, bidirectional
controls, zero-width characters, variation selectors) are kept in the text
as the file has them, with no reason.

Content shown on no page but extracted by design has its own place in the
model, and no reason for that: document properties, alternative text of
pictures, comments, speaker's notes, the values of drop-down lists, field
codes, and what the file stores (see above). Formulas, with
`Options.Cells`, are in `Table.Cells`, apart from what cells show.

**Not extracted at all:** in Excel, the records of a pivot cache whose
source is in the workbook (they repeat its cells), and the formulas of a
pivot table's calculated items; in
PowerPoint, the tags that add-ins store on slides and shapes, counted
there too; attribute values of custom XML data.

## Layout

| Path | Content |
|---|---|
| `extract.go`, `file.go` | The public entry points: `Extract`, `ExtractFile`, `Extractor`; `Open` and `File`, for reading a part at a time |
| `cmd/gofastooxml` | The command |
| go-fast-core | The readers the go-fast libraries share: `xmlscan` (the XML scanner), `charset`, `opc` (the package container), `ziprecover`, `inflate`, `cfb` (compound files), `vba`, `clean`, `symbol` (symbol fonts translated to Unicode), `label` (bullets and numerals), `blocktext` (building a block's text and placing display reasons on blocks and spans), `numfmt`, `fieldcode` (the type of a Word field), `headercode` (the code of a sheet's page headers and footers) and `order` (the reading order of the shapes of a slide, a notes page or a Visio page, which go-fast-msbin sorts a `.ppt` file's shapes with too) |
| `internal/opc` | What is Office's own about a package, on go-fast-core's `opc` (the zip archive, content types, relationships, decompression budget; an archive that has lost its directory is read through `ziprecover`): which part is the document, a Visio package without content types, and a package written as XML (Flat OPC) or made of an Office 2003 file's elements, read by the same interface |
| `internal/wordml` | WordprocessingML 2003 translated into the parts of a `.docx` |
| `internal/xmlroot`, `internal/xmlindex` | Telling the Office formats saved as XML by their root element; finding where the elements of such a file are, without reading those not gone into |
| `internal/wml` | The Word reader: styles, numbering, body, tables, notes, character formatting, headers and footers, fields |
| `internal/sml` | The Excel reader: workbook, shared strings, cell styles, the streaming sheet reader, finding tables on a sheet, comments, shapes; the records of a binary workbook, and the elements of a SpreadsheetML 2003 workbook, read into the same |
| `internal/xlsb` | The records of a binary workbook (`.xlsb`): splitting a part into records, reading their fields, and turning a compiled formula back into its text |
| `internal/crypt` | The two encryption schemes of Office: reading the encryption information, verifying a password or a private key for a certificate, decrypting the package as it is read |
| `internal/vsd` | The Visio reader: pages, masters and stencils, the text of shapes, shape data, background pages, data recordsets |
| `internal/outside` | Counting the places in a file that refer outside it (`input.external_reference`) |
| `internal/pml` | The PowerPoint reader: presentation, layouts and masters, the shape tree of a slide, placeholders and what they inherit, tables, reading order, notes and comments |
| `internal/dml` | DrawingML, which all three formats use for what is drawn: colours and fills, where a shape lies, and the text of shapes with its list styles |
| `internal/chart`, `internal/diagram` | Charts, of both kinds, as tables of their data; SmartArt diagrams, from their data model and the drawing Office made of them. Shared by the three readers |
| `internal/theme`, `internal/media`, `internal/warn`, `internal/unit` | Shared by the readers: theme colours, pictures and embedded files, warning codes, what reading one part gives |
| `internal/omml` | Equations (Office Math) of Word and PowerPoint, written in UnicodeMath |
| `internal/formula` | Moving the references of a shared formula to each cell of its range; formulas in R1C1 notation read into A1 |
| `internal/stored` | What a package of any format keeps and shows nowhere (the code of its VBA project, read by go-fast-core's `vba`; its custom XML), for the stored part |
| `internal/props`, `internal/ns` | Document properties; namespace and relationship names |
| `internal/ooxmltest` | Test harness: in-memory package builder, scorers, oracle wrappers, manifest loader, the checks every extracted document must pass |
| `testdata/fixtures`, `testdata/expect`, `testdata/fixtures.json` | Small generated files with exactly known content, the expected result of each in the shared model's JSON form, and their manifest |
| `testdata/gen` | The fixture generator and the adapters for the comparison tools |
| `testdata/encrypted`, `testdata/encrypted.json` | Fixtures encrypted by msoffcrypto-tool and by LibreOffice, with their passwords |
| `testdata/fuzz` | The seed inputs of the fuzz tests |
| `testdata/api.txt` | The exported declarations of the package; a test fails when they change |
| `testdata/corpus.json`, `testdata/fetch.py` | Manifest of 788 real files from Apache POI's test suite and data.gov.uk, and the script that downloads them. The files are not in the repository |
| `testdata/soak.py` | Fetches the soak set: 5,915 Office files, 42 of them saved as XML, from the test suites of fifteen other projects, at pinned commits. Not in the repository |
| `bench` | Measurements: the comparison with the tools in use today, the soak run, the benchmarks; see `bench/README.md` |
| `SECURITY.md`, `CHANGELOG.md` | What is promised about untrusted files, and how to report a problem; what changes between versions |

## Running the tests

```sh
go test ./...
```

Tests that need LibreOffice, pandoc, the Python comparison tools or the
downloaded corpus skip themselves when those are absent. To run everything,
see `bench/README.md` and `python3 testdata/fetch.py`. A test that reads
`testdata/corpus` and finds it missing checks what it can without it (the
fixtures), then is skipped, saying so; with `GOFASTOOXML_CORPUS_REQUIRED=1`
it fails instead, for a run that is to cover the corpus. A git worktree
has no corpus: link it in, with a symbolic link to the directory or a
hard-linked copy (`cp -al`).

```sh
python3 testdata/soak.py && go test -run TestSoak -v .   # 6,703 files, under a minute
go test -run 'Budgets' -v -speed .                       # allocation budgets and the speed targets
```

## Licence

MIT. The corpus files keep their own licences, recorded per file in
`testdata/corpus.json`.
