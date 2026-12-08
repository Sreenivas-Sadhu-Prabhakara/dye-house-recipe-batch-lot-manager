package dye

import "testing"

func searchFixture(t *testing.T) *Book {
	t.Helper()
	b := fixture(t)
	if _, err := b.PutChemical(Chemical{ID: "rb5", Name: "Reactive Black 5", Kind: KindDye}); err != nil {
		t.Fatal(err)
	}
	navy := Recipe{Code: "R-002", Name: "Deep Navy", Buyer: "Acme Garments", Substrate: "cotton woven", DyeClass: "reactive",
		Lab: &Lab{L: 20, A: 2, B: -18}, LiquorRatio: MustDec("6"),
		Lines: []Line{{Chemical: "rb5", Amount: MustDec("6"), Unit: UnitOWF}}}
	coral := Recipe{Code: "R-003", Name: "Coral", Buyer: "Lakbay Apparel", Substrate: "polyester", DyeClass: "disperse",
		Hex: "#f08070", LiquorRatio: MustDec("10"),
		Lines: []Line{{Chemical: "rr195", Amount: MustDec("0.8"), Unit: UnitOWF}}}
	plain := Recipe{Code: "R-004", Name: "Unmeasured", LiquorRatio: MustDec("8"),
		Lines: []Line{{Chemical: "rr195", Amount: MustDec("1"), Unit: UnitOWF}}}
	for _, r := range []Recipe{navy, coral, plain} {
		if _, err := b.PutRecipe(r, today); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func TestSearchByLab(t *testing.T) {
	b := searchFixture(t)
	hits, err := b.Search(SearchQuery{Lab: &Lab{L: 46, A: 57, B: 34}})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 4 || hits[0].Code != "R-001" || hits[0].Basis != "standard" || hits[0].Approximate {
		t.Fatalf("closest first: %+v", hits)
	}
	if hits[3].Code != "R-004" || hits[3].DeltaE != nil {
		t.Fatalf("unmeasured recipe should come last: %+v", hits[3])
	}
	if hits[1].Code != "R-003" || !hits[1].Approximate {
		t.Fatalf("coral is only a swatch and should be marked approximate: %+v", hits[1])
	}
	if hits[0].Hex == "" {
		t.Fatal("a swatch should be derived from the standard")
	}
}

func TestSearchUsesApprovedLots(t *testing.T) {
	b := searchFixture(t)
	batch := issue(t, b, "20", today)
	got := &Lab{L: 48, A: 55, B: 30}
	b.RecordResult(ResultUpdate{Lot: batch.Lot, Status: StatusApproved, ResultLab: got})
	hits, _ := b.Search(SearchQuery{Lab: got, Limit: 1})
	if len(hits) != 1 || hits[0].Code != "R-001" || hits[0].Basis != "lot "+batch.Lot || *hits[0].DeltaE != 0 {
		t.Fatalf("approved lot should be the closest record: %+v", hits)
	}
	if hits[0].Stats.Approved != 1 {
		t.Fatalf("stats on hit: %+v", hits[0].Stats)
	}
	// A rejected lot is never offered as a match.
	b.Batches[0].Status = StatusRejected
	hits, _ = b.Search(SearchQuery{Lab: got, Limit: 1})
	if hits[0].Basis != "standard" {
		t.Fatalf("rejected lot used: %+v", hits[0])
	}
}

func TestSearchByHexAndText(t *testing.T) {
	b := searchFixture(t)
	hits, err := b.Search(SearchQuery{Hex: "#1a1f3a"})
	if err != nil {
		t.Fatal(err)
	}
	if hits[0].Code != "R-002" || !hits[0].Approximate {
		t.Fatalf("navy by swatch: %+v", hits[0])
	}
	hits, _ = b.Search(SearchQuery{Text: "acme REACTIVE"})
	if len(hits) != 2 || hits[0].Code != "R-001" || hits[1].Code != "R-002" {
		t.Fatalf("text: %+v", hits)
	}
	hits, _ = b.Search(SearchQuery{Text: "black 5"}) // matches a chemical in the recipe
	if len(hits) != 1 || hits[0].Code != "R-002" {
		t.Fatalf("chemical text: %+v", hits)
	}
	hits, _ = b.Search(SearchQuery{Substrate: "poly"})
	if len(hits) != 1 || hits[0].Code != "R-003" {
		t.Fatalf("substrate: %+v", hits)
	}
	if _, err := b.Search(SearchQuery{Hex: "zzz"}); err == nil {
		t.Fatal("bad hex should fail")
	}
	if _, err := b.Search(SearchQuery{Lab: &Lab{L: 200}}); err == nil {
		t.Fatal("bad Lab should fail")
	}
}
