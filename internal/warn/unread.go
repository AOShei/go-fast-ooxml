package warn

import "github.com/AOShei/go-fast-core"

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
	// Word.
	UnreadGlossary    = "building block of the glossary document"
	UnreadPlaceholder = "placeholder of a content control"
	// Excel.
	UnreadFormula     = "binary formula not read back"
	UnreadDialogSheet = "dialog sheet"
	// Charts, in all three.
	UnreadChartTextBox = "text box drawn on a chart"
	UnreadChartLabel   = "chart data label with its own text"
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
	UnreadGlossary:     "building blocks of the glossary document",
	UnreadPlaceholder:  "placeholders of content controls",
	UnreadFormula:      "binary formulas not read back",
	UnreadDialogSheet:  "dialog sheets",
	UnreadChartTextBox: "text boxes drawn on a chart",
	UnreadChartLabel:   "chart data labels with their own text",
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
