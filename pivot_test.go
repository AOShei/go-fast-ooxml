package gofastooxml_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// rangeWithin reports whether range a (A1 notation) lies inside range b.
func rangeWithin(t testing.TB, a, b string) bool {
	ab := strings.SplitN(a, ":", 2)
	bb := strings.SplitN(b, ":", 2)
	if len(ab) == 1 {
		ab = append(ab, ab[0])
	}
	if len(bb) == 1 {
		bb = append(bb, bb[0])
	}
	a0, a1, b0, b1 := parseA1(t, ab[0]), parseA1(t, ab[1]), parseA1(t, bb[0]), parseA1(t, bb[1])
	return a0.row >= b0.row && a0.col >= b0.col && a1.row <= b1.row && a1.col <= b1.col
}

// Pivot tables and pivot caches against openpyxl: each pivot table whose
// region has cells is a table block with its name and role pivot, inside
// the range the pivot table says it fills; each cache whose source is not
// in the workbook is a table in the stored part with its fields as the
// header row and a row for each record.
func TestPivotsAsOpenpyxl(t *testing.T) {
	if testing.Short() {
		t.Skip("reads the corpus")
	}
	if _, ok := ooxmltest.PythonBin(t); !ok {
		t.Skip("the Python comparison environment is not set up")
	}
	if dir, ok := ooxmltest.CorpusDir(t); !ok {
		ooxmltest.MissingCorpus(t, dir, "")
	}
	var contents [][]byte
	var names []string
	for _, f := range ooxmltest.LoadManifest(t, "corpus.json") {
		if f.Format != "xlsx" || f.Note != "" {
			continue
		}
		if data, err := os.ReadFile(f.AbsPath(t)); err == nil && bytes.Contains(data, []byte("pivotTable")) {
			contents, names = append(contents, data), append(names, f.Name)
		}
	}
	if os.Getenv("GOFAST_PIVOTS_SOAK") != "" {
		root, ok := ooxmltest.CorpusDir(t, "soak")
		if !ok {
			ooxmltest.MissingCorpus(t, root, "")
		}
		filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			ext := strings.ToLower(filepath.Ext(path))
			if err != nil || d.IsDir() || ext != ".xlsx" && ext != ".xlsm" {
				return nil
			}
			if data, err := os.ReadFile(path); err == nil && bytes.Contains(data, []byte("pivotTable")) && len(data) < 32<<20 {
				rel, _ := filepath.Rel(root, path)
				contents, names = append(contents, data), append(names, "soak/"+rel)
			}
			return nil
		})
	}
	if len(contents) == 0 {
		t.Skip("no workbooks with pivot tables")
	}
	ooxmltest.WarmPython(t, "openpyxl-pivots", "xlsx", contents)
	var pivots, found, empty, caches, cachesFound int
	var notes []string
	for i, data := range contents {
		doc, err := extract(t, data, nil)
		if err != nil {
			continue
		}
		res := ooxmltest.Python(t, "openpyxl-pivots", data, "xlsx")
		if res.Error != "" {
			continue
		}
		var oracle struct {
			Sheets []struct {
				Sheet  string `json:"sheet"`
				Pivots []struct {
					Name string `json:"name"`
					Ref  string `json:"ref"`
				} `json:"pivots"`
			} `json:"sheets"`
			Caches []struct {
				Fields  []string `json:"fields"`
				Records *int     `json:"records"`
			} `json:"caches"`
		}
		if json.Unmarshal([]byte(res.Text), &oracle) != nil {
			continue
		}
		parts := map[string]*gofastcore.Part{}
		var stored *gofastcore.Part
		for k := range doc.Parts {
			p := &doc.Parts[k]
			parts[p.Name] = p
			if p.Kind == gofastcore.PartStored {
				stored = p
			}
		}
		for _, sh := range oracle.Sheets {
			part := parts[sh.Sheet]
			if part == nil {
				continue
			}
			for _, pv := range sh.Pivots {
				if pv.Ref == "" {
					continue
				}
				pivots++
				ok, cells := false, false
				for _, b := range part.Blocks {
					if b.Table == nil || b.Loc.Range == "" || b.Attrs[gofastcore.AttrRole] == gofastcore.RoleChart {
						continue
					}
					if rangeWithin(t, b.Loc.Range, pv.Ref) {
						cells = true
						if b.Attrs[gofastcore.AttrRole] == gofastcore.RolePivot && b.Attrs[gofastcore.AttrName] == pv.Name {
							ok = true
						}
					}
				}
				switch {
				case ok:
					found++
				case !cells:
					empty++ // laid out when the file is opened: no cells yet
				default:
					notes = append(notes, fmt.Sprintf("%s %s: pivot table %q at %s not found", names[i], sh.Sheet, pv.Name, pv.Ref))
				}
			}
		}
		used := map[int]bool{}
		for _, c := range oracle.Caches {
			caches++
			hit := false
			if stored != nil {
				for k, b := range stored.Blocks {
					if used[k] || b.Attrs[gofastcore.AttrStored] != gofastcore.StoredPivotCache || b.Table == nil {
						continue
					}
					if strings.Join(b.Table.Rows[0], "\x00") != strings.Join(c.Fields, "\x00") {
						continue
					}
					if c.Records != nil && len(b.Table.Rows)-1 != *c.Records {
						continue
					}
					used[k], hit = true, true
					break
				}
			}
			if hit {
				cachesFound++
			} else {
				notes = append(notes, fmt.Sprintf("%s: a cache of fields %q (records %v) not in the stored part", names[i], c.Fields, c.Records))
			}
		}
	}
	t.Logf("%d workbooks: %d pivot tables, %d found, %d with no cells yet; %d caches with their source gone, %d in the stored part", len(contents), pivots, found, empty, caches, cachesFound)
	sort.Strings(notes)
	for k, n := range notes {
		if k == 40 {
			t.Logf("... and %d more", len(notes)-k)
			break
		}
		t.Log(n)
	}
	if len(notes) > 0 {
		t.Errorf("%d differences from openpyxl", len(notes))
	}
}

// A pivot table is the cells it fills, as one table with its name and
// role pivot. A cache whose source is a sheet of the workbook is not
// read again; one whose source is a connection is, in the stored part,
// as a pivot cache: its records, with values by number taken from the field's
// shared items, or, with no records kept, the values of each field.
func TestPivotTablesAndCaches(t *testing.T) {
	const relBase = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	data := xlRow(1, xlStr("A1", "Region"), xlStr("B1", "Sales")) + xlRow(2, xlStr("A2", "North"), xlNum("B2", "10")) +
		xlRow(5, xlStr("D5", "Row Labels"), xlStr("E5", "Sum of Sales")) + xlRow(6, xlStr("D6", "North"), xlNum("E6", "10")) +
		xlRow(7, xlStr("D7", "Grand Total"), xlNum("E7", "10"))
	pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "Data", Data: data})
	pkg.Rel(firstSheet, relBase+"pivotTable", "../pivotTables/pivotTable1.xml")
	pkg.Add("xl/pivotTables/pivotTable1.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotTable+xml",
		`<pivotTableDefinition xmlns="`+ooxmltest.NSSheet+`" name="SalesPivot" cacheId="1"><location ref="D5:E7" firstHeaderRow="1" firstDataRow="1" firstDataCol="1"/></pivotTableDefinition>`)
	cacheDef := func(source, fields string, records bool) string {
		rid := ""
		if records {
			rid = ` r:id="rId1"`
		}
		return `<pivotCacheDefinition xmlns="` + ooxmltest.NSSheet + `" xmlns:r="` + ooxmltest.NSRel + `"` + rid + `>` + source + `<cacheFields>` + fields + `</cacheFields></pivotCacheDefinition>`
	}
	ct := "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml"
	// 1: from a sheet of the workbook. 2: from a connection, with records.
	// 3: from another workbook's sheet that is not here, no records.
	pkg.Add("xl/pivotCache/pivotCacheDefinition1.xml", ct, cacheDef(`<cacheSource type="worksheet"><worksheetSource ref="A1:B2" sheet="Data"/></cacheSource>`,
		`<cacheField name="Region"><sharedItems/></cacheField><cacheField name="Margin" formula="Sales*0.1" databaseField="0"><sharedItems/></cacheField>`, false))
	pkg.Add("xl/pivotCache/pivotCacheDefinition2.xml", ct, cacheDef(`<cacheSource type="external" connectionId="1"/>`,
		`<cacheField name="Customer"><sharedItems><s v="Ada"/><s v="Grace"/></sharedItems></cacheField><cacheField name="Spent"><sharedItems containsNumber="1"/></cacheField>`+
			`<cacheField name="When"><sharedItems/></cacheField><cacheField name="Paid"><sharedItems/></cacheField>`, true))
	pkg.Rel("xl/pivotCache/pivotCacheDefinition2.xml", relBase+"pivotCacheRecords", "pivotCacheRecords2.xml")
	pkg.Add("xl/pivotCache/pivotCacheRecords2.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheRecords+xml",
		`<pivotCacheRecords xmlns="`+ooxmltest.NSSheet+`"><r><x v="1"/><n v="1250.5"/><d v="2026-03-04T00:00:00"/><b v="1"/></r><r><x v="0"/><n v="7"/><d v="2026-03-05T14:30:00"/><m/></r></pivotCacheRecords>`)
	pkg.Add("xl/pivotCache/pivotCacheDefinition3.xml", ct, cacheDef(`<cacheSource type="worksheet"><worksheetSource ref="A1:A3" sheet="Archive"/></cacheSource>`,
		`<cacheField name="Code"><sharedItems><s v="X1"/><s v="Y2"/></sharedItems></cacheField><cacheField name="Kind"><sharedItems><s v="old"/></sharedItems></cacheField>`, false))
	var caches strings.Builder
	for i := 1; i <= 3; i++ {
		id := pkg.Rel("xl/workbook.xml", relBase+"pivotCacheDefinition", fmt.Sprintf("pivotCache/pivotCacheDefinition%d.xml", i))
		fmt.Fprintf(&caches, `<pivotCache cacheId="%d" r:id="%s"/>`, i, id)
	}
	pkg.Add("xl/workbook.xml", ooxmltest.CTWorkbook, `<workbook xmlns="`+ooxmltest.NSSheet+`" xmlns:r="`+ooxmltest.NSRel+`"><sheets><sheet name="Data" sheetId="1" r:id="rId1"/></sheets><pivotCaches>`+caches.String()+`</pivotCaches></workbook>`)
	doc := excel(t, pkg, nil)
	expectSheets(t, doc,
		`sheet 1 "Data"`,
		`  table A1:B2 inferred [["Region" "Sales"] ["North" "10"]]`,
		`  table D5:E7 name=SalesPivot role=pivot header=1 [["Row Labels" "Sum of Sales"] ["North" "10"] ["Grand Total" "10"]]`,
		`stored 2 ""`,
		`  table  stored=pivot_cache header=1 [["Customer" "Spent" "When" "Paid"] ["Grace" "1250.5" "2026-03-04" "TRUE"] ["Ada" "7" "2026-03-05T14:30:00" ""]]`,
		`  table  stored=pivot_cache header=1 [["Code" "Kind"] ["X1" "old"] ["Y2" ""]]`,
		`  paragraph  "Margin: =Sales*0.1" name=Margin stored=pivot_cache`,
	)
}

// A pivot cache whose source is outside the workbook counts once in
// input.external_reference, as a reference of the workbook as a whole:
// another workbook, named by a relationship of the cache's definition
// (one or several), or a connection to a source outside the file. A
// connection to the workbook's own data model, to a range of it, or to a
// query it holds is in the file. A relationship outside the file that the
// definition has and nothing names counts once, as in every part read.
func TestPivotCachesFromOutside(t *testing.T) {
	const relBase = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	const linkPath = relBase + "externalLinkPath"
	connection := func(id int, attrs, inner string) string {
		return fmt.Sprintf(`<connection id="%d" name="Connection %d"%s>%s</connection>`, id, id, attrs, inner)
	}
	connections := connection(1, ` type="1"`, `<dbPr connection="DSN=Sales;" command="SELECT * FROM orders"/>`) +
		connection(2, ` type="5"`, `<dbPr connection="Data Model Connection" command="Model" commandType="1"/><olapPr sendLocale="1"/>`+
			`<extLst><ext uri="{DE250136-89BD-433C-8126-D09CA5730AF9}"><x15:connection id="" model="1"/></ext></extLst>`) +
		connection(3, ` type="5"`, `<dbPr connection="Provider=Microsoft.Mashup.OleDb.1;Data Source=$Workbook$;Location=Orders" command="SELECT * FROM [Orders]"/>`) +
		connection(4, ` type="102"`, `<extLst><ext uri="{DE250136-89BD-433C-8126-D09CA5730AF9}"><x15:connection id="Range"><x15:rangePr sourceName="_xlcn.Range1"/></x15:connection></ext></extLst>`) +
		connection(5, ` type="5" sourceFile="C:\data\orders.accdb"`, `<dbPr connection="Provider=Microsoft.ACE.OLEDB.12.0;Data Source=C:\data\orders.accdb"/>`) +
		connection(6, ` type="4"`, `<webPr url="https://example.org/rates.html"/>`)
	for _, c := range []struct {
		name   string
		source string
		rels   func(pkg *ooxmltest.Package, def string)
		want   int
	}{
		{"a range of the workbook", `<cacheSource type="worksheet"><worksheetSource ref="A1:B2" sheet="Data"/></cacheSource>`, nil, 0},
		{"another workbook", `<cacheSource type="worksheet"><worksheetSource ref="A1:B2" sheet="Data" r:id="rId1"/></cacheSource>`,
			func(pkg *ooxmltest.Package, def string) { pkg.ExternalRel(def, linkPath, "other.xlsx") }, 1},
		{"a table of another workbook, its path missing", `<cacheSource type="worksheet"><worksheetSource name="Table3" r:id="rId1"/></cacheSource>`,
			func(pkg *ooxmltest.Package, def string) {
				pkg.ExternalRel(def, "http://schemas.microsoft.com/office/2006/relationships/xlExternalLinkPath/xlPathMissing", "Survey.xlsx")
			}, 1},
		{"ranges of two other workbooks", `<cacheSource type="consolidation"><consolidation><rangeSets count="2">` +
			`<rangeSet ref="A1:B3" sheet="One" r:id="rId1"/><rangeSet ref="A1:B3" sheet="Two" r:id="rId2"/></rangeSets></consolidation></cacheSource>`,
			func(pkg *ooxmltest.Package, def string) {
				pkg.ExternalRel(def, linkPath, "one.xlsx")
				pkg.ExternalRel(def, linkPath, "two.xlsx")
			}, 1},
		{"ranges of the workbook", `<cacheSource type="consolidation"><consolidation><rangeSets count="1"><rangeSet ref="A1:B2" sheet="Data"/></rangeSets></consolidation></cacheSource>`, nil, 0},
		{"a database", `<cacheSource type="external" connectionId="1"/>`, nil, 1},
		{"the data model", `<cacheSource type="external" connectionId="2"/>`, nil, 0},
		{"a query of the workbook", `<cacheSource type="external" connectionId="3"/>`, nil, 0},
		{"a range by a connection", `<cacheSource type="external" connectionId="4"/>`, nil, 0},
		{"another file by a connection", `<cacheSource type="external" connectionId="5"/>`, nil, 1},
		{"a web page", `<cacheSource type="external" connectionId="6"/>`, nil, 1},
		{"a connection the workbook does not have", `<cacheSource type="external" connectionId="9"/>`, nil, 1},
		{"scenarios", `<cacheSource type="scenario"/>`, nil, 0},
		{"a relationship nothing names", `<cacheSource type="worksheet"><worksheetSource ref="A1:B2" sheet="Data"/></cacheSource>`,
			func(pkg *ooxmltest.Package, def string) { pkg.ExternalRel(def, linkPath, "file:///C:/books/old.xlsx") }, 1},
		// One with no target refers to nothing (64450.xlsx).
		{"a relationship with no target", `<cacheSource type="worksheet"><worksheetSource ref="A1:B2" sheet="Data"/></cacheSource>`,
			func(pkg *ooxmltest.Package, def string) { pkg.ExternalRel(def, linkPath, "") }, 0},
	} {
		pkg := ooxmltest.Xlsx(ooxmltest.Sheet{Name: "Data", Data: xlRow(1, xlStr("A1", "Region"), xlStr("B1", "Sales"))})
		const def = "xl/pivotCache/pivotCacheDefinition1.xml"
		pkg.Add(def, "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml",
			`<pivotCacheDefinition xmlns="`+ooxmltest.NSSheet+`" xmlns:r="`+ooxmltest.NSRel+`">`+c.source+
				`<cacheFields count="1"><cacheField name="Region"><sharedItems/></cacheField></cacheFields></pivotCacheDefinition>`)
		if c.rels != nil {
			c.rels(pkg, def)
		}
		id := pkg.Rel("xl/workbook.xml", relBase+"pivotCacheDefinition", "pivotCache/pivotCacheDefinition1.xml")
		pkg.Rel("xl/workbook.xml", relBase+"connections", "connections.xml")
		pkg.Add("xl/connections.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.connections+xml",
			`<connections xmlns="`+ooxmltest.NSSheet+`" xmlns:x15="http://schemas.microsoft.com/office/spreadsheetml/2010/11/main">`+connections+`</connections>`)
		pkg.Add("xl/workbook.xml", ooxmltest.CTWorkbook, `<workbook xmlns="`+ooxmltest.NSSheet+`" xmlns:r="`+ooxmltest.NSRel+`"><sheets><sheet name="Data" sheetId="1" r:id="rId1"/></sheets>`+
			`<pivotCaches><pivotCache cacheId="1" r:id="`+id+`"/></pivotCaches></workbook>`)
		if got := externalCount(t, excel(t, pkg, nil)); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
