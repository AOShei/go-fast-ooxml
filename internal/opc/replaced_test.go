package opc

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
)

// cuts returns Stats whose every count of a cut (those Stats.Cuts adds
// up) is n, and whose other counts are not zero.
func cuts(n int) xmlscan.Stats {
	return xmlscan.Stats{
		AttrsCut: n, ValuesCut: n, NamesCut: n, BindingsCut: n, EntitiesCut: n, Flattened: n,
		DoctypesCut: n, TagsCut: n, PIsCut: n, RefsCut: n,
		Repairs: 7, EntitiesRecursive: 7, Expanded: 7,
	}
}

// TestReplacedCarriesEveryCut: every count of what a scanner's bounds cut
// reaches the document's warning, those of the token limit
// (DoctypesCut, TagsCut, PIsCut, RefsCut) too: a part read twice counts
// the most of its readings, and the parts are added up. The counts were
// copied one by one before, and DoctypesCut was left out.
func TestReplacedCarriesEveryCut(t *testing.T) {
	one := cuts(1)
	got := cutsOf(&one)
	if want := cuts(1); got.Cuts() != want.Cuts() || got.CutMessage() != want.CutMessage() || got.Repairs != 0 || got.Expanded != 0 {
		t.Errorf("cutsOf: %+v, want the cuts of %+v and nothing else", got, want)
	}

	var r Replaced
	r.Add("a", Counts{Cuts: cutsOf(&one)})
	three := cuts(3)
	r.Add("a", Counts{Cuts: cutsOf(&three)}) // the same part read again
	r.Add("a", Counts{Cuts: cutsOf(&one)})
	two := cuts(2)
	r.Add("b", Counts{Cuts: cutsOf(&two)})
	total := r.Total().Cuts
	five := cuts(5)
	want := cutsOf(&five)
	if total != want {
		t.Errorf("total cuts %+v, want %+v", total, want)
	}
	if total.Cuts() != 50 {
		t.Errorf("Cuts() = %d, want 50 (ten counts of 5)", total.Cuts())
	}
}
