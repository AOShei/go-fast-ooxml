# Changelog

What changes for someone who uses the library. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0 a
minor version may change the API.

## [Unreleased]

- **A formula's text result keeps the white space at its ends only where `xml:space="preserve"` is in force, as a text element does (D21 follow-up, Andrew's decisions of 2026-12-11)** (README, "Excel workbooks"). In an `.xlsx` (and `.xlsm`, `.xltx`, `.xltm`), the result of a formula of text (`v` in a cell of `t="str"`) was kept as written. [MS-OI29500] 2.1.660, note c (Part 1, 18.3.1.96, `v`), says Excel uses `xml:space` on `v` as on `t` (2.1.678, note a), with the white-space rules of XML 1.0 (2.10); Excel writes `xml:space="preserve"` on every such `v` it gives white space at an end (2,171 in 17 Excel workbooks of the development corpus, none without). Now the white space at the ends of a `v` is the cell's where `preserve` is in force there: on the `v`, or inherited from the cell, the row, `sheetData` or the worksheet's root; `xml:space="default"` ends it. A result of white space alone without it is the empty string: a result, so not `table.formula_no_value`. An `.xlsb` and SpreadsheetML 2003 are kept as written, as before. Other kinds of value are read as before.
  - Over the corpus, the soak set, the fixtures and the shared corpus's Office and XML files (15,045 dev files, 2,735 held-out), JSON, JSON with `Options.Cells` and Markdown against the main branch, 0 files missing: 2 dev files change, in all three forms, both written by development builds of LibreOffice, which writes no `xml:space` on `v` and, since its tdf#142905 (2023), reads the text of a worksheet as written: `tdf171828_fail_to_import_file.xlsx` (1,911 cells: 359 lose white space at their ends, such as `" EUR"` from the formula `IF(…, "", " EUR")`, and 1,552 results of white space alone are no longer cells) and `tdf142905.xlsx` (one cell, `"     3M   "` from `LEFT(A1&"     ",5)&LEFT(B1&"     ",5)`, now `"3M"`). No cell loses text other than white space. The held-out files, by hash: none changes.
  - Cost: over the 1,975 development workbooks (`.xlsx`, `.xltx`, `.xlsm`, `.xltm`, `.xlsb`), one worker, the collector off, the least of three readings in each of two runs, user-space instructions: 84.230 billion against 84.127 billion on the main branch, 0.12% more. Of the ways tried to write it this cost least (0.20% and 0.29% for two others): the lookup is in a function of its own, called only for a `v` of a formula of text, and the trimming only where there is white space at an end.
  - `TestExcelFormulaTextSpace` (the attribute on the `v`, the cell, the row, `sheetData` and the worksheet's root, ended by `default`; a result of white space alone; a number) fails on the main branch.
- Tests only: **`TestSpreadsheetMLReadsAsXlsx` passes with the corpus again, and the tests that read `testdata/corpus` no longer pass on their fixtures alone when it is missing.**
  - Since D21 (#172) the test failed on 11 workbooks of the corpus and the soak set (2,823 cells), all with white space at the ends of a `t` with no `xml:space="preserve"` in force, written by other programs than Excel (the Open XML SDK, NPOI, a Java writer, generators, LibreOffice 5.1's runs). The SpreadsheetML 2003 twin the harness writes (`ooxmltest.SpreadsheetML2003`) read the `t` with `encoding/xml`, which keeps all white space, and wrote it into `Data`, which is kept as written: the two readings applied different rules to the same text. The twin now takes each `t`, and a formula's text result in `v`, as the library does (`preserve` on the element or around it, `default` ending it); its shared strings are read a token at a time, the `t` of the item and of its runs only, as before. Over the corpus: 1,863 workbooks, 1,775 the same as SpreadsheetML 2003, 0 differ, 87 not comparable.
  - The test walked `testdata/fixtures` and `testdata/corpus` and passed over a missing directory without a word, so in a git worktree, where the corpus is not, it passed on the 4 fixtures' workbooks. New `ooxmltest.CorpusDir` and `ooxmltest.MissingCorpus`: a test that reads `testdata/corpus` checks what it can without it (the fixtures), then is skipped, saying the corpus is missing and what was checked; with `GOFASTOOXML_CORPUS_REQUIRED` set it fails instead. A symbolic link to the corpus is resolved, so a walk goes into it. The same in `TestFlatOPCReadsAsItsPackage`, `TestRowsTheSameWithAnyWorkers`, `TestLargePartsTheSameWithAnyWorkers`, `TestSoak`, the `.xlsb` oracles, `TestStreamedJSONIsTheSame`, `TestStreamedMarkdownIsTheSame`, `internal/media`'s `TestNameObjectAsUnwrap`, and the chart, macro, SmartArt and pivot oracles (with their soak options).

- **Visio shapes in groups nested more than 64 deep are read (after D19 and D20).** They were left out with all they held, counted in `limit.exceeded` ("shapes in groups nested more than 64 deep were not read", one for each shape at the bound, whatever it held). The reader now reads groups to 64 deep as before, and the Shapes element of a group 64 deep without recursion: every shape in it, at any depth, is read as a shape of that group, in the order of the part. Each is placed as the group 64 deep places its own shapes, without the transforms of the groups in it, and the page says so in `limit.exceeded` at severity `error`, with the count of shapes in groups nested deeper ("shapes in groups nested more than 64 deep were read without recursion: placed as the group 64 deep around them places its own shapes, without the transforms of the groups in it (12 shapes)"); those of a master are said where its other bounds are (on the document, and on the master's own part for a stencil's master). A shape of an instance of a master still takes after the shape of its own master: the master in force at each level is kept on a stack of the groups open, four bytes for each, so that a shape in an instance nested in an instance takes after its own, not after the master of the group 64 deep. A shape deleted from an instance leaves out what it holds, and a comment on a group in it follows the blocks of the shapes the group holds, as before the bound. The page's other walks over its shapes (the walk that gives blocks, the count of places that refer outside the file, the index of a master's shapes by ID) still recurse, now to 65 levels at most, as the tree the reader builds is no deeper.
  - A page of groups nested a million elements deep (500,000 groups) is read with no recursion growing with the depth: the bound on the shapes of a page (262,144) is reached first, its shapes past it left out and said as before; reading it allocates 136 MB, against 130 MB for the same elements side by side.
  - Over the corpus, the soak set, the fixtures and the shared corpus's Office and XML files (15,042 dev files, 2,735 held-out), JSON and Markdown against the main branch, 0 files missing: every file the same, its output, messages and exit status (the held-out files by hash); no file of them nests groups 64 deep. Instructions over the 89 dev Visio files, the least of five readings of each file, one worker, the collector off, two runs of each: 747.39 to 747.46 million against 747.11 to 747.88 million on the main branch, within the machine's noise; 0.4 percent fewer allocations (137,871 to 137,882 against 138,441 to 138,447: a group's list of shapes is no longer copied when it is read).
  - `TestVisioDeepGroups` (text and comments of every level, 70 and 600 deep), `TestVisioDeepGroupsPlaced` (where the shapes past the bound are), `TestVisioDeepMasterGroups` (instances of a master at each level, groups of no master among them, and a master whose own shapes nest 70 and 600 deep) and `TestVisioDeepGroupsHostile` (skipped under the race detector, as `TestDeepPartsHostile` is) fail on the main branch; the former `TestVisioDeepGroups`, which held that the text past the bound was left out, is replaced. `FuzzVsdx` has a seed nested past the bound on the page and in the master.

- **A spreadsheet cell's text keeps the white space at its ends, where the file says it is the cell's (D21, Andrew's decisions of 2026-12-11)** (README, "Excel workbooks"). Every text cell was trimmed: `  au bord  ` gave `"au bord"`, and a cell of white space alone was no cell, though Excel counts it as not blank. Now:
  - In an `.xlsx` (and `.xlsm`, `.xltx`, `.xltm`), the white space at the ends of a text element (`t`) is the cell's where `xml:space="preserve"` is in force there: on the `t`, or inherited from its run, its string (`si`, `is`), the cell, the row, `sheetData`, the worksheet's root or the shared strings' root; `xml:space="default"` ends it. Elsewhere it is dropped, as this library's Word reader drops a `w:t`'s (XML lets a reader drop white space not marked to be kept). Each `t` of a string of runs is taken so: `<r><t>two </t></r><r><t>runs</t></r>` with no attribute gives `"tworuns"`.
  - An `.xlsb`'s strings, which carry no such mark, and SpreadsheetML 2003's `Data` are kept as written, as is a formula's text result (`v`).
  - A cell of white space alone is a cell, and its white space is its text.
  - What a number format adds at the ends of the text (the accounting formats' `_(@_)`) is not written, with go-fast-core's new `numfmt.Format.TextKept`; the cell's own white space is kept through any format.
  - An error's code and a date stored as text (`t="e"`, `t="d"`) are values: white space around them is not kept. Comments, and a drop-down list's messages and values, are blocks or labels: they keep no white space at their ends, as before.
  - `Markdown()` writes the cell as it is: a Markdown table does not show the spaces at a cell's ends, and a line break there is a `<br>` (core's renderer, unchanged).
  - Tests: new `TestExcelCellTextSpace` (the attribute on each element that may carry it, inherited and ended, through the accounting format, a formula's result, white space alone), `TestExcelCellTextKeptAsWritten` (`.xlsb` and SpreadsheetML 2003). `TestExcelCellKinds` now writes `xml:space="preserve"` on its runs that end in a space, and expects `"two runs "` and `"  inline  "`.
  - Over the development corpus (15,042 files), against the main branch, JSON, JSON with `Options.Cells` and Markdown, 0 files missing: 391 files change, the same in each form (170 `.xlsx`, 21 `.xltx`, 4 `.xlsm`, 1 `.xltm`, 2 `.xlsb`, 4 SpreadsheetML 2003; and the charts' workbooks of 108 Word documents, 80 presentations and 1 presentation template, where Office writes a cell of one space). 41,824 cells gain white space at their ends, and 14,344 cells of white space alone are given where they were left out; in 35 files the ranges, number or rows of tables change with them, as a cell of white space alone now belongs to a region. Exit statuses and messages are the same. In Markdown 38,936 lines change, 38,275 of them only by white space. The 2,735 held-out files, by hash: none changes. In the 1,974 development workbooks (1,862 `.xlsx`, 46 `.xltx`, 36 `.xlsm`, 27 `.xlsb`, 3 `.xltm`), 2,813 text elements have white space at an end without `xml:space="preserve"` in force (2,643 of them spaces, 135 line breaks), and 13,708 with it: that white space stays out.
  - Cost: over the same 1,974 workbooks, one worker, the least of three readings, user-space instructions: 73.401 billion against 73.209 billion on the main branch, 0.26% more. Keeping all white space with no rule took 0.26% fewer (the trimming goes); the rule costs the lookup of `xml:space`, made only on an element with attributes, and on an inline string's cell only where it has attributes besides `r`, `t` and `s`. A first version, which looked it up on every inline string's cell, took 0.71% more, and 2.0% more on a generated workbook of 3 million inline strings, which now takes 0.31% more.
  - Needs go-fast-core v0.7.2 (`numfmt.Format.TextKept`).
- **The text of every other part nested deeper than 512 elements is read (D20, after D19).** Sheets, shared strings, comments, drawings, slides, notes, layouts, masters, charts, diagrams, Visio pages, document properties, SpreadsheetML 2003 and Word 2003 XML are read with `xmlscan.Options.DeepNames`, as a Word document's parts are since D19: elements past 512 are given as any other, their end tags counted and not matched to their start tags, and counted in the scanner's `limit.exceeded` ("... elements nested too deep read without their end tags matched to their start tags"). With `FlattenDeep` their tags were passed over, and the text was lost wherever the reader takes it only from a tag of its own: a run of a shared or inline string or of a comment nested in runs, a shape in groups past 512 in a drawing, slide, notes page, layout or master, a run in alternate content in a paragraph, a chart's title, a diagram's point, and Word 2003 XML in smart tags, tables, links or revisions. SpreadsheetML 2003 read its text before, as part of the cell's value; only the count's words change.
  - The PowerPoint reader reads groups and alternate content that start deeper than 512 elements without recursion, and says so in `limit.exceeded` at severity `error` on the part, with their count ("groups and alternate content nested deeper than 512 elements were read without recursion: the shapes in them placed as the group around them places its own, without the transforms of the groups in them; the actions of those groups given before their shapes, at no place; of alternate content every choice read and none of its fallbacks (1491 elements)"). A hidden group hides what it holds there too.
  - Word 2003 XML is translated without recursion (`internal/wordml`), however deep it nests; the names of the elements it has open are kept as one name and a count for a run of one name. The index of a file of one XML (`internal/xmlindex`) keeps the names of the elements open in what it passes over the same way: a Word 2003 file of smart tags nested a million deep allocated 94 MB to be read, and now 5 MB. Elements whose names alternate still take some bytes each.
  - Visio reads shapes in groups to 64 deep, as before ("shapes in groups nested more than 64 deep were not read"), a bound the reader reaches before the scanner's. (They are now read: the entry above.)
  - A part nested a million deep (half a million, or a third, for levels of two or three elements), in each of 19 ways of nesting, is read with its text: the test holds what reading it allocates to 16 MB, or to what reading the same elements side by side allocates with an eighth to spare, and a file of one XML to 16 bytes for each of its bytes. Every case fails on the main branch.
  - Over the corpus, the soak set, the fixtures and the shared corpus's Office and XML files (15,042 dev files, 2,735 held-out), JSON and Markdown against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash). Instructions, the least of five readings of each file, one worker, the collector off, two runs of each: over the 6,701 dev Office files 102.369 to 102.375 billion against 102.367 to 102.381 billion on the main branch, and over the 8,341 dev XML files 0.702 to 0.704 billion against 0.704 to 0.706 billion (the 42 of them read as Office files 0.3652 billion against 0.3650 to 0.3651 billion), within the machine's noise.
  - `TestDeepParts` (19 ways, 30 and 600 levels) and `TestDeepPartsHostile`; `TestDeepNesting` and `TestPowerPointDeeplyNestedGroups` now hold the text past the bound. `FuzzXlsx`, `FuzzPptx`, `FuzzWordML`, `internal/chart`'s `FuzzChart` and `internal/diagram`'s `FuzzDiagram` have seeds nested past the bounds.

- Tests only: **a corpus score for Word tables, `TestWordTableCorpus`**, against python-docx. python-docx's `row.cells` repeats a merged cell in every grid position it covers, so the new adapter `python-docx-tables` (`testdata/gen/tools.py`) reads the grid from python-docx's own model of the XML (each cell's grid column and span, a vertical merge down to its last row) and gives each merged region once, with the text of its first cell and of those merged into it. Scored: each table python-docx lists (those directly in the body), matched with this library's at the same `w:tbl`; its shape; its merged regions; and the text of each cell python-docx reads in full as Word shows it, white space collapsed. Cells holding what python-docx leaves out (list labels, fields, content controls, nested tables, tracked changes, symbols and the like) and tables it does not see whole or cannot lay out are counted, not scored; `bench/README.md` lists exactly what is. Dev (the corpus, 175 Word files): 128 of 128 tables the same shape, 266 of 266 merged regions, 5,878 of 5,878 cells; the floors (0.99 for tables and merges, 0.999 for cells) let one table, two regions and two to five cells differ. Held out (the 1,411 Word files of the Common Crawl sample in `.testdata/bench/ooxml`, designated held out for this score, scored and never inspected, no floor): 3,089 of 3,090 tables the same shape, 12,613 of 12,613 merged regions, 172,415 of 172,421 cells (0.99997). `TestWordTableScore` shows on the tables fixture that a changed cell and a changed merge are counted. The library is unchanged.

- **The text of a Word document nested deeper than 512 elements is read (D19); pins go-fast-core v0.7.1.** The body, headers, footers, notes, comments and glossary are read with go-fast-core's new `xmlscan.Options.DeepNames`, where elements past 512 are given as any other, their end tags counted and not matched to their start tags. With `FlattenDeep`, as before, their tags were passed over and their text was lost wherever the reader takes text only from a tag of its own: Apache POI's `deep-table-cell.docx` (5,000 tables, each in a cell of the one before, nested 15,005 deep) gave 507 of its 15,000 words, and now gives them all. The scanner's count in `limit.exceeded` now reads "57965 elements nested too deep read without their end tags matched to their start tags" (it read "... read as part of their ancestor"). Every other part (sheets, slides, diagrams, charts, Word 2003 XML) was left as it was, for D20 (above).
  - What the Word reader nests it reads without recursion past a bound, in memory that does not grow with the depth, and says so in `limit.exceeded` at severity `error` on the body, with its count: tables and text boxes inside one another past 64 ("tables nested more than 64 deep in tables and text boxes were not read as tables: each paragraph in them was read as a line of the cell around them, or in a text box as a paragraph of its own (4936 tables)" for `deep-table-cell.docx`; text boxes: "... were read as plain text, a paragraph for each of theirs, without their formatting, field codes, links, notes, pictures or what they declare hidden"), rubies past 64 (the text of their runs, each guide before its base), alternate content past 64 (every choice it holds, none of its fallbacks) and the elements of an equation inside 512 or more of its elements (the text of their runs, without their structure). Paragraphs in tables past the bound are read by the paragraph reader, so deleted text and field codes (`w:delText`, `w:instrText`) stay apart from the text, as anywhere in the body, and a row deleted with tracked changes is left out of the cell and counted with the deletions; in text boxes past the bound, deleted text and field codes are left out, the deletions counted.
  - A part nested a million deep, in each of ten shapes (tables, text boxes, rubies, content controls, alternate content, hyperlinks, an equation, drawing groups, hidden VML groups, tables in text boxes), is read allocating at most 3 MB; the test holds it to 16 MB.
  - Over the corpus, the soak set, the fixtures and the shared corpus's Office files (6,743 dev files, 12 held-out), JSON and Markdown against the main branch, 0 files missing: every file byte for byte the same, exit statuses too, but `deep-table-cell.docx` (the held-out files by hash). Instructions, the least of five readings of each file, one thread, the collector off: 0.09% more over the 3,356 Word files (20.078 to 20.080 billion against 20.060 to 20.063 billion), 0.14% over the 3,386 others (82.377 to 82.379 billion against 82.260 to 82.263 billion), in two runs of each set, all of it go-fast-core v0.7.1's (its CHANGELOG says where).
  - `TestWordDeepTables`, `TestWordDeepTextBoxes`, `TestWordDeepRubies`, `TestWordDeepEquation`, `TestWordDeepHostile` and `internal/omml`'s `TestLinearDeep` (each fails on the main branch); new `FuzzLinearDeep` (in CI and the nightly list), and `FuzzDocx` seeds nested past the bounds. `TestWordCorpus` skips files the bounds cut, but for `deep-table-cell.docx`, which it now scores (at least 15,000 words); `TestWordDamageAndLimits` holds the text past the bound.

- **A PowerPoint layout or master no slide uses is read only when asked, by go-fast-core v0.7.0's `Options.UnusedMasters` (flag `-unused-masters`), and is then in the stored part by the stored kind `master` (A15 and A16, Andrew's decisions of 2026-12-11); pins go-fast-core v0.7.0.** Without the option, the default, nothing changes: a layout or master no slide uses is not read, and nothing of it is given or counted, the actions of its shapes neither; the output is the main branch's, byte for byte, and reading it costs what it did. go-fast-msbin and go-fast-odf read a `.ppt`'s masters and an `.odp`'s master pages under the same option, so that the three give the same. With the option, every master the presentation lists and every layout each master lists that no slide uses is read when the file is opened: its own text, pictures and tables are given in the stored part as a slide that used it would be given them, a master's before its layouts', each block with `stored=master`, its name in `name` (`p:cSld name`, or for a master that names none its theme's name, `a:theme name`, which PowerPoint shows), its box and the place of its shape's element in the part; what the actions of its shapes do with them, as `macro`, and its placeholders' with the others'. Each counts once in `input.active_content` and the other warnings; damage in such a part is said as in any other. Its placeholders and their prompt text are not given; a slide-number field in its own text shows what the file writes ("‹#›"). A stored part of pictures alone says `part.image_only`, as a slide of pictures does (it said nothing; only such a master's pictures make one). The code of a VBA project is in the stored part with the option or without it, as before. New flag `-unused-masters` in `gofastooxml`, from go-fast-core's `AddUnusedMastersFlag`. `TestPowerPointUnusedLayoutsAndMasters` (fails on the main branch), `TestPowerPointUnusedLayoutsAndMastersOff` (without the option, a presentation whose master lists a layout no slide uses, and that lists a master no slide follows, gives what the slide alone gives; it replaces `TestPowerPointUnusedLayoutActions`), `TestOptions` (the flag), `TestFinishSaysWhatThePartHolds`.
  - Over the corpus and the shared corpus's Visio files (814 dev, 12 held-out), JSON, against the main branch, 0 files missing: without the option, every file byte for byte the same, exit statuses and messages too (the held-out files by hash). With `-unused-masters`: 13 dev presentations change, no held-out file; no slide changes. They gain 80 stored `master` blocks (26 pictures, 54 texts), 4 of them in a stored part they did not have; 4 stored parts hold pictures alone (`part.image_only`); one damaged file now says its unused master could not be read to its end. JSON +0.008% over all 826. Instructions over the 116 dev presentations, the whole command, the collector off, one thread, each file the least of five runs: without the option 0.02% more than the main branch (2.1825 to 2.1829 billion, the go-fast-core pin with it), within the machine's noise; **with it 27% more** (2.78 billion), reading the parts no slide reads, most of it decompressing and scanning them.
- **go-fast-core v0.7.0 (from v0.6.6), pinned with the entry above: reading allocates a little less, and the output is unchanged.** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes again, not 256: an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, so from 256 bytes every array of a `[]Block` grown by append from 3 blocks up took the next size class (go-fast-core: 10 to 20 percent more bytes for such arrays). This library does not name the two fields; the JSON and schema 0.4 are unchanged. Measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3; a round of 3 alone varied by up to a few percent from one run to the next), in MB of 10^6 bytes: over the corpus (788 files) and the shared corpus's 26 development Office files, 915.19 MB allocated where it was 917.27 (0.2% less; 392 files less, 25 more), and 4 allocations more. Over the corpus (788 files) and the shared corpus's Office files (26 development, 12 held out), JSON with default options, against the main branch before this pin: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **Pins go-fast-core v0.6.6 (from v0.6.5): reading allocates a little less, and the output is unchanged.** v0.6.6 declares the fields of `Block`, `Span` and `Part` in the order that leaves the least padding: a `Block` takes 256 bytes where it took 264, a `Span` 56 where it took 64, and a `Part` 112 where it took 120; go-fast-core measured 0.19 percent fewer bytes allocated over the corpus (788 files). core's `AppendJSON` and `JSONWriter`, which the command writes with, write the keys in the order of the schema as before; `encoding/json` on a document now gives the same keys and values in another order. The command's tests that compare the JSON written a part at a time with the whole document's (`TestStreamedJSONIsTheSame`, `TestCommandJSONIsTheSame`) now write the whole document with `AppendJSON`, not `encoding/json`. In `TestAllocationBudgets`, measured with the collector held off, one more slide costs 7,568 bytes in each of 20 runs (77 allocations), where it cost 7,600, and its budget is lowered from 7,650 to 7,600 (Andrew's decision, 2026-12-11), 0.4 percent over it; one more paragraph costs 763 bytes, where it cost 780 (its comment said 1,290). v0.6.6 also adds the stored kind `master`, which this library gives with `Options.UnusedMasters` (the entry above). Over the corpus (788 files) and the shared corpus's Visio files (26 development, 12 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **What a PowerPoint master or layout puts on a slide follows go-fast-core's rule for a master's content, the same in `.pptx`, `.ppt` and `.odp` (A15, Andrew's decisions of 2026-12-11).**
  - Each block from a layout or master records its place there as well as its box on the slide: `Loc.Path` names the layout's or master's part, `Loc.Offset` and `Loc.Length` the bytes of its shape's element (`p:sp`, `p:pic`, `p:graphicFrame`). It had only its box.
  - A slide that switches off what its layout and master put on it (`showMasterSp="0"`), or whose layout switches off its master's, is given it all the same, with the reason `hidden`, as the file declares; it was left out. Text the layout repeats from its master in the same place is then given twice, the copy shown and the one hidden.
  - A slide-number field in the text a layout or master has of its own shows the number of each slide, as in the notes master's text, and one in the handout master's, given with the first slide, the first slide's number, as go-fast-msbin fills a `.ppt` file's; they gave the "‹#›" the file saves there.
  - The actions of a layout's or master's shapes are given on every slide that shows those shapes, after their text, those of the notes master after its text on every notes page and those of the handout master with its text, after the first slide, each at its place in the part and counted once, as before. They were in the stored part (an Unreleased entry below). The actions of a layout's or master's placeholder, which no slide shows, stay in the stored part.
  - Each copy of what a master puts on a slide has spans and table regions of its own, so that marking one hidden writes nothing the others share.
  - `TestPowerPointMasterSlideNumber`, `TestPowerPointMasterBlocksPlace`, `TestPowerPointMasterSpansOnHiddenSlides`, `TestPowerPointPlaceholderActionOnTheMaster` (each fails on the main branch); `TestPowerPointFurniture`, `TestPowerPointActionsOnLayoutsAndMasters`, `TestPowerPointPaperMasterActions` and `TestPowerPointNotesMasterSlideNumber` now hold the new behaviour.
- **A Word document's places, and those of the stored actions of a presentation, name each member as the archive writes it**, with its own capitals, so that a reader can open it by that name: `Part.Path` and a block's `Loc.Path` (a footnote's, a header's, a comment's), and a part a Flat OPC file holds in base64. They were in lower case, as parts are matched (`opc.Package.Written`; a chart's data and a picture's origin already used it). `TestWordPlacesNameMembersAsWritten` (fails on the main branch).
- Over the corpus (788 files) and the shared corpus's Office files (26 dev, 12 held-out), JSON with default options, against the main branch: 23 of the 814 dev files change, all presentations, and none of the 12 held-out files. In all 23, the blocks from layouts and masters gain their place; in 5, 21 slide numbers are filled where "‹#›" was (one of them a handout master's); in 4, 11 blocks are added with the reason `hidden`, from masters whose layouts switch them off. No dev file has an action on a layout or master, or a Word member named with capitals. The JSON is 0.014% larger over all of them. Instructions over the 116 dev presentations, one worker, the whole command, three runs each: 0.1% to 0.2% more.
- **Pins go-fast-core v0.6.5: reading `large.pptx` no longer allocates 2 MB more in some runs, and `TestLargeFileBudgets` no longer fails at random.** core's decompressor put back in its pool a buffer too small for the part it read; the pool gave that buffer out again first, so every larger part after it had a buffer made for it (about 3,000 buffers and 2 MB more for `large.pptx`), and the pool kept those too until a collection. v0.6.5 drops such a buffer. `TestLargeFileBudgets`, 200 runs each at the default `GOGC` on the same day: on v0.6.4, `large.pptx` took 211,592 to 214,653 allocations and 23 to 25 MB, over its ceiling of 24 MB in 38 runs; on v0.6.5, 211,592 to 211,614 allocations and 23 MB in every run, 0 over (and in 20 runs after the other budget tests). The comment above its entry blamed pools emptied by a collection in the middle of the reading; it now names the stuck buffer. Over the corpus, the soak set and the shared corpus's Office and XML files (16,008 dev files, 2,735 held-out), JSON with default options, against the main branch: the output and every message are the same, byte for byte, for all of them.
- Tests only: `TestAllocationBudgets` measures what reading allocates with the collector held off (`debug.SetGCPercent(-1)`, and no memory limit, for the measured readings only, set back after), so the figures no longer depend on `GOGC` or `GOMEMLIMIT`. At `GOGC=25` and `50`, one more slide cost 7,802 to 8,014 bytes and the test failed in every run (budget 7,650), where it cost 7,599 to 7,603 at 100, 200 and off: a collection empties the runtime's pools, go-fast-core's xmlscan keeps its windows (4 to 64 KiB) in pools, and the 400-slide document, read through about twice as many collections as the 200-slide one, had more of them made again, a cost of each collection that the difference between the two sizes charged to each slide. Now, in 20 runs at each of `GOGC=25`, `50`, `100`, `200` and off: one more slide costs 7,600 bytes in every run (77.04 to 77.05 allocations), one more paragraph 780 bytes (1.002 allocations), one more cell 65 bytes (0.000). No budget changes; `TestLargeFileBudgets` is measured as before. Held off, the collector lets the heap grow to at most 28 MB during a measurement.
- **A `Block` is 16 bytes larger with go-fast-core v0.6.5**, whose `Location` gains `PageLabel` (a string; `Block` is 264 bytes where it was 248); this library does not fill it. One more slide costs 7,600 bytes where it cost 7,472 (on v0.6.4 with only v0.6.5's fix of the decompressor's pool), at the default `GOGC`, with 77 allocations as before: a slide copies about 8 blocks. `TestAllocationBudgets`' budget of bytes for one more slide is raised from 7,500 to 7,650 for it (Andrew's decision, 2026-12-10).


- **A part with a document type declaration that declares anything is read, not lost; a file that is one XML file with one is read, not refused.** Pins go-fast-core v0.6.4. go-fast-core's XML scanner, without `Markup`, stopped at a document type declaration with an internal subset, or one out of place (`xmlscan.ErrDTD`), and the part was lost from there: a Word body, a sheet, a slide or a Visio page said `part.failed` "… cut off: xmlscan: a document type declaration with an internal subset, or out of place, is not accepted", a part the others hang on was named in `input.stream_damaged` and nothing of it was used (the styles; the workbook, whose sheets were then not found), and a Flat OPC, SpreadsheetML 2003 or WordprocessingML 2003 file with one before its root element was refused as unsupported ("XML with a document type declaration"). Now every part is read without `Markup` as before, and only where the scanner stops at the first declaration, before the root element, with an internal subset (still `ErrDTD` in v0.6.4), is the part read again from its start with `Markup`, where the declaration, and the comments and processing instructions, are tokens that the readers pass over (`opc.Package.Again`); a declaration out of place, inside the root element or after another, is passed over where it is by the scanner itself (go-fast-core v0.6.4), counted as one out of place, and the part read on. Nothing it declares is read: no entity is expanded but the five of XML, and nothing is fetched; a reference to an entity it declares is kept as written and counted as one to an entity not declared. The document says so with `input.repaired` (severity warning), in core's words (`xmlscan.InternalSubsetMessage`): "1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared", each part's declarations counted once however often it is read (`opc.Counts.Doctypes`: the scanner's `Stats.InternalSubsets` for those out of place, the Doctype tokens of a part read again; in a WordprocessingML 2003 document, of what was translated, `wordml.Result.Doctypes`), with those core's package counts in the parts it reads itself (`Package.SetDoctypesFunc`). The bytes the reading that stopped took from the decompression budget are given back (core's `opc.Charged` and `Package.Refund`), so the part is charged once. The index of a file that is one XML file passes over a declaration, its literals and its internal subset with the comments and processing instructions in it, wherever it is, and counts it; the check of what such a file is reads past one (`xmlroot.Detect`). The Word reader takes the place of a block from before the comments and processing instructions that come before it, as a reading without `Markup` does. `TestDoctypeInWordBody`, `TestDoctypeInSheet`, `TestDoctypeInSlide`, `TestDoctypeCountedOncePerPart`, `TestDoctypeLessThanInLiteral`, `TestDoctypeInOneXMLFile`, `TestDoctypeReadAgainWithinBudget` and `TestDoctypeOutOfPlace` (each fails on the main branch); `TestDoctypePassedOver` (the index); `TestSpreadsheetMLDoctype`, `TestDamageAndRefusals` and `TestFlatDamage` now hold that such a file is read, `TestExtractSurvivesDamagedProperties` that the reference to an entity declared out of place in the document properties is kept as written (`&b;`: the properties stopped at the declaration), and `TestAgain` and `TestDetectPastDoctype` hold the package's reading again and the check of what a file is. `TestMarkupReadsTheSame` holds that the readers pass over the tokens a reading with `Markup` gives: each fixture, each file of the fuzz corpora put in a package as its main part or sheet, and each fixture with a comment and a processing instruction between every two tags, reads the same, JSON byte for byte, with every part read with `Markup` (`opc.MarkupAlways`, for tests) and without; so do the 16,011 dev files of the corpus check below (the corpus, the soak set and the shared corpus's Office and XML files), the 7,686 of the corpus and the soak set with a comment and a processing instruction put between every two tags, and the 2,735 held-out files, and the ten fuzz targets, each run for a minute with the two readings compared (from 31,000 to 930,000 inputs each). Instructions of one reading, one worker, least of five, against the main branch: `large.docx` 0.12% more, `large.xlsx` 0.11% fewer, `large.pptx` 0.05% fewer. Over the corpus, the soak set and the shared corpus's Office and XML files (16,011 dev files, 2,735 held-out), JSON with default options, against the main branch: 44 dev files change by this entry. 6 are Office files with a declaration that declares entities: `ExternalEntityInText.docx` (Apache POI), whose body was lost (`part.failed`), now gives its paragraph with `&testent;` kept as written; `54764-2.xlsx`, refused (the table of content types has one, which go-fast-core's package now reads), is read; `54764.xlsx` gains its properties and three tables; the two XML bomb files of Apache POI (`poc-xmlbomb.xlsx`, `poc-xmlbomb-empty.xlsx`) and `sec937c.xlsx` (PhpSpreadsheet) each gain the table of their shared strings, the references to the entities they declare kept as written (50,000 in each XML bomb file) and counted in `input.repaired`, where the shared strings were said to be damaged. The other 38 are XML files of other kinds with a declaration (US patents, S1000D modules), refused as before, now with their root named ("XML whose root is us-patent-grant") where it said "XML with a document type declaration"; so are the 12 held-out files that change.
- **A relationships part that breaks off is never passed over in silence.** Where a part's relationships could not be read to their end, the relationships read before the damage were used and the error dropped, with nothing said, for: a chart's relationships and those of the shapes drawn on it (in all three formats), a SmartArt diagram's data model, the pictures placed in cells, a sheet's relationships read for the tables a pivot cache may be drawn from (in `.xlsx` and `.xlsb`), a pivot cache's definition read for its records (`.xlsx` and `.xlsb`), a Word document's main part read for its stored part, and the package's own relationships (`_rels/.rels`), read for the main part and the properties. Each now keeps what was read and names the part in `input.stream_damaged`, once ("… could not be read to their end"); the package's own relationships with "the package's relationships (_rels/.rels) could not be read to their end; the relationships read before the damage are used". Where the decompression budget ran out in them, it is `limit.exceeded`, as elsewhere: a pivot cache's relationships cut by the budget were said to be damaged. `TestDamagedRelsOfChart`, `TestDamagedRelsOfChartShapes`, `TestDamagedRelsOfDiagram`, `TestDamagedRelsOfPicturesInCells`, `TestDamagedRelsOfSheetForTables`, `TestDamagedRelsOfWordStoredPart`, `TestDamagedRootRels`, `TestBinaryTablesDamagedRels` (each fails on the main branch). Over the same files, 2 dev files change by this entry, both made by a fuzzer (Apache POI's `clusterfuzz-testcase-minimized-POIXSLFFuzzer-5611274456596480.pptx` and `clusterfuzz-testcase-minimized-POIXSSFFuzzer-5265527465181184.xlsx`): each gains the warning of its package's relationships; none of the held-out files changes.
- `bench/soak.json` is recorded again, with the two entries above: 6,653 files read (one more, `54764-2.xlsx`), 50 refused, 2 of them as a damaged package (it was 3); `input.repaired` on 62 documents (57), `input.stream_damaged` on 38 (41), `part.failed` on 46 (47).
- **A tag longer than 16 MiB no longer loses the rest of the part.** Pins go-fast-core v0.6.3, whose XML scanner cuts a tag, processing instruction, document type declaration or reference longer than its token limit (16 MiB) there, counts it (`xmlscan.Stats` `TagsCut`, `PIsCut`, `DoctypesCut`, `RefsCut`) and reads on; v0.6.2 ended the part with `ErrTokenTooLarge`. A part with a tag that long (an attribute value of 20 MiB) was read only up to it, and everything from that tag on was lost; a Word body, sheet, slide or Visio page said so with `limit.exceeded` "the document body is cut off: xmlscan: a tag is larger than the token limit" (or the sheet, the slide, the page). The tag now keeps its element's name and the attributes that fit, the element, what it holds and the rest of the part are read, and the cut is counted in the document's one warning of what the scanners' bounds cut: "bounds of the XML scanner reached: 1 tag longer than the token limit cut" (`limit.exceeded`, severity error). The cases of `ErrTokenTooLarge` in the Word, Excel, PowerPoint and Visio readers are gone, as it is no longer returned. The counts of what the scanners' bounds cut are gathered with core's `Stats.AddCuts` and `Stats.MostCuts`, no longer copied one by one, so that every count is carried, the four new ones and `DoctypesCut` (which was not), and any a later core adds. `TestTagLongerThanTheTokenLimit` (a .docx, a .xlsx and a .pptx with an attribute value of 20 MiB, deflated as it is written; it fails on the main branch), `TestReplacedCarriesEveryCut`. Over the corpus and the soak set (7,686 files) and the shared corpus's Visio files (26 dev, 12 held-out), JSON with default options, against the main branch on go-fast-core v0.6.2: no file changes, the JSON byte for byte the same and the same outcome, over all 7,712 dev files and the 12 held-out; none has a construct that long.
- Pins go-fast-core v0.6.2, which the entries below use. Over the 7,712 dev files of the corpus check below, the main branch reads the same with v0.6.1 and with v0.6.2: the same JSON, byte for byte, and the same outcome.
- **XML that breaks a rule of XML is reported** (with go-fast-core v0.6.2's `xmlscan.Stats.Malformed`). Where a part's XML breaks a rule of XML 1.0 that the scanner reads past (an attribute value holding `<`, a `&` that starts no reference, a comment holding `--`, text after the root element, and the others core's README lists), what is written is read as before, and the document now says so with `input.repaired` at severity `warning`, once, the places of all the parts read summed (a part read twice counted once), in core's words: `2 places break the rules of XML, read as written: 1 attribute value holding "<", 1 comment holding "--"`. Before, nothing said so. What the end of a part cuts short, as where `MaxDecodedBytes` cuts it, is not counted, so the count does not depend on where a limit cut a part or on the number of workers. Word 2003 XML documents count what was translated as one part. Counted too: the table of content types and the relationships parts, which go-fast-core's package reads itself (its `Package.SetMalformedFunc`), each part once however many times the file is opened; and, of a file that is one XML file (Flat OPC, SpreadsheetML 2003, WordprocessingML 2003), what the index of its elements reads itself and nothing else reads: the prolog, the tags of the elements it goes into and what is between them, what follows the root element, and the XML declaration as written in a file converted to UTF-8 (`xmlindex.Index.Scan`, xmlscan with `Recover`, the parts left out). Where that index reads markup that is not well formed leniently (an end tag that does not match the element open, or that closes nothing), the same warning says how many places, before the count of the rules broken: `1 place where the markup around the parts is not well formed read leniently (for example, an end tag that does not match the element open); ...`. Where it cannot read on, the warning of the file's damage stays as it was, and the end of the file there is not counted again. `TestMalformedXMLIsSaid`, `TestMalformedXMLIsSaidWordML`, `TestMalformedXMLIsSaidPackage`, `TestMalformedXMLIsSaidIndex`, `TestScan`, `TestScanDamage`, `TestScanConverted`.
- Over the corpus and the soak set (7,686 files) and the shared corpus's Visio files (26 dev, 12 held-out), JSON with default options, against the main branch built on go-fast-core v0.6.2: 30 of the 7,712 dev files change, each only in `input.repaired`, now at severity `warning`, and none of the 12 held-out files. 12 gain the warning, and 18 that had it for a damaged archive or markup read leniently have the rules broken joined to it: 951 places in all, 1 to 690 in a file, most of them in files made by fuzzers or damaged on purpose (689 references to entities that are not declared, in one file).
- `bench/soak.json` is recorded again, with the entries of active content below: 57 documents with `input.repaired` (45), by the entry above; nothing else it counts changes.
- **What active content runs or does is given as text, and what cannot be is counted in `input.unread_content`**, following go-fast-core's rule (active content is info because what it runs is read as text):
  - An action that starts a program, opens a file or runs a macro (`ppaction://program`, `macro`, `hlinkfile`, `hlinkpres`) is read as text, as go-fast-pdf reads a Launch action's: a `code` block, `stored=macro`, with no language, a line each in go-fast-msbin's words ("Action run macro: Main", "Action start program: C:/tools/run.exe", "Action open file: …", for another presentation too, with " (slide 3)" where the action names a slide, "Action OLE verb: 0"), after the blocks of the shape, group, table, text or SmartArt diagram that carries it, at its place. It was counted only; `input.active_content` now says "(read as text into the stored part)" of actions.
  - An action that names nothing of what it runs as text (a macro with no name, a program or file with no relationship, an object verb left empty) gives no block; it is counted, as go-fast-msbin counts it, as an "action that starts a program, opens a file or runs a macro named by other than text" in `input.active_content` and as an "action whose target is not text" in `input.unread_content`.
  - The actions of the layouts and masters the slides use, the notes master (where a slide has notes) and the handout master were read once into the stored part, at the place of their elements in the master's or layout's part; those of layouts and masters were repeated on every slide that shows them. Now (the first entry above) they are given with their text again, at that place too, and only those of placeholders, which no slide shows, are in the stored part. Each counts once, whichever slides are asked for: each slide's relationships and the layout and master it uses are read when the file opens and kept for its slide, so a whole presentation reads nothing more than before (2% fewer instructions over the corpus's 1,280 presentations, one worker, in the library), and reading only the first slide of each 3% more. A layout no slide uses was not read (but see the next entry).
  - The actions of the text of a SmartArt diagram, in all three formats, are counted and read as the other actions are; they were not counted.
  - An object's verb (`ppaction://ole`), which asks the program of an embedded object to open or run it, is such an action; it was not counted.
  - The actions of a shape, picture or text in a drawing on a sheet, and of a Word drawing (`a:hlinkClick` or `a:hlinkHover` of `wp:docPr` or of a shape's or picture's properties), are counted in `input.active_content` and read the same way; they were not counted.
  - A Word form field's macros (`w:entryMacro`, `w:exitMacro`) are named on its field's note (`entry_macro`, `exit_macro`, as go-fast-rtf and go-fast-msbin name them), and the field is counted once in `input.active_content` as a field that runs a macro (go-fast-odf's words), however many it names; one whose field has no code, and no note, is counted in `input.unread_content` too ("field that runs a macro (what it runs)", go-fast-rtf's words).
  - A WordprocessingML 2003 document's VBA project (`w:docSuppData/w:binData` `editdata.mso`, an ActiveMime container) is read as a `.docm`'s: its modules' code into the stored part. It was not read or counted. One that cannot be read is counted in `input.active_content` and `input.unread_content` ("VBA project (macros) not read").
  - A VBA module whose source text is empty (removed, so that only its compiled code runs, or none at all) is counted in `input.unread_content` ("VBA module with no source text (its compiled code not read)"), in `.docm`, `.xlsm`, `.xlsb`, `.pptm`, `.vsdm` and WordprocessingML 2003 files alike; it was left out with nothing said. The project is still active content.
  - In a Word document, a block of what an action does is never joined to a code paragraph before it, or to another action's.
  `TestVBAModuleWithNoSource`, `TestPowerPointActionsReadAsText`, `TestPowerPointPaperMasterActions`, `TestPowerPointUnusedLayoutActions`, `TestSmartArtActions`, `TestWordFormFieldMacros`, `TestWordDrawingActions`, `TestExcelShapeActions`, `TestWordMLVBAProject`; three PowerPoint tests now hold the blocks, and every test of the actions' message its new wording. Over the 7,686 files of the corpus, 9 change, all by these entries: 22 blocks of actions read as text, on 6 presentations; 9 object verbs left empty on 1 presentation, counted as actions named by other than text and in `input.unread_content`; 4 form field notes on 2 Word files that gain their macros; the `input.active_content` message of all 9 (actions now read as text, object verbs on 3 presentations, fields that run a macro on the 2 Word files, once each); and with a new block one slide is no longer `part.no_text`. No file of the corpus has actions on a master or layout, and none changes with them. `TestPowerPointActionsOnLayoutsAndMasters` holds the blocks of a master's and a layout's actions in the stored part.
- **The soak test's claims are measured again** (bench/README.md), on 2026-12-09 at the main branch after v0.14.0: the run under the race detector took 4 minutes 41 seconds (it said three minutes), its heap reaching 1,050 MB; the 48 archives whose directory cannot be read, 42 of them read by their members' headers, are now recorded in `soak.json` (`archives_read_by_member_headers`).
- **Two corpus tests hold less memory, and `TestCorpus` no longer times the race detector** (tests only; apart from that timing under the race detector they check the same, with the same counts and messages). `TestFlatOPCReadsAsItsPackage` still compares four files at once, but holds one document of each at a time: the package's is written to JSON and its places kept aside before the Flat OPC form is written and read; the Flat OPC bytes are let go once the places are compared, before the document is checked; and "at byte N" is written into a JSON only where it gives a byte offset (the replacement copied every JSON, one of them over 250 MB). The tests' Flat OPC writer writes into one array of the final length, where a growing buffer held up to three times that (a 12 MB workbook of the corpus is over 300 MB as Flat OPC); its output is byte for byte the same over the 7,699 files under `testdata/fixtures` and `testdata/corpus`, 6,566 of which it writes as Flat OPC. `TestCorpus` checks each file's outcome as it is read, where it held every document until all were read; under the race detector it no longer fails a file that takes over 10 seconds, since the time then measures the detector, which makes reading 2 to 20 times as slow (a file that hangs is still caught by go test's `-timeout`). Over the corpus, `GOMAXPROCS=4`, the test process's peak resident memory: `TestFlatOPCReadsAsItsPackage` 2,403 to 2,786 MiB, now 2,121 to 2,199 MiB, and under the race detector 7,813 and 8,058 MiB, now 6,199 and 6,554 MiB; `TestCorpus` 586 to 657 MiB, now 531 to 541 MiB, and under the race detector 1,889 and 1,896 MiB, now 1,487 and 1,521 MiB (it failed there: the slowest file took 10.2 seconds). Neither is slower: 16.8 to 17.1 seconds, now 16.3 to 16.6 (234 seconds under the race detector, now 228); 1.8 to 1.9 seconds, now 1.3 to 1.4.
- The links at the end of this file name every release by its tag under github.com/go-fast-docs, and `[Unreleased]` compares the latest release with the main branch; the two Unreleased headings are one.
- **A Word `MACROBUTTON` field, and a `HYPERLINK` field whose address is `javascript:` or `vbscript:`, are active content.** The first runs a macro when clicked, the second a script when followed; neither was counted. Both are now counted in `input.active_content` (info) with go-fast-core's `fieldcode` (`Macro`, `ScriptLink`), in fields written in pieces or in one, as go-fast-msbin and go-fast-rtf count them: as a "field that runs a macro" (go-fast-odf's kind for a `text:execute-macro` field) and an "address that runs a script (javascript:, vbscript:)" (go-fast-html's kind for such a link): "1 field that runs a macro, 1 address that runs a script (javascript:, vbscript:); none of it is run". Their codes were already the fields' notes. A `w:hyperlink` element to such an address is counted too (below). `TestWordMacroButton`, `TestWordScriptLink`.
- **A link to an address that runs a script is active content in every format**: a Word `w:hyperlink`, a PowerPoint link of a shape or of text, an Excel cell's or drawing shape's hyperlink, each once for its relationship, and a Visio shape's link, each row of its `Hyperlink` section, whose address is `javascript:` or `vbscript:` (go-fast-core's `fieldcode.ScriptAddress`), is counted in `input.active_content` as the `HYPERLINK` field to one is, an "address that runs a script (javascript:, vbscript:)"; only the field was counted. Whatever the options. `TestWordScriptHyperlinkPrintAndActiveX`, `TestPowerPointScriptLinkAndActiveX`, `TestExcelScriptLinkAndActiveX`, `TestVisioScriptLink`.
- **An ActiveX control is active content**, an "ActiveX control" in `input.active_content`, once for each part of a `word/activeX`, `ppt/activeX` or `xl/activeX` folder, as go-fast-rtf counts `\objocx` and go-fast-msbin the object of one; nothing was said. The binary of its state its part names is handed to `Options.Child` as an embedded file, as rtf hands on the control's object; it was left out. A `CONTROL` field, which shows a control, is not counted again. A slide's or a sheet's control is handed on when the document is read a part at a time too (`File.Parts`, then `File.Children`, as the command reads it). `TestWordScriptHyperlinkPrintAndActiveX`, `TestPowerPointScriptLinkAndActiveX`, `TestExcelScriptLinkAndActiveX`, `TestActiveXStateHandedOnAPartAtATime`.
- **A Word `PRINT` field is active content**, a "field that sends code to the printer" in `input.active_content`: it sends its code (printer escape codes, or PostScript with `\p`, which the printer runs) to the printer when the document is printed; nothing was said. Read by go-fast-core's `fieldcode.Print`; its code was already the field's note. Andrew's decision (2026-12-09). `TestWordScriptHyperlinkPrintAndActiveX`.
- **A Word `DATABASE` or `RD` field refers outside the document**, counted in `input.external_reference` with the `INCLUDETEXT` and other such fields, by go-fast-core's `fieldcode`: a `DATABASE` field shows the result of a query of a database or another data source, an `RD` field names a file a table of contents or an index takes in. `TestWordDatabaseAndRDFields`.
- Over the corpus and the soak set (7,686 files) and the shared corpus's Visio files (26 dev, 12 held-out), JSON with default options, against the main branch built on go-fast-core v0.6.1: 44 of the 7,712 dev files change, only in `input.active_content` and in what is handed on, and none of the 12 held-out files. 35 count ActiveX controls (1 to 453; POI's `45540_form_*.xlsx` 40 each, as go-fast-msbin counts their .xls twins), and 32 of them hand on the binaries of their controls' states, 604 in all, which the command does not read (`child.unsupported`); in one, 2 of those could not be read to their end (`input.stream_damaged`). 5 count addresses that run a script, 5 fields that run a macro (`MACROBUTTON`), 2 a `PRINT` field.
- `bench/soak.json` is recorded again: 107 documents with `input.active_content` (69) and 1,258 embedded documents (654), by the entries above; 262 with `input.external_reference` (261), by go-fast-core v0.6.1, whose `fieldcode` counts `DATABASE` and `RD` fields as referring outside; 73 with `input.unread_content` (72) and 245 with `part.image_only` (244), by the reading of master and layout actions (#155).
- **The tracked-changes message counts in the singular for one**: `text.tracked_changes` says "1 insertion, 1 deletion; text is given with all changes accepted", where it said "1 insertions, 1 deletions"; other counts are unchanged. `TestTrackedChanges`.
- `bench/README.md`: the fuzz campaign is the nightly workflow's, with the executions of each of the 18 targets in its run of 2026-12-08; the targets that moved to go-fast-core are named there, and the figures of 2026-11-21 are gone. `bench/soak.json` is recorded again, and the soak section's counts with it: the same 6,703 files, read or refused as before; the warnings and embedded documents counted are those of the releases since it was last recorded on 2026-11-26 (654 embedded documents, from 839, since v0.8.0, which unwrapped embedded OLE objects).
- **The command writes Markdown and text a part at a time**, as it already wrote JSON: a sheet, a slide or a Word document's body as soon as it is read, so that it holds about one part and not the whole document; the bytes are those of the document read whole. With `-children=separate` a document is still read whole. The command's own JSON part writer is gone: JSON, Markdown and text are written by go-fast-core's `PartWriter` (`JSONWriter`, `Renderer`), the same bytes as before; go-fast-msbin's command does the same. Over the fixtures and the corpus files of its formats, its output is byte for byte that of the command before: JSON, Markdown and text with the default render options, Markdown and text with `-furniture -stored -part-markers -loc-markers`, JSON and Markdown with `-children=separate`. Needs the go-fast-core release that has `PartWriter`.
- A sheet's page headers and footers are read by go-fast-core's `headercode`, which go-fast-msbin uses for `.xls` sheets too, in place of this library's copy of the same code. One fix comes with it: a character beyond ASCII written right after `&`, or within a colour's code (`&K` and six characters), was cut, and the bytes left of it were read as U+FFFD; it is kept whole now. Every other header and footer reads as before: JSON and Markdown (with headers and footers) over the 4 workbook fixtures and the 1,971 workbooks of the corpus and soak set (.xlsx, .xlsm, .xltx, .xltm, .xlsb) are byte for byte the same.
- **XML nested deeper than 512 elements no longer loses the rest of the part.** The scanner ended a part at such an element, so everything after it was lost, with `limit.exceeded` "the document body is cut off" (or "the sheet is cut off"): a paragraph in 300 nested content controls took every paragraph after it with it. The elements past the bound are now read as part of the element around them and counted in the document's one warning of what the scanners' bounds cut ("bounds of the XML scanner reached: 93 elements nested too deep read as part of their ancestor"), and the part is read on (go-fast-core's `xmlscan.Options.FlattenDeep`, in every reader of Word, Excel, PowerPoint, Visio, chart, diagram and property parts, and of Word 2003 XML). What the deep elements hold is left out where it is in a tag the reader reads (the deep paragraph's text: its `w:p`, `w:r` and `w:t` are among the elements counted). Files nested no deeper read as before: JSON and Markdown (with headers and footers) over the 6,702 Office files of the corpus, the soak set and the fixtures are byte for byte the same but for the one nested that deep (Apache POI's `deep-table-cell.docx`), whose text read is the same, 507 of its 15,000 words, those before the bound (the entry above reads the rest), and whose warning is now the count, 57,965 elements, on the document, where it was "the document body is cut off" on the body. `TestDeepNesting` (a paragraph in 300 content controls, a run in 600 smart tags, a cell in a sheet; and nesting at the bound, read whole); `TestWordDamageAndLimits`'s deep case now checks that the paragraph after the deep tables is read, and `TestPowerPointDeeplyNestedGroups` that the warning gives the count encoding/xml finds; both find it on the document, where the scanners' cuts are said, no longer on the part.

## [0.14.0] - 2026-12-08

- **The module moved to `github.com/go-fast-docs/go-fast-ooxml`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path. Earlier versions stay available under the old path, `github.com/AOShei/go-fast-ooxml`, from the Go module proxy.
- Pins go-fast-core v0.5.0, the same move for core: its types now come from `github.com/go-fast-docs/go-fast-core`, which is why the minor version goes up. The documents the library returns are unchanged.
- The command's note for an embedded file it does not read, which points to the command gofast and appears in the document's warnings, names `github.com/go-fast-docs/go-fast`.

## [0.13.4] - 2026-12-07

What a file stands for no longer decides what is held while it is read: readers held memory in proportion to what the file stands for, not to the limit they were read under. Measured by `TestAmplification` (go-fast-core's `limittest`: the peak heap at a limit of 4 and 16 MiB, which may not pass 16 times the limit and 32 MiB; a case about the text limit sets `MaxDecodedBytes` to the same limit) and by `TestTextLimitAlone`, which reads the inputs of the text-limit fixes under `MaxTextBytes` alone. Output is unchanged for a document that reaches no limit.

- **A sheet reserves room for its cells by what the limits leave, not by the size its member declares.** Past 4,096 cells a sheet foresaw how many it would hold from the bytes read so far and the size the archive declares for its member, bounded only by `Extractor.MaxCells`: a member that declares 1.6 GB of one-digit cells had 20 million cells (640 MB) reserved at once. The guess is now bounded as well by what the decompression budget lets the rest of the member be, and by the cells the text budget has room for. A sheet of one-digit cells under `MaxDecodedBytes`: peak 621 and 635 MiB, now 29 and 58 MiB.
- **A cell counts its `CellCost` while the sheet is read**, as it does when its table is made. Reading stopped once the cells' text alone could not fit, so a cell of one digit was kept for each byte of the limit, 17 times as many as the tables could hold. The same sheet under the text limit: 620 and 633 MiB, now 27 and 90 MiB (under `MaxTextBytes` alone: 625 and 648 MiB, now 27 and 90 MiB); one shared string in every cell, at 16 MiB: 55, now 23 MiB.
- **With `Options.Cells`, a cell's formula and stored value count as they are kept**, against the text budget the table takes them from when it is made (taken once; what is counted while reading only decides where reading stops). A formula shared by many cells is a new string for each; reading counted only the cells' text, so one formula of 8 KB shared by 205,000 cells was kept 205,000 times (1.6 GB) before the tables cut it off: 1015 and 1880 MiB, now 5 and 21 MiB.
- **A Word text element is measured as it is read**, not once it is whole: `w:t` was read to its end before the paragraph's size was checked, so one element of 256 MiB was held, and copied into the paragraph, whatever the limit. What was read of it is now measured each time it has doubled, past 64 KB, as the paragraph would hold it (cleaned, without the white space its ends may lose); once the paragraph could not fit in what is left, the reading ends there with `limit.exceeded`, as it did once the element had been read. A document embedding documents eight deep, each with a document of one 256 MiB paragraph beside it, under `MaxTextBytes` alone: 1689 and 1690 MiB, now 11 and 39 MiB.
- **A Visio page turns each shape into blocks as soon as it is read, and lets it go.** Every shape of a page (up to the 262,144 a page keeps, over 500 bytes each) was read and held before any was charged to the text budget. A master's text, 1 KB, shown by each of 1.7 million shapes, under `MaxTextBytes` alone: 147 and 179 MiB, now 12 and 42 MiB (under the text limit with the decode limit: 24 and 95 MiB, now 13 and 42 MiB). The warnings come in the same order, and the page's damage and its places outside the file are counted, as before. The master of an instance is now read when the shape is reached, while the page is read: where the decompression limit cuts a page with masters, it may cut it at another place than before (it is said as before).
- **A Visio background page is read under the limit on text.** It was read with no budget, once, for every page behind which it stands, and all its blocks kept before any page was charged for them: 1.7 million shapes showing a master's kilobyte of text on a background page held 541 and 326 MiB under `MaxTextBytes` alone. It is now read under a budget of its own of the limit on text (so that where it is cut does not depend on which page reads it first), and charged to each page that shows it as before; a page whose background page was cut off says so: 12 and 43 MiB.
- **What a Visio drawing holds of shapes before it shows them is bounded by the limit on text**: the shapes of a group, read whole before the group is shown, the shapes of the masters read, and the style sheets. Each counts as a block of its text and a table of its rows would (`BlockCost`, `CellCost` and their bytes), and once those held pass `MaxTextBytes` (the whole limit, not what is left, so that the place does not depend on the order pages are read in) no more are read, and the page, or the document for style sheets, says so with `limit.exceeded` ("the shapes past it are not read"). Only the fixed bound of 262,144 shapes bounded them: one group of 1.7 million shapes, under `MaxTextBytes` alone, 155 and 183 MiB, now 27 and 99 MiB; a master of 1.7 million shapes with a kilobyte of text each, 404 and 384 MiB, now 12 and 23 MiB; 300,000 style sheets at 4 MiB, 159, now 18 MiB (`TestVisioSharedSheets`). At the default limit (256 MiB) the bound is reached only past a million shapes. Masters and style sheets past the 262,144th were dropped without a word; they are now said (`limit.exceeded`, "masters past 262144 were not read"). **The result does not depend on the number of workers**: a master is read when a page first asks for it, so with several workers which master passes the limit depends on which page asks first; once the masters held pass it, even with their last shape, the drawing is read again in order, as for any other limit, and until then every master is read whole, as in order. Style sheets are read before any page, and a background page on a budget of its own, so neither depends on the order. `TestVisioMastersAnyWorkers` reads such drawings 20 times with one worker and with eight (for masters, failed before: with eight workers a master was read whole that the reading in order cuts off).
- **A Word field code is read only as far as it is kept** (64 KiB): `w:instrText` was read whole and then cut, so one field code of 1.6 GB held 3 GB; now 3 MiB. The code kept is the same.
- No change in speed: `BenchmarkExtract` on `large.docx` and `large.xlsx`, one worker, six runs each, by turns: median 49.9 to 48.4 ms and 489.5 to 487.5 ms, bytes allocated the same. A drawing of 20,000 shapes with text and shape data (a tenth of them in groups) and a document of 20,000 fields, one CPU, twelve runs by turns: within 2%, either way, bytes allocated the same.
- Output unchanged: go-fast v0.6.7 with this version against v0.6.7, over the whole shared corpus (13,727 files, development and held-out), JSON, Markdown and JSON with spans: no file changed.
- Pins go-fast-core v0.4.9, for `limittest` (tests only).

## [0.13.3] - 2026-12-04

- **A part whose name holds a control character gives no path** (go-fast-core v0.4.6's `PathOK`): the body's `Part.Path`, a block's `Loc.Path` in another part (notes, comments, headers), an embedded file's `Source.Origin`, a chart column's embedded workbook. Such a name (U+0080, or U+0000 through a `%00` in a relationship's target) gave a path that go-fast-core's `Validate` refuses. The part is read all the same; its blocks have no byte place, as a part made in memory has none. `TestPartNamesWithControls` (fails on v0.13.2 at the part's path, the note's place and the child's).
- Pins go-fast-core v0.4.6.

## [0.13.2] - 2026-12-04

- Pins go-fast-core v0.4.5: non-ASCII text is cleaned in whole stretches (French text about a fifth faster to clean, CJK text twice as fast); output unchanged (Markdown and text the same as v0.13.1 over 250 corpus files).
- The README states how a workbook table's rows are placed: row *i* is the first row of its `loc.range` plus *i* (all 10,869 sheet tables of 300 corpus workbooks have a row for each row of their range), and so `Table.RowLocs` is left empty for workbooks, as in go-fast-msbin.

## [0.13.1] - 2026-12-04

- **A large Word document's body is collected with half the memory**: its blocks go into chunks of 1,024 copied once into a slice of the exact length, where a slice grown by append allocated about five times its size (it grows a quarter at a time). Since go-fast-core v0.4 gave every block its places (40 bytes more each), reading the generated 50 MB `large.docx` allocated 50 MB, over the 48 MB ceiling of `TestLargeFileBudgets` (a local test: the generated files are not in the repository); now 25 MB. In process, one CPU, five passes: `large.docx` 272 to 146 MiB allocated, instructions 0.1% fewer; the corpus's 195 `.docx` files the same (they fit one chunk, which is used as it is). Output unchanged: JSON and Markdown byte for byte the same over the corpus (788 files), the shared corpus's Office files and the generated files. `TestBlockList`.

## [0.13.0] - 2026-12-04

- **Each column of a chart's table says which cells it is taken from** (`Table.ColLocs`, go-fast-core v0.4.2; the source-traceability audit's fix 10): its series' reference as the file writes it (`c:f`, `cx:f`), with its sheet: `Sheet1!$B$2:$B$9` for a series' values, the categories' range for each category column. A chart of a workbook names the workbook's own cells; a chart of a document or presentation names the cells of the workbook embedded with it, whose member `Loc.Path` gives (`word/embeddings/Microsoft_Excel_Worksheet.xlsx`). None where the cells are in no workbook of the file (a chart linked to a workbook outside it, or with no workbook), and none for a reference that is not one range of one sheet (a defined name, a union, another workbook's cells). `TestChartColumnRanges`, `TestIsRange`.
- **The command has `-loc-markers`** (go-fast-core v0.4.2): in Markdown and text, a line before each block with its place.
- Pins go-fast-core v0.4.2. Over the corpus (788 files and the shared corpus's Office files, held-out run and counted only): output the same but for the column places; 181 chart columns gained one (charts of Word and Excel files; most presentation charts in the corpus are linked to workbooks outside their file).

## [0.12.0] - 2026-12-03

- **Every embedded file says where it stands** (`Source.Origin`, go-fast-core v0.4; the source-traceability audit's fix 9): the part that embeds it (the Word body, a slide, a sheet, a page) and the package member it is, as the file names it (`Loc.Path`, `word/embeddings/Book1.xlsx`). **In a Word body, an embedded object's picture names its document** (`Attrs["child"]`, its number among the children). Every embedded file of the corpus (20 in Word, 39 in PowerPoint, 13 in Excel) has its part and member; 11 Word object pictures name theirs. A slide's or sheet's picture does not yet: their parts may be written before the embedded files are handed on. Output otherwise the same over the corpus.
- **The command writes embedded files as documents of their own with `-children=separate`**, each after its document, its `source.origin` giving its path, parent, part and member; JSON is then a document a line rather than a part at a time. `TestChildrenSeparate`.

## [0.11.0] - 2026-12-03

Source traceability for Word (the audit's fix 2 and 7: `.docx` blocks had no place but Word's paragraph id, 6.9% of them). Pins go-fast-core v0.4.0.

- **Every Word block records its location in its member**: `Loc.Offset`/`Length`, the bytes of its element, in the body's `Part.Path` (`word/document.xml`, new) or the member `Loc.Path` names (new): a paragraph its `w:p`, a table its `w:tbl` and **each row its `w:tr` in `Table.RowLocs`** (new), a footnote, endnote or comment its element in its part, a header or footer paragraph its `w:p` in `word/header1.xml` and the like, a picture its `w:drawing`, `w:pict` or `w:object`, a field's code note (and a form field's choices or state) its field from begin to end mark or its `w:fldSimple`, text a tracked change removed its `w:del`. Over the corpus's 195 `.docx` files, 99.3% of blocks are placed (the rest: stored data); every place begins at the element it should, and ends at its end. A start tag's place is taken from the scanner before it reads the tag, Word writing no white space between elements: no cost of spans in the scanner.
- **Flat OPC**: places in the file itself (`Part.Path` and `Loc.Path` empty), from where the part stands in it (go-fast-core's `opc.Package.FileOffset`); a part the file holds in base64 is named, its places in the part. Every one of the 6,502 corpus files written as Flat OPC points at the same bytes as its package (`TestFlatOPCReadsAsItsPackage` now checks this, and no longer requires the same offsets). WordprocessingML 2003, translated into parts in memory, gives no byte place.
- **`Loc.Page`: the page Word last laid the block out on**, counted from Word's marks of where it broke pages (`w:lastRenderedPageBreak`) and explicit page breaks (`w:br w:type="page"`, `w:pageBreakBefore`; a mark right after one is the same break), for body paragraphs, tables (their first row's page) and rows. **Given only where they agree with the page count Word stored** (`docProps/app.xml` `Pages`): Word writes no mark where a page breaks between the rows of a table, and a document whose marks fall short would get wrong pages after the first such break, so it gets none. Over the corpus: 38 `.docx` files have marks, 23 agree with their count and get pages.
- Tests `TestWordPlaces` (exact bytes of paragraphs, a footnote, a table and its rows; pages; none when the count disagrees); `FuzzDocx` checks every place lies inside its member (2.25 M inputs); `FuzzFlatOPC` 150 s. Output otherwise the same over the whole corpus (Word, Excel, PowerPoint; with and without spans).
- Cost on the corpus `.docx` files: +1.0% instructions, +2.3% bytes (the rows' places).

## [0.10.2] - 2026-12-03

- **Pins go-fast-core v0.3.4; the command's `-key` is core's** (`AddKeyFlag`, `ReadKeyFile`), the reader that moved there from this command so that every command reads key files the same way. The flag, the keys it reads and what it refuses are unchanged; two messages now say "files encrypted for a certificate" where they said "Office files", and an encrypted key "is not read" where it said "which this command does not read". The library's output is unchanged.

## [0.10.1] - 2026-12-03

- **An embedded file is handed to the child extractor as bytes it may keep** (go-fast-core v0.3.1's `OwnedBytes`): the object was read for itself alone, so go-fast-pdf reads an embedded PDF in place, without a second copy. Output unchanged. `TestOwnedChild` checks it.

## [0.10.0] - 2026-12-03

- **A macro's language is `Block.Language` (go-fast-core v0.3.0, schema 0.4)**, `"language"` on the block in JSON, where it was `Attrs["language"]`: VBA modules (`vba`) and Excel 4 macro sheets (`excel4`) in the stored part.

## [0.9.0] - 2026-12-02

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **Pins go-fast-core v0.2.5; the command writes its JSON with core's
  `AppendJSON`** (`Document.AppendJSON` for the document's own fields
  and what follows its parts, `Part.AppendJSON` and `Block.AppendJSON`
  for each part and block, indented to the depth they stand at), in
  place of `encoding/json`, and the cells of a table with core's
  `AppendJSONString` (v0.2.5), straight into the output's buffer, so the
  whole document is in the form `AppendJSON` writes on every toolchain
  (built by Go 1.26, `encoding/json` would write a byte that is not
  UTF-8 in a cell as `\ufffd`, and U+FFFD everywhere else). The command
  no longer encodes with `encoding/json`, and the program is about 1 MB
  smaller. The command still
  writes a part at a time, a block at a time and a table a row at a
  time, never the whole document's encoding, and the output is the same
  bytes: the command at the previous main and this one, run over 9,234
  files (the Office files of the corpus, the .docx, .xlsx and .pptx
  twins of go-fast-msbin's corpus, the fixtures, and the 38 Visio files
  of the shared corpus) (one input indented; 40 inputs to a run, one
  line each; with `-spans` and `-workers 4`; Markdown), wrote the same
  standard output, standard error and exit status in all 19,170 runs of
  each. The command keeps one buffer from one document to the next,
  dropped after a document that grew it past 64 MiB; it holds about one
  block's encoding. Whole-command instructions (every instruction of the
  process, one worker, each batch in runs of 100 files, the fewest of 5
  rounds), against the previous main: Word (4,240 files) −8.2%, Excel
  (3,076) −3.7%, PowerPoint (1,758) −8.2%, Visio (63) −7.6%. Of that,
  core v0.2.4 with the command as it was gives −2.2%, −2.7%, −3.4% and
  −2.3%; the JSON writing alone −6.1%, −1.0%, −4.9% and −5.4%. Peak
  resident memory, the least of 5 runs: `poc-shared-strings.xlsx` (64 MB
  of text) from 18.4 to 20.5 MiB, `large.xlsx` 74.6 to 75.1 MiB,
  `large.docx` 43.1 to 43.6 MiB and `large.pptx` 22.5 to 24.5 MiB with
  one worker; with the process's transparent huge pages turned off,
  `poc-shared-strings.xlsx` takes 14.4 to 15.1 MiB before and 15.0 to
  15.6 MiB after, the rest being one more 2 MiB huge page in the
  program's static data, where the larger program now places variables
  the runtime uses. The cells written with `AppendJSONString` in place
  of `encoding/json` (measured last, against the main that already had
  the rest): writing the rows of every sheet of the Excel batch (35.6
  million cells) takes 31% fewer instructions, the whole command Excel
  −2.3%, Word −0.3%, PowerPoint +0.1%, Visio +1.2%; the same bytes in
  all 19,170 runs; `poc-shared-strings.xlsx` peaks at 18.2 MiB rather
  than 20.7 MiB.
- **Pins go-fast-core v0.2.3.** The command uses core's
  `Document.Remarks` (the line on standard error naming a document's
  warnings of severity error) and `PointToGofast` (the message of an
  embedded file it does not read names `gofast`) in place of its own
  copies; what it writes is the same.
- **The command lists an embedded file that is not an Office file with
  `child.unsupported`**, as the other go-fast commands do, not
  `child.failed`: a PDF, an image or an RTF file embedded in a document
  was taken for a damaged Office file, since the library calls input that
  is neither a zip archive nor XML malformed. The command now looks at
  the file's first bytes (a zip archive, a compound file or XML may be an
  Office file); a damaged Office file is still `child.failed`. The
  message of every embedded file the command does not read (also a zip
  that is not an Office file, a 97-2003 file, XML of another kind) ends
  by naming the command `gofast` of go-fast, which reads them.
- **The command says where embedded files of other formats are read.**
  They are still listed only; the command's documentation and the README
  now name the umbrella command `gofast` of go-fast, which reads documents
  with files of other formats in them. Library commands hand embedded
  files only to the extractors they already import, one way
  (go-fast-core's README, Dependencies). Documentation only.

## [0.8.0] - 2026-12-02

### Performance

Measured in the library with the processor's count of user-space
instructions (one worker, best of three runs) against the commit before
each change; the output is the same, byte for byte, over the corpus and
the benchmark batches (8,682 files).

- **Word: a style's inheritance is resolved when the style is first
  used** (F8). Every style of a styles part, the main one's and the
  glossary's, had its inheritance folded in as the part was read. Now a
  style is resolved the first time a paragraph or run asks for it, the
  default paragraph style included. Templates read their glossary's
  styles, twice the main ones. Measured with one worker:
  - Word templates (87 files): −2.0% instructions, −5.4% allocations.
  - Word batch: −0.5% allocations, instructions unchanged.
  - PowerPoint: unchanged.
  - The output is the same, byte for byte, over 12,180 files.
  - Reading the glossary's styles costs 19% of a template's
    instructions; leaving them out would change the blocks. A reader
    that only notes where each style is and reads it when it is first
    used was measured and not taken: +8.7% instructions on templates.
    The building blocks use 59% of the glossary's styles, with the
    styles those are based on (8,273 of 14,039 in 78 glossaries), and
    passing over a style with the scanner's `Skip` costs nearly what
    reading it does, so each used style is paid for twice.
- **OLE objects nobody reads are named from their first kilobytes**
  (F2). With no `Options.Child`, an embedded OLE object is named, typed
  and measured, but its file is not handed to anyone. Since go-fast-core's
  `oleobject` arrived, every such object was decompressed in full and
  unwrapped to do that. Now its part is decompressed only as far as
  that needs: the compound file's header and directory, the start of its
  `\x01Ole` stream, and, for a packaged file, the packager's header.
  That is the first 2% to 40% of the object. Where that is not enough
  to be sure (a read that fails, a compound file that does not open, a
  packager's header longer than 64 KiB), the object is read whole as
  before. With a child extractor nothing changes.
  - `2exe.docx` (two packaged programs): −80.8% instructions, −66%
    bytes allocated.
  - `58325_db.xlsx` (three objects): −75.0% instructions, −78% bytes.
  - Word batch −0.3%, Word templates −0.3%, Excel −0.2%, PowerPoint
    unchanged (one worker).
  - The output is the same, byte for byte, over 12,180 files.
    `TestNameObjectAsUnwrap` checks every OLE object of the corpus
    (382) against the whole unwrapping; 372 are named from their first
    part.
  - A part that is damaged or would exhaust the decompression budget
    past the bytes read is no longer found to be so when nobody reads
    the object, as before go-fast-core's `oleobject` (v0.7.6).
- **The package's own relationships are read once** (F1). The main
  part, the document properties and the custom properties each read
  `_rels/.rels` again: four times a file since the custom properties.
  They are now read the first time they are needed and kept. Measured
  with one worker (`Options.Workers` 1):

  | Batch | Instructions | Allocations |
  |---|---|---|
  | Word (1,411 files) | −0.8% | −2.9% |
  | Word templates (87) | −1.2% | −2.2% |
  | PowerPoint (70 files) | −0.7% | −2.3% |
  | Excel (499 files) | −0.1% | −3.3% |

  The output is the same, byte for byte, over 12,180 files.
- **Word: the glossary document is read only as far as its count
  needs.** Once a building block is known to hold text, the rest of its
  body is skipped element by element. On the 92 Word templates of the
  corpus, which carry the glossaries: −0.4% instructions. The glossary
  still costs up to 3.5 times the rest of a template (Oriel Resume),
  because skipping an element still reads its markup; go-fast-core's
  scanner will skip without reading it (v0.2.0), and the glossary then
  costs about what its building blocks' first lines do.
- **Word: the code of a field is split into words only for a
  hyperlink.** Every complex field's code was split when its result
  began, to look for a `HYPERLINK` target; its type (go-fast-core's
  `fieldcode`, which the field's count needs anyway, now read once) is
  looked at first. `01466.docx`, a document of many fields: −18.4%
  instructions, −38% bytes allocated; the Word batch (1,411 files):
  −0.5%.
- **Content in two forms with many objects is read in time in
  proportion to them** (`mc:AlternateContent`, whose second form names
  the first form's objects again, which are not counted twice). Each
  object of the second form was looked for among all of the first's:
  100,000 objects took 6 to 17 seconds; now a twentieth of a second. A
  form of up to 16 objects is searched as before. The batches: no change
  (within ±0.2%).
- **Charts: a series' sets of values are read in time in proportion to
  them, and bounded.** Each set (`c:val`, `c:yVal`) was put before
  those already read, so that 40,000 of them took 6 seconds, and none
  was left out. Now at most 8 sets (values and bubble sizes together)
  are read, as for the newer charts (`cx:`), and the rest are counted
  in `limit.exceeded` ("sets of values of a chart series past 8 were
  not read"); 40,000 take a few milliseconds. A series has one set of
  values, two for a bubble chart: no file of the corpus changes.
- **Excel: a sheet's cells are copied once or twice as they are read,
  not every time there are a quarter more.** Past 4,096 cells, how many
  the sheet holds is foreseen from how many were read in the bytes of
  its part read so far, bounded by what the rest of the part could hold
  and by `Extractor.MaxCells`; a guess too small is made again. The
  rectangle a sheet declares (`dimension`) is not used: it often takes
  in a million empty rows, and some writers leave it out. `large.xlsx`:
  −64% bytes allocated (431 to 153 MB), −2.1% instructions, peak memory
  178 to 142 MB; the Excel batch (499 files): −29% bytes (1,514 to
  1,073 MB), −2.6% instructions, the largest sheets −40% to −64%; a
  file of small sheets may allocate up to 0.6 MB more where the guess
  was too large (12 MB more over the batch against 445 MB less).

### Removed

- **The deprecated names of warning codes** (Andrew, 2026-12-01):
  `WarnPropertiesDamaged`, `WarnPropertyTruncated`,
  `WarnControlCharsRemoved`, `WarnUnreadContent`, `WarnPartDamaged`,
  `WarnFormulaNoValue`, `WarnRegionSplit` and `WarnDecrypted`, kept since
  v0.1.x as aliases of the codes go-fast-core shares. Use go-fast-core's
  names: `gofastcore.WarnInputStreamDamaged`,
  `WarnTextControlCharactersRemoved`, `WarnInputUnreadContent`,
  `WarnTableFormulaNoValue`, `WarnTableRegionSplit`, `WarnInputDecrypted`
  (or `Metadata.Encrypted`); `WarnPropertyTruncated` was no longer
  raised (its cuts are `limit.exceeded`). The library's own codes,
  `WarnTableFlattened` and `WarnIntegrityMismatch`, stay.

### Changed

- **go-fast-core v0.2.2 is required.** Its `xmlscan` now matches an end
  tag to its start tag byte for byte, and takes a prefix that is not
  declared (an element's, or an attribute's that is read) as an error,
  as Namespaces in XML requires; its `oleobject` gives a storage whose
  only stream that could hold the file is empty as the storage itself
  (`application/x-ole-storage`). Over the test corpus, the Visio set of
  the shared corpus and the fixtures (7,741 files, the held-out ones run
  and counted only), as JSON with spans, one file's output changes: a
  fuzzer's damaged .xlsx of LibreOffice's tests (`forcepoint107.xlsx`),
  whose sheet is cut off already, names the undeclared prefix in its
  `part.failed` message instead of a later end tag that does not match.
  A test of OMML that used an undeclared prefix for "an element of no
  vocabulary" now declares it.
- **Word lists are counted by go-fast-core's `numbering`**. This is the
  engine go-fast-msbin and go-fast-rtf also use, built from this
  library's `internal/wml/numbering.go`, so a document numbers its
  lists the same in .docx, .doc and .rtf. The library still reads
  `w:numbering` itself, into `numbering.Lists`, and still counts the
  label templates it cuts (`limit.exceeded`). Its own engine (counters,
  number formats, numbering-style links) is removed. Output is byte for
  byte the same over the 12,216 files compared (the corpus, the bench
  files, the shared Visio files and go-fast-msbin's `.docx`, `.xlsx`
  and `.pptx` twins).
- **go-fast-core v0.2.1 is required.** Its `oleobject` now takes the
  stream that holds an embedded object. As a result, 53 Word, Excel and
  PowerPoint documents in the old binary formats, embedded as OLE
  objects in 23 files of the corpus and the `.doc` twins, are now named
  (`oleObject2.doc`, `application/msword`, with their size) and reported
  with `child.unsupported` (warning), as this library does not read the
  binary formats. Before, an empty stream beside them was taken for the
  object: `child.failed` (error), "input is 0 bytes". No other output
  changes.
- **Word: no numbers in a cell merged into the one above it**: a
  numbered paragraph in a cell merged into the cell above it
  (`w:vMerge` continue) is neither numbered nor counted. This is how
  Word shows the column, and how go-fast-msbin gives it for `.doc`.
  Before, it counted, and its label was added to the merged cell's
  text, so a column merged in groups read `1.\n2.\n3.`, `4.`, ... where
  Word shows `1.`, `2.`. Its text, if it has any, is still the merged
  cell's.
  - **In the corpus:** 1 of 8,682 files changes, LibreOffice's
    `tdf147646_mergedCellNumbering.docx`: its column now reads 1. to 6.
    (before this PR it was empty; with the previous commit it read
    1. to 14.). The `.docx` twin of govdocs `000973` that go-fast-msbin
    compares with now gives the bullet-only cell `▪` (the previous
    commit), as msbin does.

- **Word: a numbered paragraph with no text keeps its label in a table
  cell**: in a table cell, a numbered paragraph with no text of its own
  now gives its label as a line of the cell's text. So a numbered column
  is "1.", "2.", ... as Word shows it, and as go-fast-rtf gives it
  (Andrew, 2026-12-01). Before, such a cell was empty. In the body,
  such a paragraph still gives no block and still counts in its list.
  - **In the corpus:** 45 of 8,682 files change, no held-out file among
    them. 638 empty cells gain their number, and 19 cells that had text
    gain a line for an empty numbered paragraph after it (`(1) W` becomes
    `(1) W` and `(2)`).

- **Equations: no text is lost, whatever surrounds it**: every `m:t`
  in an equation now reaches its linear form in the file's order. The
  only exceptions are deleted text (`w:del`, `w:moveFrom`, `w:delText`)
  and properties. Three things changed:
  - A Word element directly inside a structure (`w:r`, `w:ins`) is
    read. Before, it was skipped, so `x`, an inserted `y`, `2` gave
    `x^2`.
  - An element of another vocabulary, or one Word does not put in an
    equation, has its runs read. Before, it was skipped with its text.
    So was an element of a run other than its text.
  - An argument written before one that comes ahead of it in the linear
    form is kept with the argument before it. For example, an exponent
    written before its base gives `^(2 x)`.

  The `FuzzLinear` check now asks for all of it. The CI inputs that
  showed the gaps are kept as seeds. Equations as Word writes them are
  unchanged.
  - **In the corpus:** no file changes.

- **Equations: text outside a structure's own parts keeps its place**:
  in the linear form (UnicodeMath) of an equation, what a structure has
  that is not one of its own parts (a run directly inside a script, a
  part of another name, a second numerator) now stays in the file's
  order. It goes with the part before it, or before the structure when
  no part comes before it. Before, it was put after the whole structure,
  so an `m:sSup` with a stray run and no `m:e` gave `^2 b` for `b`, `2`.
  The `FuzzLinear` fuzz smoke in CI found it, and the input is now a
  seed. The fuzz check now compares only the text of the element it
  reads; a second seed is the input that showed the old check was
  wrong. Structures as Word writes them are unchanged.
  - **In the corpus:** no file changes.

- **Charts: data labels of their own and text boxes are read** (B8):
  a data label with text of its own (`c:dLbl` with `c:tx/c:rich`) and
  a text box drawn on the chart (`c:userShapes`) are paragraphs after
  the chart's tables, in all three formats, one each, its lines a line
  break apart. Before, they were counted in `input.unread_content`
  ("text box drawn on a chart", "chart data label with its own text"),
  whose two kinds are gone.
  - **In the corpus:** 34 of 8,682 files change: 108 labels and 32
    text boxes read in place of being counted.

- **PowerPoint: the tables, charts and SmartArt diagrams of layouts and
  masters are read** (O4), when they are the layout's or master's own
  (not in a placeholder), and given on every slide that uses it, as its
  text and pictures are; what their charts hold that is not read is
  counted once. Before, they were skipped with no word.
  - **In the corpus:** no file changes: the two presentations with a
    table of a layout's own have no slide that uses that layout.

- **Excel: pictures placed in cells are read** (O7): a cell whose value
  is a picture (Excel 365's rich values: the cell's `vm`,
  `xl/metadata.xml`, `xl/richData`) gives an `image` block at the cell,
  with the alternative text the rich value has, beside the value the
  cell keeps for older programs (`#VALUE!`). Before, only `#VALUE!` was
  given and the picture was lost with no warning.
  - **In the corpus:** 2 of 8,682 files change: 15 pictures (3 in
    PhpSpreadsheet's `drawing_in_cell.xlsx`, 12 in a bench workbook).

- **Excel: page headers and footers are read** (O5): `headerFooter`
  (odd, even and first page) gives `header` and `footer` blocks in the
  sheet's part, the headers before its cells and the footers after
  them, as a Word document's are; the renderers leave them out unless
  asked for. The code they are written in is read: the left, centre and
  right sections a tab apart, the fields Excel fills in as its dialog
  names them (`&[Page]`, `&[Pages]`, `&[Date]`, `&[Time]`, `&[File]`,
  `&[Tab]`, `&[Path]`, `&[Picture]`), "&&" an "&", and what sets how the
  text looks left out. An even page's where odd and even pages do not
  differ, and a first page's where the first does not, are declared
  `hidden`. Before, they were lost with no warning. (go-fast-msbin is
  to give a `.xls` file's HEADER and FOOTER records in the same form.)
  - **In the corpus:** 300 of 8,682 files change: 684 headers and 942
    footers (41 of them hidden); 47 sheets that had no text now have
    these.

- **Excel: the messages of data validations are read** (O6): the title
  and text of the input message (`promptTitle`, `prompt`) and of the
  error message (`errorTitle`, `error`) of any kind of validation are
  `attribute` notes at the cells it is for, the attribute's name in
  `attribute`, following the table those cells are in. Before, they were
  lost with no warning.
  - **In the corpus:** 55 of 8,682 files change: 2,273 notes (738
    prompts, 257 prompt titles, 671 errors, 607 error titles).

- **PowerPoint: sections are the document's outline** (O11): the
  sections a presentation names (`p14:sectionLst`) are
  `Document.Outline`, each section's name at level 1 with the number of
  its first slide (0 for a section with none), as the presentation's own
  table of contents. `File.Outline` gives it too, and the command writes
  it in the JSON it streams. Sections past 4,096 are counted in
  `limit.exceeded`. Before, they were not read.
  - **In the corpus:** 25 of 8,682 files change: 67 sections.

- **Word headers and footers with the same text are given once** (O9),
  as go-fast-msbin and go-fast-odf give them: a header or footer whose
  text is that of one already given and shown is left out (each section
  of a document may have parts of its own that say the same). The
  README now says where they stand: headers before the body, footers
  after it.
  - **In the corpus:** 125 of 8,682 files change: 144 header and 68
    footer blocks fewer, with the 65 pictures and 52 notes they held.

- **Word: the text of WordArt is read** (O2; `v:textpath string`, a
  watermark is one): a paragraph a line after the paragraph the shape is
  anchored in, a line of the header in a header, as go-fast-msbin and
  go-fast-rtf give it. Before, it was lost with no warning.
  - **In the corpus:** 40 of 8,682 files change: 34 header lines (the
    watermarks) and 70 paragraphs; 9 of them had a part with no text,
    which now has some.

- **Check boxes and list boxes give their state and entries** (O8), as
  go-fast-odf gives a form control's: a ticked check box is a block
  `checked` (`mixed` for an Excel check box in the third state), with
  its name in `field` and `control` `checkbox` (or `radio`): in Word, a
  legacy `FORMCHECKBOX` field (`w:checked`, `w:default`) and a check box
  content control (`w14:checkbox`), after their paragraph; in Excel, a
  form control (`ctrlProps`, `checked="Checked"`), at its cell. An Excel
  list or combo box gives the entries of its range (`fmlaRange`) on the
  same sheet as a `choices` note there. A box that is not ticked gives
  nothing more than its label. Controls past 4,096 on a sheet are
  counted in `limit.exceeded`.
  - **In the corpus:** 28 of 8,682 files change: 176 ticked boxes (50
    in Word, 126 check boxes and 2 option buttons in Excel), 4 Excel
    lists.

- **Word drop-down lists and form fields give their entries and names**
  (O1), as go-fast-rtf and go-fast-odf give theirs: a content control's
  `w:dropDownList` or `w:comboBox` and a legacy `FORMDROPDOWN` field's
  `w:ddList` give a `choices` note after the block they stand in, one
  entry to a line, with the name in `field` (the control's `w:alias`,
  else its `w:tag`; the field's `w:ffData/w:name`); the note of a
  legacy form field's code (`FORMTEXT`, `FORMCHECKBOX`,
  `FORMDROPDOWN`) carries its name in `field`. Entries past 1,024 in one
  list are counted in `limit.exceeded`. Before, they were lost with no
  warning, and go-fast-core's README said otherwise.
  - **In the corpus:** 133 of 8,682 files change: 121 choices notes (50
    named), 1,846 form fields' notes named; one file with 40 tags of
    over 4 KiB says they were cut.

- **Word: moved text counts in `text.tracked_changes`** (O12), the place
  it came from (`w:moveFrom`) as a deletion and the place it went
  (`w:moveTo`) as an insertion, as a `.doc` file records a move. Before,
  a document whose only tracked changes were moves said nothing, and a
  whole paragraph moved away counted as a deletion where text moved
  within one did not. The text is read where it went, as before.
  - **In the corpus:** 21 of 8,682 files change in this warning only:
    12 gain it, 9 count more changes.

- **Custom properties are stored data** (`custom_property`, go-fast-core
  v0.2.0), as every go-fast library gives them: a block for each in the
  stored part, `name: value`, the name as written in `name`, in the
  order of the file, in all four formats and in 2003's XML formats.
  Before, they were in `Metadata.Extra` as `custom.<name in lower
  case>`, which no longer holds them. The bounds on them (256
  properties, names of 4 KiB, values of 64 KiB) are said on the stored
  part. A property with an empty value is now given (its name alone).
  - **In the corpus:** 1,055 of 8,682 files change: 4,935 properties in
    1,045 files (10 held out); in 3 the stored part, empty before, now
    holds them (no `part.no_text` there any more).

- **Word: the building blocks of the glossary document are read** into
  the stored part (Andrew, 2026-12-01: they are content), as
  go-fast-core v0.2.0's stored kind `building_block`, each block with
  its building block's name (`name`) and gallery (`gallery`:
  `placeholder`, `coverPg`, `autoTxt`, `hdrs`, `ftrs` …), read as the
  body is, with the glossary's own styles and numbering. Before, those
  with text were counted in `input.unread_content` ("3 building blocks
  of the glossary document, 2 placeholders of content controls"); both
  kinds are gone. A document whose glossary has text has a stored part
  for them.
  - **In the corpus:** 209 of 8,682 files change (132 .docx, 76 .dotx,
    1 .dotm): 9,417 blocks, 9,048 of them the placeholders of content
    controls, 197 cover pages, 104 `docParts`, 53 headers and footers,
    11 AutoText.
  - **Cost:** the 92 Word templates of the corpus take 43% more
    instructions (870 to 1,246 million), the glossaries being read into
    blocks rather than passed over; the Word batch (1,411 files)
    +0.2%.

- **Word paragraph styles are read by go-fast-core's table**
  (`KindOfStyle`), which go-fast-msbin, go-fast-odf and go-fast-rtf read
  too, in place of this library's own, which it came from. The output is
  the same: Heading 10 and Horizontal Line, which core's table adds for
  LibreOffice, stay nothing in a .docx (Word's outline levels end at 9,
  and its horizontal line is a picture it marks as one). A name
  LibreOffice escapes (`Preformatted_20_Text`) now reads the same. No
  file of the corpus changes.

- **Embedded OLE objects are unwrapped** by go-fast-core's
  `oleobject`, as go-fast-msbin unwraps its: the file an
  `oleObject*.bin` part holds is handed to `Options.Child` (or listed)
  with its own name and media type, where the compound file was handed
  on as `application/vnd.openxmlformats-officedocument.oleObject`, which
  no extractor reads. A packaged file keeps the name it was given
  (`Tryhere.jpg`), a Word, Excel or PowerPoint 97-2003 document is named
  with its extension (`oleObject2.doc`, `application/msword`), and an
  equation (`Equation Native`) is counted in `input.unread_content`
  ("equation") and not handed on. Objects are read to be unwrapped even
  with no `Options.Child`, so one that is damaged is now said
  (`input.stream_damaged`).
  - **In the corpus:** 102 of 8,682 files change: 159 objects get the
    name and media type of what they hold (122 a packaged file, an
    Office Open XML file or a program's own data, 37 a 97-2003
    document); 15 files count their equation objects (192 in all, 136
    in one file) in place of handing them on; one fuzzed file says three
    objects are damaged.

- **SpreadsheetML 2003: merged ranges past 4,096 open at once are
  said** with `limit.exceeded` (O13). Past that bound a range reaching
  below its row is not followed, and a cell with no index under it is
  placed as if the range were not there; before, nothing said so. No
  file of the corpus reaches it.

- **What the XML scanner's bounds cut is said** with `limit.exceeded`
  on the document, as go-fast-core v0.2.0 asks (`Stats.CutMessage`):
  attributes past the 1,024th of one tag, attribute values, element
  names and namespace declarations cut, entities kept as written,
  elements nested too deep, each with its number, counted once for each
  part however often it is read, in WordprocessingML 2003 too. Before,
  only the characters read as U+FFFD were counted, and these cuts were
  silent. No file of the corpus reaches them.

- **Warnings in go-fast-core v0.2.0's words and by its rules.**
  - `input.active_content` is one warning for the document, worded by
    `ActiveContentMessage`, with every kind the file holds: "12 actions
    that start a program, open a file or run a macro, 1 VBA project
    (macros) (read as text into the stored part); none of it is run".
    Before, a VBA project had a warning of its own beside the slides'
    actions, a Word document's DDE fields or a workbook's macro sheets,
    which now say how many sheets ("2 macro sheets (Excel 4.0 macros)
    (read as text into the stored part)"). The kinds are worded as
    go-fast-msbin words them.
  - The text and decode budgets are worded by `TextLimitMessage` and
    `DecodeLimitMessage`: "the limit on text (Limits.MaxTextBytes) was
    reached; the sheet is cut off there", "the limit on decoded bytes
    (Limits.MaxDecodedBytes) was reached; no slide was read". Before,
    "the limit on the amount of text was reached", "the decompressed
    size limit was reached".
  - A shared code is given once on a document: two warnings of one code
    become one, their numbers added with each in brackets ("2 (1
    character reference names no character …, 1 byte sequence is not
    valid UTF-8 …)"), or their messages joined ("the document
    properties … could not be read to their end …; 3 parts could not be
    read to their end …"). Only `limit.exceeded` is given once for each
    bound reached.
  - **In the corpus:** 72 of 8,682 files change, in these warnings
    only: 68 in `input.active_content` (a VBA project's warning merged
    with the others, the new wording), 3 with two `input.stream_damaged`
    warnings made one, 1 in the wording of the text budget.

- **go-fast-core v0.2.0 is required; documents say schema 0.3.** On
  its own the new version changes nothing else in the output of the
  corpus and the benchmark batches (8,682 files, byte for byte but the
  schema version). Its scanner skips an element without decoding what
  is in it, and its reading order sorts without allocating: in
  user-space instructions, Word templates −1.7%, the Word batch −1.4%,
  the Excel batch −3.5%, the PowerPoint batch −0.8%, the three large
  generated files −2.5%.

- **Word: a table written as text** (a grid declared far larger than its
  cells, `ooxml.table_flattened`) builds each row with go-fast-core's
  `blocktext`, as every paragraph is built, in place of the `hidden`
  package v0.2.0 removes. A cell the file declares not shown is a span
  that now takes in the tab that sets it apart, as a hidden run of a
  paragraph takes in the space beside it: taking the span out leaves the
  cells shown, with no tab at an end. No file of the corpus has such a
  table.

- go-fast-core v0.1.34 is required. Its other changes reach this library
  only through an XML part, a Flat OPC document or an Office 2003 XML
  file whose declaration names an encoding, which core's scanner
  decodes: code pages 437 and 850 are now known, and 20 two-byte pairs
  of GB18030 decode to the characters the Encoding Standard gives them.
  On its own the new version changes no file of the corpus (no part
  there is in those encodings).

- **`input.unread_content` is worded by core** (`UnreadContentMessage`),
  as in every go-fast library: each kind is named for one piece or for
  more ("1 picture in speaker notes", "2 pictures in speaker notes"),
  the most numerous first, then by name. Before, a kind had one name
  whatever the number ("2 text box drawn on a chart", "1 binary formulas
  not read back") and the kinds were in the order of their text. The
  kinds of speaker notes are go-fast-msbin's word for word: picture,
  chart, SmartArt diagram, object, audio or video clip "in speaker
  notes", with their plurals. The other kinds: "audio or video clip(s)",
  "programmable tag list(s)", "building block(s) of the glossary
  document", "placeholder(s) of content controls" ("placeholder of a
  content control" for one), "binary formula(s) not read back", "dialog
  sheet(s)", "text box(es) drawn on a chart", "chart data label(s) with
  its/their own text". The numbers are unchanged.
- **`input.active_content` of PowerPoint says "1 action that starts a
  program, opens a file or runs a macro"** for one; before, "1 actions
  that start …".
  - **In the corpus:** 166 of 6,702 files change in the wording of these
    two warnings only, no number and nothing else: 164 in
    `input.unread_content` (126 Word, 35 PowerPoint, 5 Excel; of the
    274 files with it, the rest name single pieces of one kind, which
    read as before) and 2 in `input.active_content`.

- **PowerPoint: an action on a layout or a master counts**, once for it
  however many slides show it, in `input.active_content`: an action
  that starts a program, opens a file or runs a macro on a layout, a
  slide master, the notes master or the handout master, as go-fast-msbin
  counts a `.ppt` file's masters'. Before, only slides and notes pages
  were counted.
  - **In the corpus:** no file changes.

- **The reading order of shapes is go-fast-core's package `order`**,
  moved there from this library's `internal/order` so that go-fast-msbin
  sorts the shapes of a `.ppt` file the same way: slides, notes pages
  and Visio pages. The behaviour is the same; this library's copy is
  gone. In the corpus no file changes, byte for byte.

- **A table is one block however large: go-fast is not a chunker**
  (Andrew, 2026-12-01; go-fast-core README, Series conventions). An
  Excel region of more than about a million cells (2^20) was written as
  several tables, each a run of its rows, the later ones `Continued`;
  it is now one table, with its header rows, name and role once. What
  bounds it are the bounds that were there: `Extractor.MaxCells` (20
  million by default), `Limits.MaxTextBytes` and the rows and columns of
  a sheet, which cut it off with `limit.exceeded`, keeping the rows that
  fit as one block; nothing continues it. Reading a sheet in bands
  (`File.Rows`) is unchanged: a table cut at the end of a band the
  caller chose continues in the next band, marked `Continued`, the only
  pieces of a table there are. Sparse regions given as tables of one
  row (`table.region_split`) are unchanged.
  - **Cost:** the same table cells are held as before, in one block
    instead of several. On the three corpus workbooks this changes, the
    time and peak memory of a whole extraction (one worker, five runs)
    are the same within noise: 0.79 s and 347 MB, 0.52 s and about 200
    MB, 0.94 s and 1,060 MB, before and after.
  - **In the corpus:** 3 of 6,702 files change, each from 3 tables to 1
    and no block `Continued` (two GOV.UK workbooks and Tika's
    `testRecordSizeExceeded.xlsx`); no other file has a region that
    large, and no file now has a `Continued` block.

- go-fast-core v0.1.33 is required, for `Image.Href` and
  `ExternalReferenceMessage`. On its own the new version changes no
  file of the corpus.

- **PowerPoint: a link to another presentation is an action that opens a
  file.** A link or a shape whose action is `ppaction://hlinkpres` opens
  another presentation at one of its slides, in the program that opens
  it, which may run what it holds: it is counted in
  `input.active_content` with the actions that open a file, in the same
  message, as go-fast-msbin counts it in a `.ppt` file. On text its
  address is still given as a link's; a picture that carries it is not
  a link (no `Image.Href`). Before, it was a plain link.
  - **In the corpus:** 1 of 6,702 files changes, only in this count:
    python-pptx's `act-props.pptm` from 3 actions to 4.

- **PowerPoint: an action that starts a program, opens a file or runs a
  macro counts once for each link**, not for each run of text that
  carries it, as go-fast-msbin counts the links of a `.ppt` file and as
  core counts places: runs one after another in a text body, across
  paragraphs too, with the same action and relationship are one link,
  however many runs it is written in; a run without it, or with
  another, ends it. A shape's actions, on a click and on the mouse
  passing over it, are one (before, two).
  - **In the corpus:** 1 of 6,702 files changes, only in this count:
    POI's `PPTWithAttachments.pptm` from 13 to 2, its two links to files
    being written in 7 and 6 runs.

- **PowerPoint: a slide-number field of the notes master shows each
  slide's number.** The notes master's header, footer and own text are
  given after each slide's notes; a slide-number field in them now shows
  that slide's number, as the slide's own notes page shows it and as
  go-fast-msbin fills it in a `.ppt` file. Before, it showed the text
  the file saved with it (`‹#›`) on every slide. The notes master is
  still read once; the number is put in for each slide, and spans after
  it move with it. The handout master's field keeps the saved text.
  - **In the corpus:** no file changes: no notes master of the corpus
    has a slide-number field outside its number placeholder, which is
    not read (PowerPoint fills it in when it prints).

- **PowerPoint: pictures, objects, charts, SmartArt diagrams and clips on
  the notes master are counted** in `input.unread_content`, with the
  kinds of a notes page's ("picture in speaker notes", "object in
  speaker notes", …), once for the notes master however many notes
  pages it is behind. The notes master is read with the first notes
  page, so a presentation without notes does not count it. Before,
  they were counted nowhere.
  - **In the corpus:** 4 of 6,702 files change, only in this warning:
    3 gain "picture in speaker notes" (two LibreOffice tests with 2
    logos on the notes master, a python-pptx file with 1), and one goes
    from "1 object in speaker notes" to that and 1 picture.

- **A relationship outside the file with no target is not counted** in
  `input.external_reference`, in any format: one whose `Target` is
  empty or missing refers to nothing. Before, it counted as a place
  like any other.
  - **In the corpus:** 2 of 6,702 files change, only in this count, from
    1 to none: POI's `64450.xlsx` and a fuzzed copy of it, whose pivot
    cache definition has an `externalLinkPath` relationship with no
    `Id` and no `Target`; their caches' source is a sheet of the
    workbook. (They had gained the count with the pivot caches, above,
    which is not released.)

- **A picture that is a link says where it links to** (`Image.Href`,
  new in go-fast-core v0.1.33), whether or not `Options.Spans` is set:
  it is a field of the image, not a span, as go-fast-rtf gives it. The
  rule is decided in one place (`internal/media.Links`), for the series
  to settle. `Markdown()` writes the link around the picture. Before,
  the link was lost.
  - **Word:** a picture with a link of its own (`a:hlinkClick` of
    `wp:docPr` or of the picture's or shape's `cNvPr`, a VML shape's
    `href`), else the `w:hyperlink` (`#name` for a bookmark) or the
    `HYPERLINK` field whose result it is in.
  - **PowerPoint, Excel:** a picture with a click link (`a:hlinkClick`
    of its `cNvPr`), on a layout or master too, given on every slide
    that shows it. An action that starts a program, opens a file or
    runs a macro is not a link and stays in `input.active_content`.
    Excel writes a place in the workbook as `#Sheet2!A1`, which is
    given as written.
  - **Visio:** a picture shape with a link: the shape's (its default
    link, else its first, the place in the target after `#`).
  - **Cost:** the address counts against `Limits.MaxTextBytes` as a
    link's does, each time it is written (on every slide a master's
    picture is repeated on).
  - **In the corpus:** 73 pictures in 23 of 6,702 files gain a link (44
    in 13 Word files, 17 in 4 PowerPoint files, 12 in 6 Excel files,
    among them a LibreOffice test of a picture's link in each format);
    nothing else changes.

- **`input.external_reference` is worded by core**
  (`ExternalReferenceMessage`), as in every go-fast library: "3
  references to files or addresses outside the document; nothing was
  fetched" ("1 reference to a file or address …" for one). Before, each
  format had its own words: Word "3, not counting hyperlinks; …",
  PowerPoint "3 links to pictures, media or files outside the
  presentation; …", Excel "3 links to other workbooks or files; …",
  Visio "3 links to pictures, data or files outside the drawing; …".
  Those named what a reference may be, not what the file's are, so the
  message names no kinds. The number is unchanged.
  - **In the corpus:** the 263 of 6,702 files that have the warning
    (143 Word, 90 Excel, 30 PowerPoint) change in its wording only; no
    number changes and no other file changes.

- **Excel: a pivot cache whose source is outside the file counts in
  `input.external_reference`**, once per cache, as a reference of the
  workbook as a whole by core's rule. Before, nothing was counted.
  - **Counted:** a source in another workbook, named by a relationship
    of the cache's definition (`worksheetSource`, or the `rangeSet`s of
    a consolidation, once however many); a source drawn from a
    connection (`connectionId`) to a database, an OLAP cube, a web page
    or a file, judged by the workbook's connections (`connections.xml`),
    one it does not list counting; and, as in every part read, a
    relationship outside the file that a definition has and nothing in
    it names.
  - **Not counted:** a connection to the workbook's own data model, to a
    range of it, or to a query it holds (Power Query, `$Workbook$`). The
    connections of a binary workbook are records that are not read: its
    caches drawn from one count only where it lists no connections. Nor
    does a relationship with no target (see below).
  - **In the corpus:** 25 of 6,744 files change, only in this count: 19
    gain it from connections (OLAP and relational test files of the Open
    XML SDK, 1 to 6 caches each), 6 from another workbook (among them
    both copies of `column-style-autofilter.xlsx`, 5 caches each; two
    ClosedXML files with a cache from a connection too, 2 each; one,
    with a link to a workbook already counted, goes from 1 to 2).

- **PowerPoint: an action that opens a file is active content.** A
  link or a shape whose action is `ppaction://hlinkfile` opens the file
  in the program that opens its kind, which may run what it holds: it
  is counted in `input.active_content` with the actions that start a
  program or run a macro, as core lists "an action that starts a
  program or opens a file" there. Severity info, as before; the message
  names it: "3 actions that start a program, open a file or run a
  macro; none was run". On text the file's address is still given as a
  link's. Before, it was read as a plain hyperlink and raised nothing.
  Each link that carries one counts once (see below).
  - **In the corpus:** 5 of 6,744 files change, only in this warning:
    3 gain the action that opens a file (one goes from none to 2, its
    two linked texts, written in 13 runs, counting once each; one from
    none to 1; one from 2 to 3), and 2 change only in the wording of
    the message.

- **PowerPoint: speaker notes are the text of every shape of the notes
  page**, as go-fast-msbin reads the notes of a `.ppt` file, by one
  definition: speaker notes are text with its formatting. Before, only
  the body placeholder was read, and the text of other placeholders
  and of text boxes was dropped without a word.
  - **Read:** the text of every shape, placeholders and text boxes, in
    groups too, as `note` blocks of type `speaker`, in the order the
    shapes of a slide are read in (a placeholder with no place of its
    own takes the notes master's); its formatting, and its links, whose
    addresses are read from the notes page's relationships only when a
    run has a link and spans are asked for; tables, as `table` blocks
    with the name of their frame, as on a slide. A slide-number field
    shows the slide's number. The page's own header and footer follow
    the notes, as the notes master's do; before, they were among the
    notes, in the order of the file.
  - **Not read:** the frame of the picture of the slide, and the date
    and page-number placeholders, which PowerPoint fills in when it
    prints (as before). Pictures, charts, SmartArt diagrams, objects
    and sound or video clips on a notes page are now counted in
    `input.unread_content` ("picture in speaker notes", "chart in
    speaker notes", "SmartArt diagram in speaker notes", "object in
    speaker notes", "audio or video clip in speaker notes"); before,
    nothing said they were there. Nothing on a notes page is counted
    in `input.external_reference`, as before.
  - **Cost:** the generated presentation of 1,500 slides with notes
    reads with 211,745 to 211,758 allocations over runs (211,740 to
    211,751 before), in the same time (38 to 42 ms on one worker, as
    before).
  - **In the corpus:** 6 of 6,744 files change, all PowerPoint. 24
    notes pages of 5 files gain notes: 23 a text box holding the
    slide's number (presentations converted from `.ppt`), one a table
    and a WordArt text, with an object counted as not read. In one
    file the notes page's own header and footer move after its note.

- go-fast-core v0.1.32 is required. A Word field's type is read by its
  package `fieldcode`, which go-fast-msbin and go-fast-rtf use too, in
  place of this library's own splitter: the same field gives the same
  warnings in `.docx`, `.doc` and `.rtf`.
  - **What differs:** the type ends at a backslash or a quote as well
    as at white space, so `INCLUDETEXT"a.docx"` and
    `INCLUDEPICTURE\d "logo.png"` are counted, where before their first
    word ran on and matched nothing; a word only partly quoted
    (`IN"CLUDE"`) is no longer read as one. A first word longer than 64
    bytes is not a type (before 16; no type counted is longer than 14,
    so nothing changes there).
  - **In the corpus:** no file changes.

- **`input.external_reference` counts places, not relationships**, by
  the rule every go-fast library now follows: the number is how many
  places in the file refer outside it, each picture, object, field or
  action that does, and each reference of the file itself (an attached
  template, a mail merge's data source, a link to another workbook)
  once. The same address used in two places counts twice, as
  go-fast-msbin counts a `.doc` whose linked picture is shown twice.
  - **How:** each element of a part that names a relationship outside
    the package, hyperlinks apart, is one place: a picture (`a:blip`,
    `v:imagedata`), an OLE object, a sound or video clip on a slide
    (its two references, `a:videoFile` and `p14:media`, one), a Visio
    shape's foreign data. The two forms of alternate content are one
    place. A relationship that nothing read names counts once. A Word
    field whose result is a linked picture or object stays one place
    with it.
  - **In the corpus:** 1 of 6,742 files changes, from 1 to 2: a slide
    that shows one linked picture twice. Nothing else in the output
    changes.

- **`input.external_reference` counts in every part that is read**, as
  go-fast-msbin counts a linked picture wherever it is. Before, Word
  counted only the body and the settings, PowerPoint the presentation
  and the slides, Excel the workbook, Visio the pages that are parts.
  - **Now also:** Word's headers, footers, footnotes, endnotes and
    comments; PowerPoint's layouts, masters, notes master and handout
    master once each, however many slides show them; each Excel sheet read and its drawings (pictures linked to a
    file, an object linked to one); Visio's background pages and the
    masters of a drawing, once each; and in all four the charts and
    SmartArt diagrams read, among them a chart linked to a workbook
    outside the file (`c:externalData`).
  - **Not counted: speaker notes**, which are text with its formatting
    (current PowerPoint lets a user put nothing else in them), in
    `.pptx` as in `.ppt`. A notes page's relationships are not read;
    the generated presentation of 1,500 slides, each with notes, reads
    in the same time and allocations as before this change.
  - **In the corpus:** 43 of 6,742 files change, only in this count
    (18 Word, 15 PowerPoint, 10 Excel; no Visio file of the corpus has
    such a reference); 41 gain the warning. 31 have charts linked to a
    workbook outside, 8 pictures linked from Excel drawings, 2 a Word
    header whose linked picture was not counted, 2 Excel sheets with
    references of their own.

- **`input.external_reference` counts each element that names a
  reference outside the file**, where it is read, in the places that
  were still counted once per relationship: an object on a sheet
  (`oleObject`, its two forms of alternate content one place), the
  sheet's background picture, a picture that fills a PowerPoint shape,
  group, table cell or background, a Word subdocument (`w:subDoc`), a
  VML fill (`v:fill`, in a shape or the page's background), the
  workbook of a chart (`c:externalData`) and a picture that fills a
  part of a chart or a node of a SmartArt diagram. The same address
  used twice counts twice. A relationship nothing read names still
  counts once. An action that opens a file (`ppaction://hlinkfile`)
  is not counted here (it is active content: see below). What
  is not read is not counted, and the README says so: Excel's legacy
  VML drawings, Word's glossary, the frames of `webSettings`, the
  charts of PowerPoint layouts.
  - **In the corpus:** no file changes; none uses one such address in
    two places.

- **Word: the picture of a shape comes before its text.** A shape that
  shows a picture and holds text (a VML shape with `v:imagedata` and a
  `v:textbox`, a DrawingML shape filled with a picture with a text box)
  gives the picture first, then the text, as go-fast-odf gives a
  frame's; before, the text came first. The picture stands where its
  shape begins, so in a group of shapes it keeps its place among them,
  where before it came after the text of the whole group. Excel's
  shapes and Visio's already gave the picture first; PowerPoint gives
  no picture for a shape's fill.
  - **In the corpus:** 4 of 6,744 files change order, all Word: 2
    text boxes filled with a picture, 2 drawings whose picture is
    beside text boxes in a group or canvas. Nothing else changes.

### Added

- **Word: signature lines.** The suggested signer's name, title and
  e-mail and the instructions to the signer of a signature line
  (`o:signatureline`) are `note` blocks of type `attribute`, one per
  value, `Attrs["attribute"]` naming the attribute
  (`o:suggestedsigner`, `o:suggestedsigner2`, `o:suggestedsigneremail`,
  `o:signinginstructions`), after the line's picture, with no display
  reason, also with `ImagesNone`: as go-fast-odf gives LibreOffice's
  `loext:signatureline`. The other attributes are flags, identifiers,
  the provider's address and its additional XML, and are not given.
  Excel keeps its signature lines in legacy VML drawings, which are not
  read; PowerPoint has none.
  - **In the corpus:** 2 of 6,744 files gain notes (3 and 4), and
    nothing else changes.

- **PowerPoint: a table has the name of its frame** in
  `Attrs["name"]` (`p:nvGraphicFramePr/p:cNvPr/@name`, "Table 3"), as
  a chart on a slide has, and as go-fast-odf names a table in a frame.
  Held to the length of a name, it is not charged to the text budget,
  as the name of a sheet's table is not. Word and Excel have no table
  in a drawing (`a:tbl`). In the corpus 522 tables of 151 presentations
  gain a name.

- **Word: fields that refer outside the document or run something are
  counted**, as go-fast-rtf and go-fast-msbin count them in `.rtf` and
  `.doc` files, so that one document raises the same warnings in the
  three formats.
  - **`input.external_reference`:** the fields that bring in a file,
    `INCLUDEPICTURE`, `INCLUDETEXT`, `INCLUDE`, `LINK` and `IMPORT`.
    Before, only relationships to files outside were counted. A linked
    picture that is the result of an `INCLUDEPICTURE` field, and a
    `LINK` field whose object is itself a linked object, are counted
    once. The message is as before.
  - **`input.active_content`:** a `DDE` or `DDEAUTO` field, severity
    info, in go-fast-msbin's words: "1 DDE field, which asks another
    program for data; none was run". A VBA project keeps its own
    warning of that code.
  - **Where:** by the first word of a field's code, whatever its case,
    in fields written in pieces (`w:fldChar`, `w:instrText`) or in one
    (`w:fldSimple`), in the body, headers, footers, footnotes, endnotes
    and comments, a field in another's code too. Nothing is fetched or
    run.
  - **In the corpus:** 3 of 6,744 files change, only in
    `input.external_reference`: two gain it (2 and 4 fields), and one
    goes from 2 to 3. That one has two linked pictures and two
    `INCLUDEPICTURE` fields: one field has a linked picture as its
    result and is counted once with it; the other has no result and is
    counted on its own. No file of the corpus has a `DDE` field.

- **Content that is not read is counted in `input.unread_content`**, in
  four more kinds. Nothing else in the output changes.
  - **Charts, in all three formats:** text boxes drawn on a chart
    (`c:userShapes`), "text box drawn on a chart", and data labels with
    text of their own (`c:dLbl` with `c:tx/c:rich`), "chart data label
    with its own text"; each only if its text is more than spaces.
  - **Word:** the building blocks of the glossary document that hold
    text. The placeholders of content controls (gallery `placeholder`:
    the text a control shows while it is empty, which the body has while
    the control shows it) are "placeholder of a content control"; the
    others (AutoText, cover pages, headers and footers) are "building
    block of the glossary document". A Word document now has this
    warning, as the other formats had.
  - **PowerPoint:** the lists of programmable tags that add-ins and
    macros store (`p:tagLst`, a part each), "programmable tag list",
    every one the file holds, once, whichever slides are read.
  - **To count them, two parts are now opened:** the glossary document
    and the shapes drawn on a chart. One of either that is damaged is
    named in `input.stream_damaged`; three fuzzed or damaged Word files
    of the corpus now say so of their glossary.
  - **In the corpus:** 247 of 6,742 files gain the warning. By kind:
    glossary building blocks in 187 files (8,710 blocks: 8,577
    placeholders of content controls in 184 files, 133 others in 18),
    tag lists in 30 (132), data labels in 24 (107), text boxes on charts
    in 10 (29).

## [0.7.6] - 2026-11-30

### Fixed

- **PowerPoint and Visio: a comment attached to a shape follows that
  shape** (go-fast-core's rule 9).
  - **PowerPoint:** a threaded comment anchored to a shape or group
    (`ac:deMkLst`) follows its blocks. One anchored to a range of a
    shape's text (`ac:txMkLst`) follows the block holding the range's
    first character.
  - **Text positions are counted as PowerPoint counts them:** in UTF-16
    units, with each line break and paragraph end one character.
    - An equation counts built up: its characters, plus a start, a
      separator between arguments and an end for each structure.
    - This is checked against a PowerPoint 365 deck (docx4j's
      `loadAndSave.pptx`). The length and hash PowerPoint stored for a
      commented shape's text, which holds an equation, come out exactly.
  - **Visio:** a comment on a shape (`ShapeID`) follows the shape's
    blocks; for a group, also those of the shapes it holds.
  - **Unchanged:** an older PowerPoint comment, placed at a point of the
    slide, a comment on the page or anchored to nothing, and one whose
    shape gives no block still come after the content.
  - **Order only:** one corpus file changes, `modern-comments.pptx`,
    whose thread on the title now follows it.

- **Excel: a comment or a drop-down list on a cell of a table follows
  that table directly.**
  - **Before:** a note was placed at its own cell, so a block whose first
    cell came earlier came between the table and the note. That was
    usually a table beside it starting on a row above the note.
  - **Now** the table's notes follow it in the order of their cells, as
    go-fast-core's rules 8 and 9 ask. In a table split by rows, a note
    follows the piece holding its row.
  - A note outside every table stays at its cell, and `loc.range` is
    unchanged.
  - **Order only:** no block's content changes. On the corpus, 18 of
    7,700 files change, 25 of 1,980 Common Crawl files and 3 of 42
    Office 2003 XML files.

## [0.7.5] - 2026-11-30

### Changed

- go-fast-core v0.1.31 is required.
  - An Office 2003 custom property is named by its element, and the
    scanner now gives a start tag the whole name. A name of up to 4,096
    bytes is kept whole, as the README says; before, one over 1,024
    bytes was cut there with no warning. A longer one is cut at 4,096
    bytes, with the `limit.exceeded` warning.
  - Spans are moved, joined and trimmed by core's functions, and a
    reason that holds for a whole block is set by core's
    `Block.SetDisplayWhole`, which takes it off the block's spans and
    table regions, wherever ooxml declares one: pictures, thematic
    breaks, charts, diagrams, slide tables, headers and footers, text
    boxes in cells, validation notes, Visio text. No span outside Word
    carries such a reason today. These two changes leave every file of
    the test corpora as 0.7.4 read it, with spans or without.
  - Spans follow core's rule for white space. A style or a link covers
    no white space at its ends, as `unicode.IsSpace` reads it, the
    no-break space and the other Unicode spaces included. A span with
    display reasons (hidden, no ink) covers the white space the file
    writes inside it, and the white space that would be left at the
    end of its block once it is gone, so that taking the hidden text
    out leaves the text the file shows. No text changes. With spans,
    201 of the 7,700 files of `testdata/corpus` and 616 of the 1,980 of
    the Common Crawl batch change, all where a style or link span ended
    in white space: Word's spans (in documents of their own, and
    embedded in one presentation), and in the slides of 4 presentations
    a no-break space. No display span changes in either.
- The text of DrawingML paragraphs (slides, notes, comments, slide
  tables, text boxes in sheets) is built by core's `blocktext`, as in
  the other go-fast libraries, by its rules:
  - Spaces just before a line break (`a:br`) are dropped.
  - A span covers no white space at its ends, and a span over white
    space only is dropped.
  - Two spans that say the same (style, link, display reasons) with
    only white space between them, line breaks included, are one.

  In `testdata/corpus`, 25 of 7,700 files change in their text, all by
  the first rule, and 57 with spans; in the Common Crawl batch, 20 of
  1,980 files change in their text, again all by the first rule, and
  46 with spans.
- The text of Word paragraphs (the body, tables, headers and footers,
  notes, comments, text boxes, tracked deletions) is built by core's
  `blocktext`, as in the other go-fast libraries, by its rules:
  - Spaces just before a line break (`w:br`) are dropped, unless the
    break is hidden and they are not: then they are kept, and the line
    feed is hidden with the break, as 0.7.4 read it.
  - A style or link span covers no white space at its ends, and a span
    over white space only is dropped; a hidden or no-ink span covers
    the white space the file writes inside it, and the white space
    that would be left at the end of its paragraph once it is gone.
  - Two spans that say the same with only white space between them,
    line breaks included, are one.

  In `testdata/corpus`, 37 of 7,700 files change in their text and 84
  with spans; in the Common Crawl batch, 140 of 1,980 and 307; of the
  42 Office 2003 XML files, 1 with spans only. Every text change is the
  first rule, in 796 paragraphs. One is a footer whose lines are joined
  into one: "Convocatoria  Proyectos" becomes "Convocatoria Proyectos".
- The text of Visio shapes is built by core's `blocktext`, as in the
  other go-fast libraries, by its rules: a span covers no white space at
  its ends, a span over white space only is dropped, two spans that say
  the same with only white space between them are one, and a display
  reason that covers all of a paragraph is the paragraph's, not a span's.
  No Visio file of the test corpora changes in its text. With spans, a
  style span no longer ends in white space in 2 Visio files of
  `testdata/corpus`, 1 of the 26 dev files and 1 of the 12 held-out
  files.
- A footnote or endnote whose reference mark stands in hidden text is no
  longer declared hidden. The run hides the reference, not the note: the
  note's text is in a part of its own, with formatting of its own. This
  is how go-fast-msbin reads it. A text box or picture in a hidden run is
  still hidden with it, since the run holds it. No file of the test
  corpora changes.
- A Word table written as lines (a header or footer laid out as a table,
  a table in a footnote, endnote or comment, a table in a table's cell)
  is written by core's `blocktext.Lines.AddTable`, as in the other
  go-fast libraries: rows on lines, cells separated by tabs.
  - A tab or carriage return inside a cell is now a space, so that each
    tab separates two cells: "Página:\t1" in a header cell is now
    "Página: 1". A table in a cell of a table that is itself written as
    lines therefore loses its tabs to spaces.
  - A table among a note's paragraphs is no longer trimmed on its own:
    an empty first cell keeps its tab, so the columns stay in place, and
    a row of empty cells stays as a line of tabs.
  - A hidden cell is still marked as before, on its text.

  In `testdata/corpus`, 12 of 7,700 files change: 2 footers and 8
  tables in cells by the first rule, 2 footnotes by the second. In the
  Common Crawl batch, 17 of 1,980: 15 headers and 2 tables in cells, by
  the first rule. No other set changes, with spans or without.

### Fixed

- A footnote or endnote that a Word header or footer refers to is a
  footnote block with its marker after the header or footer, as in the
  body. Before, it was another header or footer block holding the note's
  text, without its marker. The body's notes are numbered first, in its
  order, as before. No file of the test corpora has one.
- A Word table row the file hides with its own switch (`w:hidden` in the
  row's `w:trPr`, ECMA-376 17.4.20) is declared hidden, whatever its
  cells hold: a `table.display` region over the row, and the reason
  `hidden` on the table. Each hidden row is a region of its own, as each
  hidden cell is, and a table whose every row is hidden is hidden whole.
  A row of a table written as text (a grid far larger than its cells) is
  a hidden paragraph. Before, the switch was not read and the row came
  out shown. Only the row's own `w:trPr` counts: a table style's is
  ignored, as Word ignores it, and so is `w:trPrChange`, the row's
  former properties. A row hidden only by its cells' text is as before:
  its cells are hidden, and the row still stands. In a footnote,
  endnote, comment, header or footer, the hidden row covers its line
  break, so taking it out leaves no empty line. In `testdata/corpus` 1
  of 7,700 files changes, and in the Common Crawl batch 1 of 1,980; no
  other set changes, with spans or without.
- The README said that in every table, cells with the same reasons side
  by side or one under another make one region. That holds for Excel's
  cells, hidden rows and hidden columns, and for Visio's invisible rows;
  in Word and PowerPoint each cell with a reason is a region of its own,
  and so is each hidden Word row. The README now says which is which.
  Nothing in the output changes.
- Text a tracked change removed is a note that keeps what its runs say:
  their formatting and links, with spans, and what the file hides of it.
  A removal hidden whole is a note hidden whole, and one hidden in part
  has a span over that part. Before, the note was plain text, hidden or
  not. With spans, removed text gains formatting or link spans in 17
  files of `testdata/corpus` and 1 of the Common Crawl batch; no removed
  text of the corpora is hidden.
- A footnote, endnote or comment was its blocks joined as lines, other
  notes included. Text a tracked change removed in it and a field's code
  were lines of its text, as if they were what the note says, and a
  picture in it was dropped. They are now blocks of their own after it,
  as in a header. In `testdata/corpus` this changes 27 files (32 field
  codes, 5 removals and 16 pictures now blocks of their own) and in the
  Common Crawl batch 3 (3 field codes). In 2 files whose comments hold
  only pictures, the body part is now `part.image_only`, no longer
  `part.no_text`.
- In a Word drawing, an element the file hides hides what it holds, and
  only that: a VML group or shape whose style says `visibility:hidden`,
  and a shape, group or picture of a drawing group whose `cNvPr` says
  `hidden`. Before, a hidden VML group and a hidden shape in a drawing
  group were not seen, and a hidden VML shape hid every shape of its
  drawing. No file of the test corpora changes.
- A note, comment, header or footer of several paragraphs, and a
  PowerPoint title of several, is one block with a line per paragraph.
  A paragraph hidden whole, or drawn with no ink, was marked without the
  line break that sets it apart, so taking the hidden text out left an
  empty line: a comment "One." / hidden "Two." / "Three." gave
  "One.\n\nThree.". The line break now goes with it, as core's
  `blocktext.Lines` joins lines, and so does a list label written in
  front of such a paragraph. No file of the test corpora changes.
- Ruby (`w:ruby`, a pronunciation guide set above text, as in
  Japanese): the guide is written after its base text, in full-width
  parentheses, but its spans were left where the guide had been read,
  over the base text. A bold or hidden guide made the base text bold or
  hidden. The guide's spans now go with it. A ruby in a tracked
  deletion is read as the deletion's other runs are: its text, in
  `w:delText`, went missing from the deletion's note, and a span of it
  could be left over the text after the deletion.

## [0.7.4] - 2026-11-28

### Changed

- go-fast-core v0.1.18 is required.
  - Its XML scanner hands on names as valid UTF-8 too, those of
    elements, attributes and processing instructions, with each byte
    that is not part of a character read as U+FFFD. These bytes are
    counted in the `text.unmapped_glyphs` warning of bytes that are not
    valid UTF-8, an element's name once, at its start tag, wherever the
    markup is read, also markup whose text does not reach the output.
    Where such a name reaches the output, as an Office 2003 custom
    property's, it reads as before, each such byte U+FFFD. No file of
    the test corpora has such a byte in a name: their output is
    unchanged.

## [0.7.3] - 2026-11-28

### Added

- A byte of XML in UTF-8 that is not part of a character, read as
  U+FFFD, is counted: the document carries a `text.unmapped_glyphs`
  warning, "N byte sequences are not valid UTF-8 and are read as
  U+FFFD", beside the one for character references. The bytes counted
  are those of the text and attribute values read. Before, nothing said
  so. No file of the test corpora has such a byte where it is counted.

### Changed

- go-fast-core v0.1.17 is required.
  - What protects an encrypted file is read by its `envelope` package. A
    file under rights management that shows it only by a licence stream
    named `EUL-...` beside its transform, as the .NET packaging classes
    write it, is now refused as one under rights management; before, it
    was refused as encrypted in a way not stated, or tried as one
    protected with a password.
  - Its XML scanner hands on text and attribute values as valid UTF-8,
    with each byte that is not part of a character read as U+FFFD, and
    this library's own checks on them are gone. In formula text, a run of
    such bytes is now one U+FFFD for each byte, where it was one for the
    run; in a list label longer than 64 bytes, such bytes are U+FFFD,
    where they were dropped. No file of the test corpora has such bytes
    where this shows: their output is unchanged.

## [0.7.2] - 2026-11-27

### Changed

- go-fast-core v0.1.15 is required. VBA projects are read with its
  `vba.ReadBytes`, which now says when the compound file was damaged
  even if the project then cannot be read; the output is unchanged.

## [0.7.1] - 2026-11-27

### Added

- A character reference to no character XML allows (`&#0;`, a surrogate,
  a number past U+10FFFF), read as U+FFFD, is counted: the document
  carries a `text.unmapped_glyphs` warning, "N character references name
  no character (&#0;, a surrogate or a number past U+10FFFF) and are read
  as U+FFFD". Before, nothing said so.

### Changed

- go-fast-core v0.1.14 is required. Its XML scanner takes fewer
  instructions in the reading this library uses.

## [0.7.0] - 2026-11-27

### Changed

- go-fast-core v0.1.13 is required. The readers this library shared with
  others now live in go-fast-core once (its README, "Shared readers"),
  and this library uses them: `clean`, `symbol`, `label` and `hidden`.
- Names and labels that reach the output (authors, names of sheets,
  shapes, tables and files, defined names, document variables, custom
  property names, a cell's stored value) are kept to 4 KiB (was 1,024
  bytes), the bound all the go-fast libraries share; the `limit.exceeded`
  messages say so. A cut never splits a character, so it no longer leaves
  U+FFFD at the end of a name.
- The XML scanner is go-fast-core's `xmlscan`, which decodes through
  go-fast-core's `charset`. XML may declare any encoding of the WHATWG
  Encoding Standard (was: UTF-8, UTF-16, ISO 8859-1 and 8859-15, the
  Windows code pages, Shift JIS, GBK, EUC-KR, Big5 and Mac Roman), and
  decodes as that standard does: ISO 8859-1 is Windows-1252, a byte a
  Windows code page leaves undefined is the C1 control of the same value,
  Mac Roman is Apple's table, and a broken double-byte pair keeps its
  second byte if that is ASCII. A document type declaration that declares
  nothing (no internal subset) is passed over; any other is refused as
  before.
- The package container is go-fast-core's `opc`; what is Office's own
  (which part is the document, Flat OPC, a Visio package without content
  types) stays here, on top of it. A part stored as interleaved pieces
  (`part/[0].piece` to `part/[n].last.piece`, ECMA-376 Part 2) is read as
  one part.
- Compound files (the container of an encrypted package, and of a VBA
  project) are read by go-fast-core's `cfb`, and VBA projects by its
  `vba`. A compound file damaged in a way that can be read past (a wrong
  byte-order mark, a directory chain that breaks, a damaged short-stream
  container) is read, with an `input.repaired` warning: on the document
  for an encrypted file, on the stored part for a VBA project. A compound
  file may have 262,144 entries (was 65,536). The source of a VBA project
  is decoded as the WHATWG Encoding Standard decodes its code page: a byte
  a Windows code page leaves undefined is the C1 control of the same value
  (was U+FFFD), Mac Roman is Apple's table, and more code pages are known.

## [0.6.0] - 2026-11-26

### Added

- Visio drawings: `.vsdx`, `.vsdm`, templates (`.vstx`, `.vstm`) and
  stencils (`.vssx`, `.vssm`), all reported as format `vsdx` with the
  media type of their kind. One part of kind `page` per foreground page,
  with the page's size; each shape's text as paragraphs or list items,
  with its box on the page, in reading order; text, field values and
  formats a shape takes from its master; pictures, links (with
  `Options.Spans`), comments and embedded objects; the text of background
  pages as headers and footers on the pages in front of them, and
  background pages behind no page as parts of their own; macros in the
  stored part. `hidden` for text a shape hides and for shapes on layers
  all switched off, `no_ink` for fully transparent text. A Visio package
  with no table of content types is read by its relationships, with
  `input.repaired`. The command reads the six extensions from a directory.
- Visio shape data: each shape's Shape Data items, its master's first, as
  a table after its text (`stored` `shape_data`, `name` the shape's
  name), label and value as saved; a row with no label is named by the
  row, an item with no value is kept empty, and an invisible item is a
  hidden row. Data recordsets, the copy a drawing keeps of the outside
  data it links to, as tables in the stored part (`stored`
  `linked_data`). A stencil's masters are parts after its pages, each
  with its prompt first; a master the stencil hides is a hidden part.
  `Extractor.MaxCells` bounds the cells of both kinds of table.

### Changed

- go-fast-core v0.1.10 is required, for the stored kinds `shape_data` and
  `linked_data`.
- A package that holds no document of a kind this library reads is
  refused with "no Word, Excel, PowerPoint or Visio document" (it said "no
  Word, Excel or PowerPoint document").

## [0.5.3] - 2026-11-25

### Changed

- go-fast-core v0.1.9 is required: its number-format engine writes a whole
  number through a plain format (`#,##0`, `0.00`) faster. No cell changes.

## [0.5.2] - 2026-11-25

### Changed

- The reader of a sheet remembers what the number formats made of the
  sheet's recent numbers (go-fast-core's `numfmt.Cache`, 256 of them), and
  copies it when a number comes back. go-fast-core v0.1.8 is required. No
  cell changes.

## [0.5.1] - 2026-11-24

### Changed

- The number-format engine and its table of what LibreOffice displays are
  go-fast-core's (package `numfmt`); go-fast-core v0.1.7 is required. The
  engine is the same: no cell changes.

## [0.5.0] - 2026-11-24

### Added

- **Flat OPC**: a Word, Excel or PowerPoint package saved as one XML file
  (root `pkg:package`; Word's "Word XML Document", PowerPoint's
  "PowerPoint XML Presentation") is read as the package it stands for and
  gives the same document, with `metadata.extra["packaging"]`
  `flat_opc`; `Source.Format` is `docx`, `xlsx` or `pptx`. Checked on
  every file of the corpus and the soak set written as Flat OPC (6,502
  files, the same document each).
- **SpreadsheetML 2003** (Excel 2002 and 2003's "XML Spreadsheet", root
  `Workbook`): `Source.Format` `spreadsheetml`, MIME
  `application/vnd.ms-spreadsheetml`. Read into the same sheets as `.xlsx`
  (number formats, including Excel's named ones; dates; cell types;
  merged cells; hidden rows, columns and sheets; comments; links;
  drop-down lists; defined names; R1C1 formulas given in A1 with
  `Options.Cells`; document properties), and `File.Sheets` and
  `File.Rows` work on it. Every corpus workbook written as SpreadsheetML
  2003 shows the cells its `.xlsx` shows (1,776 workbooks).
- **WordprocessingML 2003** (Word 2003's "XML Document", root
  `w:wordDocument`): `Source.Format` `wordml`, MIME
  `application/vnd.ms-wordml`. Translated into the parts of the `.docx` it
  corresponds to and read by the Word reader: headings, lists with their
  labels, tables, footnotes, endnotes, comments, tracked changes, headers
  and footers, links, fields, hidden text, pictures, document properties.
- **More encodings** are read in every format: ISO 8859-15, the Windows
  code pages 1250 to 1258 and 874, Shift JIS, GBK, EUC-KR and Big5. Before,
  a part declaring one was refused (`ErrEncoding`).
- `Extractor.Formats` lists `spreadsheetml` and `wordml`.
- The command reads the `.xml` files of a directory that are Office files
  saved as XML, told by their root element, and passes over the others.

### Changed

- **XML that is not one of the formats read is refused with
  `ErrUnsupported`**, naming its root, where any input that was not a zip
  archive was `ErrMalformed`. Input that is neither a zip archive nor XML
  is `ErrMalformed` as before.

## [0.4.0] - 2026-11-24

### Changed

- **Parts are inflated by go-fast-core's decompressor** (`inflate`,
  go-fast-pdf's, moved to core), which takes about half the time of
  `compress/flate` and gives the same bytes; `archive/zip` still checks
  each part's CRC-32. Requires go-fast-core v0.1.5. On the batch
  benchmark's 1,980 files, CPU time falls by 12 to 17% for each format,
  with one worker and with 24; with one worker the mixed batch takes
  3.46 s rather than 4.03. Each part being read holds its compressed
  bytes (up to 32 MiB; a larger part is still inflated by
  `compress/flate`), so peak memory rises with the parts read at once: by
  6% on the mixed batch with one worker and 12% with 24, and from 204 to
  250 MB for `large.xlsx` with all workers. Decompressing a large part
  ahead of its reading gains less than it did: a document whose largest
  body or sheet is 1 MiB or more is read 1.04 to 1.18 times as fast with
  more than one worker (it was 1.16 to 1.26), and `File.Rows` on a large
  sheet 1.36 times (it was 1.66).
- **A file that has lost its archive's directory is read by go-fast-core's
  `ziprecover`** (go-fast-core v0.1.6), this library's recovery moved to
  core and shared by every go-fast library that reads zip archives, so
  a cut file is read and reported (`input.repaired`, worded as before)
  the same way in each. Over the 6,615 corpus files, each read whole and
  cut at 13 places before its directory (92,610 reads), the output is the
  same in 91,610; the other 1,000 are the two fixes below and 15 reads of
  3 damaged files made by fuzzers, whose directory does not list the
  member at the start of the file and which are now read by their
  members' headers (one gives different damaged output, the others still
  an error, with the cut-off message).
- A part damaged inside its compressed data now keeps up to 32 KiB more
  of what was decompressed before the damage, as the new decompressor
  hands its output over in smaller reads. In 7 of 6,615 corpus files,
  all damaged, more text is kept, and where the damage is reported
  inside the text the message names it as the decompressor or the
  scanner now sees it: `inflate: the data ends early` in place of
  `unexpected EOF`, or the malformed XML the extra bytes reach.
- **go-fast-core v0.1.4** (was v0.1.2; v0.1.5 above). Its `Text` and
  `Markdown` allocate their result once: reading the 1,980 files of the
  batch benchmark allocates 2.65 GB rather than 3.15. The output is the
  same, as JSON, text and Markdown, over 6,615 corpus files.
- Reading a workbook takes about 4% less time. A number is no longer
  written as the parts of a fraction unless its format is one; a sheet
  that keeps no formulas, types or links skips the look-up of each
  cell's; and the cutter's scratch room is sized to the band, not to the
  widest sheet there can be. From go-fast-msbin, which shares the code.
  The output is the same.

### Fixed

- **Three readers kept a view of the scanner past the next token,** and
  read whatever the window held by then, once the window had moved on:
  - Word styles lost their identifier where `styles.xml` is larger than
    64 KiB, and their headings became paragraphs (2 corpus files);
  - a workbook's shared formulas were lost in large sheets (136
    formulas in 3 corpus files);
  - a newer chart (`chartex`) could take its category levels for
    values.

  The new decompressor's smaller reads made these show in small parts as
  well. The tests now also run with the scanner overwriting the bytes of
  every token it has passed (`-tags xmlscanpoison`, in CI), which fails
  any reader that keeps a view too long; over the corpus, with and
  without cell details, the output is then the same.
- **A file cut just after an archive stored uncompressed inside it** (a
  workbook or presentation embedded in a document) was read as that
  archive: its directory, at the end of what is left, was taken for the
  file's own. It is now read as itself, by its members' headers. This was
  979 of the 92,610 corpus reads above, nearly all a Word or PowerPoint
  file that came out as the workbook in it.
- **A member stored uncompressed whose sizes follow its data** no longer
  stops the reading of a cut file there (Go's zip writer makes such
  members; LibreOffice's `dd-stored.docx` is built of them): 6 cuts of
  that file that were an error are now read.

## [0.3.0] - 2026-11-23

### Added

- **A batch benchmark** (`bench/batch`): 1,980 Word, Excel and PowerPoint
  files from Common Crawl read in one process, against kreuzberg,
  calamine, docx-rs, pptx-to-md, markitdown, openpyxl, python-docx,
  docx2txt and python-pptx, with one worker and 24, and with the garbage
  collector at `GOGC` 100, 200 and 400. The README gives the results and
  what `GOGC` trades.

### Fixed

- **Numbers in General format round their fifteenth digit as LibreOffice
  does:** from the shortest decimal that is read back as the value, not
  from the binary value. 664.5600532184905 shows as 664.560053218491, not
  664.56005321849. 5,515 values in 31 of 6,615 corpus files change, each
  in its last digit. A duration that rounds to nothing has no sign
  (`0:00:00`, not `-0:00:00`), as in LibreOffice. A negative value that
  rounds to zero keeps its negative section, `(0.00)`: LibreOffice does
  the same with the value a cell stores.
- **Text joined from many pieces no longer costs time with the square of
  their number.** Consecutive code paragraphs of a Word document, and the
  cells a merged cell covers in Word and PowerPoint tables, were joined by
  copying the text so far for each piece: 60,000 code paragraphs, a file
  of 166 KB, took six seconds and allocated tens of gigabytes. Each is now
  appended once.
- **The runs of a workbook's strings are in their own fonts.** A cell in a
  symbol font whose string has runs in other fonts (a check mark in
  Wingdings, then words in Arial) had all its text read as codes of the
  symbol font, and a run in a symbol font in a cell that is not was left
  as codes. Each run is now in the font it names, and one that names none
  in the cell's: shared and inline strings of `.xlsx`, and the rich
  strings of `.xlsb`.
- Two warning messages said less than is read. `input.active_content` on
  Excel 4.0 macro sheets said the macros are not read; their formulas are
  read as text into the stored part, and none is run. The
  `limit.exceeded` message on the calculated entries of a pivot cache
  named fields and items; only calculated fields are read and counted.
  Codes and severities are unchanged.
- A scanner reset for another part no longer shows the last name and
  text of the part it read before. Until its first token, and as the
  text of the first start tags, it gave the previous part's; no reader
  looks there, and the output over 6,615 corpus files is unchanged.
  Found by the go-fast-core agent in go-fast-odf's copy of the scanner.

### Changed

- **The command writes JSON a block at a time, and a table a row at a
  time,** not each part encoded whole first. The bytes are the same. A
  workbook of 64 MB of text peaks at 18 MB rather than 1.7 GB, and
  `large.docx` at 43 MB rather than 110.
- **With more than one worker, parts are handed on as soon as they and
  those before them are read,** not a batch of four parts a worker at a time:
  `File.Parts` holds what is read ahead, not a whole batch. When a limit
  is met, what is not yet handed on is read again in order, as before.
- Number formats find the fifteen digits of most numbers (whole, or with
  up to four decimals) without the general conversion; the output is the
  same, checked on fifty million numbers.
- A sheet's text is kept in pieces that start at 4 KiB and double up to
  256 KiB, rather than 256 KiB from the first.
- **A part's XML scanner window holds the part, not 64 KiB whatever its
  size.** Most parts of a document are a few kilobytes; each had a new
  64 KiB window, which was most of what reading a Word document
  allocated. On 1,411 Word documents from Common Crawl, allocation falls
  from 2.33 to 1.15 GB and CPU time by 13% (one worker); with 24
  workers, the 1,980 Word, Excel and PowerPoint files take 0.59 s rather
  than 0.66. The output is the same.
- A part's scanner window is handed back when the part is read, and
  taken by the next part read, of the same document or another. On the
  Word batch, allocation falls from 1.15 to 0.96 GB more and CPU time by
  2–3%. The pool is that of go-fast-odf.
- **The XML scanner is faster on real parts:** 17% on Word, 14% on
  PowerPoint and 7% on Excel. Attributes are kept as offsets in the tag
  rather than slices, with the colon of each name found as the name is
  read; the end of a name is found by a table; and the namespace of the
  last prefix resolved is kept until the bindings in scope change. Over
  the whole read, 3–5% less time. The output is the same.

## [0.2.0] - 2026-11-23

Requires `go-fast-core` v0.1.2.

### Changed

- **Events every go-fast library can meet are raised with core's shared
  codes**, at the severity core gives them (the same as before). The code
  strings in the output change:

  | Was | Now | Severity |
  |---|---|---|
  | `ooxml.control_characters_removed` | `text.control_characters_removed` | info |
  | `ooxml.unread_content` | `input.unread_content` | warning |
  | `ooxml.part_damaged` | `input.stream_damaged` | warning |
  | `ooxml.properties_damaged` | `input.stream_damaged` | warning |
  | `ooxml.formula_no_value` | `table.formula_no_value` | info |
  | `ooxml.region_split` | `table.region_split` | info |
  | `ooxml.decrypted` | `input.decrypted` | info |

  The messages say what they said; damaged document properties now name
  them: "the document properties (docProps/core.xml) could not be read
  to their end; the properties read before the damage are kept".
  `ooxml.table_flattened` and `ooxml.integrity_mismatch` stay this
  library's own.

### Added

- **`Metadata.Encrypted` is set on a file that was decrypted**: by the
  agile or the standard scheme, with the password given, the password
  Excel uses when none is set, or a private key from `Options.Keys`. It is
  set whenever `input.decrypted` is raised, and on no other file.

### Deprecated

- `WarnControlCharsRemoved`, `WarnUnreadContent`, `WarnPartDamaged`,
  `WarnPropertiesDamaged`, `WarnFormulaNoValue`, `WarnRegionSplit` and
  `WarnDecrypted`. Each is now the shared code's value
  (`gofastcore.WarnTextControlCharactersRemoved`,
  `WarnInputUnreadContent`, `WarnInputStreamDamaged`,
  `WarnTableFormulaNoValue`, `WarnTableRegionSplit`,
  `WarnInputDecrypted`), so `w.Code == gofastooxml.WarnPartDamaged` still
  matches; use the core names. The deprecated names will be removed in a
  later release.

## [0.1.1] - 2026-11-22

Requires `go-fast-core` v0.1.1.

### Fixed

- **What a fixed bound leaves out is said.** Some fifty fixed bounds
  (a slide table's 16,384 columns, a 64 KiB field code, 16,384 document
  variables or defined names, a 64-byte list label, a chart's 1,024
  series, SmartArt's 65,536 nodes, a sheet's comments, links, drop-down
  lists and drawing parts, pivot caches, VBA modules) cut content with no
  warning. Each now says what it left out with `limit.exceeded`, severity
  error, once per part with a count; what belongs to no part is said on
  the document. `SECURITY.md` lists them.
- **Fields nested more than 64 deep** no longer unbalance the fields
  around them: their ends had closed the outer fields early, so later
  text could be read as a field's code, or a link given to the wrong
  text.
- A field code over 64 KiB is cut at 64 KiB wherever it comes from; one
  that was a single long piece was kept whole, and the nested code that
  took an outer one past the bound was dropped.
- A VBA project larger than 256 MiB is `limit.exceeded`, not
  `ooxml.part_damaged`. An encrypted file whose container has more than
  65,536 entries is refused with `ErrLimitExceeded`, not `ErrMalformed`.
- Data after the end of the archive past the first 1 MiB is said with
  `limit.exceeded` as well as in `input.trailing_data`.
- **Names and labels cut at their bound are said** where they reach the
  output: authors, names of sheets, shapes, tables, pictures, embedded
  files, VBA modules and defined names, a cell's stored value. A
  paragraph identifier longer than 32 bytes, which was dropped, is
  said too. Each cut gives how many bytes it left out. The bound on a
  name rises from 512 bytes to 1,024, so that a name of 255 characters,
  the most Excel allows, is whole in any script.

### Changed

- **Cut document properties are `limit.exceeded`**, severity error, in
  place of `ooxml.property_truncated` (severity warning): a value cut at
  64 KiB, custom properties past 256, and a custom property's name, now
  cut at 1,024 bytes (it was 256). `WarnPropertyTruncated` is kept,
  deprecated, and no longer raised.

- **`ooxml.part_damaged` is one warning**, with how many parts and the
  first eight, in place of one per part: "2 parts could not be read to
  their end (a, b)". Drawings in a Word document that name a chart or
  diagram the document does not have are likewise one warning, where
  there was one per drawing.
- A chart cut at about two million points is `limit.exceeded` at
  severity error, once per part, where it was severity warning once per
  chart.
- The document's warnings are added through `Document.Warn`, which keeps
  at most 1,000 (core v0.1.1).

## [0.1.0] - 2026-11-21

The first release. Requires `go-fast-core` v0.1.0.

**For code built against `main` before this release:** the series no longer
judges whether text is visible. It reports what a file declares, in
`Block.Display` (`hidden`, `no_ink`; JSON `display`, schema 0.2), in place
of `Block.Hidden` and its reasons. Removed: the reasons `tiny`,
`low_contrast`, `off_page`, `occluded`, `clipped`, `transparent` (now
`no_ink`) and `invisible_chars`; the warnings `text.hidden`,
`ooxml.hidden_unchecked` and `ooxml.unshown_text_long`;
`File.HiddenChecked`, `Options.DeepHidden` and the command's
`-deep-hidden`; the command's `-exclude-hidden` is `-exclude-display`.
Invisible characters are kept in the text with no reason. Word field codes
are all kept, marked `stored`, where only some were kept and rendered; a
header or footer part no section names, and a SmartArt node the drawing
leaves out, have no reason. A formula whose result is empty text has a
result: `ooxml.formula_no_value` no longer counts it.

### Formats

- **Word** (`.docx`, `.docm`, `.dotx`, `.dotm`): headings, paragraphs, list
  items with their computed labels, tables with merged cells, footnotes and
  endnotes numbered as the document's settings and sections say, comments,
  tracked changes, headers and footers, text boxes, pictures, embedded
  files; spans for bold, italic, underline, strike-through, superscript,
  subscript and links.
- **Excel** (`.xlsx`, `.xlsm`, `.xltx`, `.xltm`): every sheet as a part,
  its cells as tables with what each cell displays (number formats, dates
  in ISO 8601, stored results of formulas), declared tables with their
  names, pivot tables, merged cells, comments, drop-down lists, text in shapes with its
  links, pictures, embedded files. Sheets are read in parallel.
- **Excel binary workbooks** (`.xlsb`): read into what the same workbook
  as `.xlsx` gives, with the same formats, tables, display reasons and
  limits, and a band of rows at a time. Formulas, which this format
  stores compiled, are turned back into the text Excel shows: those of
  cells, defined names, drop-down lists, macro sheets and the calculated
  fields of pivot caches. That includes references to a table's columns
  by name and to other workbooks, and calls of add-in functions and of
  the functions and commands of macro sheets. One that cannot be read
  back (through a DDE or OLE link, or to a table or name the workbook
  does not have) is left out and counted in `ooxml.unread_content`.
  Pivot tables have their names and roles, and caches whose source is
  gone are stored with their records, as in `.xlsx`.
- **PowerPoint** (`.pptx`, `.pptm`, `.ppsx`, `.ppsm`, `.potx`, `.potm`):
  every slide as a part, with titles, body text with bullets and numbers,
  tables, pictures, speaker's notes, comments, the text and pictures of
  layouts and masters, the header and footer of notes pages and handouts,
  and the place of every block on the slide. Slides are read in parallel.
- **Symbol fonts** (Symbol, Wingdings, Wingdings 2 and 3, Webdings) in all
  three, written as the characters Unicode gives their symbols.
- **Password-protected files** of all three, in both encryption schemes
  Office has used (2007, and 2010 and later), with `Options.Password`.
- **Files encrypted for a certificate**, with the private key in
  `Options.Keys` (RSA, any `crypto.Decrypter`), or `-key` in the command.
  Built from the specification and an encryptor written for the tests: no
  such file made by Office was available.
- **Pictures** in all three are blocks, with their place, size and
  alternative text, by default; their bytes with `ImagesData`.

### API

- `Extract`, `ExtractFile` and `Extractor`, which implements
  `gofastcore.Extractor`: the whole file as a `gofastcore.Document`.
- With `Options.Cells`, the formulas of cells (shared formulas moved to
  each cell) and the types and stored values of what they hold; with
  `Options.Spans`, cell hyperlinks; both in `Table.Cells`.
- A last part of kind `stored`, in all three formats, for what a file
  stores and shows nowhere: the code of VBA projects, custom XML data,
  Word's document variables, Excel's defined names, the code of Excel 4
  macro sheets, the formulas of pivot caches' calculated fields, and data
  appended after the end of the zip archive (`after_end`, with
  `input.trailing_data`).
- Every code of a Word field, as a `note` block of type `field` after its
  paragraph, marked `stored` `field_code`: in place, and left out of
  rendered text unless `RenderOptions.Stored` is set.
- Word's Horizontal Line as a `thematic_break` block, in the body. A
  paragraph that only has a border is not one, and section, page and
  column breaks give no block.
- Equations in Word and PowerPoint written in UnicodeMath, with their
  structure; a Word display equation as a `formula` block.
- Excel's drop-down lists as `note` blocks of type `choices` at their
  cells: the values, one per line, or the reference they are taken from.
- Charts in all three formats, both kinds, as a caption with the title
  and tables of their data with role `chart`, the chart's type, name and
  axis titles; series a filter leaves out, with the reason `hidden`; Excel chart
  sheets; the workbook a chart embeds as an embedded file.
- Pivot tables, as one table with role `pivot` and the pivot table's name;
  the records of pivot caches whose source is not in the workbook, in the
  stored part.
- SmartArt in all three formats: the text of each node as list items in
  the model's order and nesting, placed by the drawing Office made of it.
- `Open`, `OpenBytes`, `OpenReaderAt` and `File`: a part at a time
  (`Parts`, `Part`), a sheet in bands of rows (`Rows`, about 1.6 times
  as fast with more than one worker, which decompresses the sheet ahead of
  the reading), embedded files
  (`Children`), without holding the document. `Children` after `Parts`
  has what the parts left of the text the document may hold, as in
  `Document`.
- With more than one worker, a Word body or a sheet of 1 MiB or more is
  decompressed ahead of its reading, as `Rows` does: 1.16 to 1.26 times as
  fast for such a file, with the same document.
- The command `gofastooxml`: JSON, written a part at a time as the parts
  are read, Markdown or text, with the render
  flags every go-fast command shares (`-furniture`, `-stored[=kinds]`,
  `-part-markers`, `-exclude-display`, `-children`).

### Safety

- Limits on input size, decompressed bytes, the text a document may hold
  (link targets included, as often as they are written, and a cost for
  every block and every table cell), archive members,
  cells and password-hashing rounds; no crash, hang or unbounded
  allocation on any input. See `SECURITY.md`.
- A file cut short, which has lost the directory of its archive, is read
  by its members' own headers as far as they go, and says so
  (`input.repaired`).
- Everything a file holds is extracted. Where the file declares text not
  shown or drawn with no ink, the block says so (`Display`: `hidden`,
  `no_ink`): hidden formatting; hidden sheets, rows, columns, slides and
  shapes; headers and footers the document's settings switch off; a
  number format that shows nothing; text with no fill or a fill of no
  opacity. Nothing is judged from appearance (colour, size, position, what
  covers what), and a block with no reason says nothing about whether a
  reader can see it. See the README.
- A picture that fills a shape in Word is a picture block.
- A file protected by rights management is refused with a message that
  says what it is.
- Macros, external references and encrypted content are reported, never
  run, followed or guessed at.

### Not in this release

- The legacy binary formats (`.doc`, `.xls`, `.ppt`).
- Files protected by rights management.

[Unreleased]: https://github.com/go-fast-docs/go-fast-ooxml/compare/v0.15.0...HEAD
[0.15.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.15.0
[0.14.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.14.0
[0.13.4]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.13.4
[0.13.3]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.13.3
[0.13.2]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.13.2
[0.13.1]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.13.1
[0.13.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.13.0
[0.12.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.12.0
[0.11.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.11.0
[0.10.2]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.10.2
[0.10.1]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.10.1
[0.10.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.10.0
[0.9.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.9.0
[0.8.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.8.0
[0.7.6]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.7.6
[0.7.5]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.7.5
[0.7.4]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.7.4
[0.7.3]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.7.3
[0.7.2]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.7.2
[0.7.1]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.7.1
[0.7.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.7.0
[0.6.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.6.0
[0.5.3]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.5.3
[0.5.2]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.5.2
[0.5.1]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.5.1
[0.5.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.5.0
[0.4.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.4.0
[0.3.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.3.0
[0.2.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.2.0
[0.1.1]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.1.1
[0.1.0]: https://github.com/go-fast-docs/go-fast-ooxml/releases/tag/v0.1.0
