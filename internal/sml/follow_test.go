package sml

import "testing"

// follow gives a note the place of the table whose cells hold it: the
// inner one where a table's rectangle holds another's, the piece that
// holds its row where a table is split by rows, and none where it is
// outside every table, even between tables side by side.
func TestFollow(t *testing.T) {
	tables := []placed{
		{row: 0, col: 0, r1: 9, c1: 9},       // 0: a frame round table 1
		{row: 2, col: 2, r1: 4, c1: 4},       // 1: inside the frame
		{row: 20, col: 0, r1: 29, c1: 1},     // 2: a piece of a table split by rows
		{row: 30, col: 0, r1: 39, c1: 1},     // 3: its next piece
		{row: 20, col: 3, r1: 20, c1: 3},     // 4: one cell beside it
		{row: 20, col: 6, r1: 20, c1: 8},     // 5: further along the row
		{row: 50, col: 100, r1: 60, c1: 200}, // 6: far off
	}
	type cell struct{ row, col int32 }
	cases := []struct{ at, want cell }{
		{cell{0, 0}, cell{0, 0}},
		{cell{9, 9}, cell{0, 0}},
		{cell{3, 3}, cell{2, 2}},
		{cell{3, 5}, cell{0, 0}},
		{cell{25, 1}, cell{20, 0}},
		{cell{35, 0}, cell{30, 0}},
		{cell{20, 2}, cell{20, 2}}, // between tables side by side
		{cell{20, 3}, cell{20, 3}},
		{cell{20, 7}, cell{20, 6}},
		{cell{21, 7}, cell{21, 7}}, // below a table of one row
		{cell{55, 150}, cell{50, 100}},
		{cell{45, 0}, cell{45, 0}},
	}
	// Given out of order, as the comments of a file may be.
	notes := make([]placed, len(cases))
	for i := range cases {
		c := cases[len(cases)-1-i].at
		notes[i] = placed{row: c.row, col: c.col, seq: len(cases) - 1 - i}
	}
	follow(tables, notes)
	for _, n := range notes {
		c := cases[n.seq]
		if (cell{n.row, n.col}) != c.want {
			t.Errorf("note at %v placed at %d,%d, want %v", c.at, n.row, n.col, c.want)
		}
	}
	for i := 1; i < len(notes); i++ {
		a, b := cases[notes[i-1].seq].at, cases[notes[i].seq].at
		if a.row > b.row || a.row == b.row && a.col > b.col {
			t.Errorf("notes out of the order of their cells: %v before %v", a, b)
		}
	}
}
