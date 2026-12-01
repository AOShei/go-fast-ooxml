package warn

import "testing"

// Each kind is worded for one and for more, the most numerous first.
func TestUnread(t *testing.T) {
	for _, c := range []struct {
		counts map[string]int
		want   string
	}{
		{nil, ""},
		{map[string]int{"dialog sheet": 0}, ""},
		{map[string]int{"picture in speaker notes": 1}, "1 picture in speaker notes"},
		{map[string]int{"picture in speaker notes": 2, "object in speaker notes": 1, "chart in speaker notes": 1},
			"2 pictures in speaker notes, 1 chart in speaker notes, 1 object in speaker notes"},
		{map[string]int{"text box drawn on a chart": 3, "chart data label with its own text": 3},
			"3 chart data labels with their own text, 3 text boxes drawn on a chart"},
	} {
		if got := Unread(c.counts); got != c.want {
			t.Errorf("Unread(%v) = %q, want %q", c.counts, got, c.want)
		}
	}
	for one, many := range unreadMany {
		if one == many || many == "" {
			t.Errorf("%q: plural %q", one, many)
		}
	}
}
