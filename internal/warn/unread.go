package warn

import "github.com/go-fast-docs/go-fast-core"

// The kinds of content counted in input.unread_content, each named for
// one piece. Every reader counts by these names, and Unread words the
// message with core's UnreadContentMessage, with the name for any other
// number from unreadMany. The kinds of speaker notes are word for word
// go-fast-msbin's, which counts the same in a .ppt file.
const (
	// PowerPoint.
	UnreadNotesPicture = "picture in speaker notes"
	UnreadNotesChart   = "chart in speaker notes"
	UnreadNotesDiagram = "SmartArt diagram in speaker notes"
	UnreadNotesObject  = "object in speaker notes"
	UnreadNotesMedia   = "audio or video clip in speaker notes"
	UnreadMedia        = "audio or video clip"
	UnreadTags         = "programmable tag list"
	// Excel.
	UnreadFormula     = "binary formula not read back"
	UnreadDialogSheet = "dialog sheet"
	// An OLE object of Equation Editor or MathType, in all three: as
	// go-fast-rtf names an equation it does not read.
	UnreadEquation = "equation"
)

// unreadMany names each kind for any number but one.
var unreadMany = map[string]string{
	UnreadNotesPicture: "pictures in speaker notes",
	UnreadNotesChart:   "charts in speaker notes",
	UnreadNotesDiagram: "SmartArt diagrams in speaker notes",
	UnreadNotesObject:  "objects in speaker notes",
	UnreadNotesMedia:   "audio or video clips in speaker notes",
	UnreadMedia:        "audio or video clips",
	UnreadTags:         "programmable tag lists",
	UnreadFormula:      "binary formulas not read back",
	UnreadDialogSheet:  "dialog sheets",
	UnreadEquation:     "equations",
}

// Unread returns the message of input.unread_content for the counts of
// a document's kinds of content not read, by their singular names, or
// "" if there are none.
func Unread(counts map[string]int) string {
	if len(counts) == 0 {
		return ""
	}
	items := make([]gofastcore.Unread, 0, len(counts))
	for one, n := range counts {
		items = append(items, gofastcore.Unread{N: n, One: one, Many: unreadMany[one]})
	}
	return gofastcore.UnreadContentMessage(items)
}

// VBAContentType is the content type of a package's VBA project.
const VBAContentType = "application/vnd.ms-office.vbaProject"

// The kinds of active content counted in input.active_content, worded
// as go-fast-msbin words them for .doc, .xls and .ppt files.
var (
	// ActiveVBA is a VBA project (macros), whose code is read as text
	// into the stored part.
	ActiveVBA = gofastcore.Active{One: "VBA project (macros)", Many: "VBA projects (macros)", Stored: true}
	// ActiveDDE is a Word DDE or DDEAUTO field.
	ActiveDDE = gofastcore.Active{One: "DDE field, which asks another program for data", Many: "DDE fields, which ask another program for data"}
	// ActiveMacroField is a Word MACROBUTTON field, which runs a macro
	// when clicked, worded as go-fast-odf words a text:execute-macro
	// field.
	ActiveMacroField = gofastcore.Active{One: "field that runs a macro", Many: "fields that run a macro"}
	// ActiveScriptLink is a Word HYPERLINK field whose address is
	// javascript: or vbscript: (go-fast-core's fieldcode.ScriptLink),
	// worded as go-fast-html words such a link.
	ActiveScriptLink = gofastcore.Active{One: "address that runs a script (javascript:, vbscript:)", Many: "addresses that run a script (javascript:, vbscript:)"}
	// ActivePrintField is a Word PRINT field, which sends its code to
	// the printer when the document is printed.
	ActivePrintField = gofastcore.Active{One: "field that sends code to the printer", Many: "fields that send code to the printer"}
	// ActiveXControl is an ActiveX control (a part of the package's
	// activeX folder), whose code is not in the file, worded as
	// go-fast-rtf words \objocx and go-fast-msbin a CONTROL field.
	ActiveXControl = gofastcore.Active{One: "ActiveX control", Many: "ActiveX controls"}
	// ActiveAction is a PowerPoint action that starts a program, opens a
	// file or runs a macro.
	ActiveAction = gofastcore.Active{One: "action that starts a program, opens a file or runs a macro", Many: "actions that start a program, open a file or run a macro"}
	// ActiveMacroSheet is an Excel 4.0 macro sheet, whose formulas are
	// read as text into the stored part (what its cells show is read).
	ActiveMacroSheet = gofastcore.Active{One: "macro sheet (Excel 4.0 macros)", Many: "macro sheets (Excel 4.0 macros)", Stored: true}
)

// Active returns the one input.active_content warning of a document
// (severity info), whose package has a VBA project if vba is set, and
// which holds n of each of the kinds given, as pairs of a kind and its
// number; ok is false when there is nothing to say.
func Active(vba bool, counts ...ActiveCount) (w gofastcore.Warning, ok bool) {
	var items []gofastcore.Active
	if vba {
		k := ActiveVBA
		k.N = 1
		items = append(items, k)
	}
	for _, c := range counts {
		k := c.Kind
		k.N = c.N
		items = append(items, k)
	}
	msg := gofastcore.ActiveContentMessage(items)
	if msg == "" {
		return gofastcore.Warning{}, false
	}
	return gofastcore.Warning{Code: gofastcore.WarnInputActiveContent, Severity: gofastcore.SeverityInfo, Message: msg}, true
}

// ActiveCount is a kind of active content and how many of it a document
// holds.
type ActiveCount struct {
	Kind gofastcore.Active
	N    int
}
