package sml

import "testing"

func TestHeaderText(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{"&CRapport annuel", "Rapport annuel"},
		{"&LConfidentiel&CPage &P of &N&R&D", "Confidentiel\tPage &[Page] of &[Pages]\t&[Date]"},
		{`&L&"Arial,Bold"&14&KFF0000Titre&B gras&B`, "Titre gras"},
		{"Just text", "Just text"},
		{"A && B", "A & B"},
		{"&R&F &A", "&[File] &[Tab]"},
		{"&K01+050Theme colour", "Theme colour"},
		{"", ""},
		{"&", "&"},
	} {
		if got := headerText(c.code); got != c.want {
			t.Errorf("headerText(%q) = %q, want %q", c.code, got, c.want)
		}
	}
}
