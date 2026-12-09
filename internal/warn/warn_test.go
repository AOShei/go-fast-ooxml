package warn

import "testing"

// Each count of the tracked-changes message is worded for one or for
// more.
func TestTrackedChanges(t *testing.T) {
	for _, c := range []struct {
		inserted, deleted int
		want              string
	}{
		{1, 1, "1 insertion, 1 deletion; text is given with all changes accepted"},
		{2, 1, "2 insertions, 1 deletion; text is given with all changes accepted"},
		{1, 0, "1 insertion, 0 deletions; text is given with all changes accepted"},
		{0, 3, "0 insertions, 3 deletions; text is given with all changes accepted"},
	} {
		if got := TrackedChanges(c.inserted, c.deleted); got != c.want {
			t.Errorf("TrackedChanges(%d, %d) = %q, want %q", c.inserted, c.deleted, got, c.want)
		}
	}
}
