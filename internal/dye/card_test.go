package dye

import (
	"strings"
	"testing"
)

func TestBuildCardScalesAndCosts(t *testing.T) {
	b := fixture(t)
	r, _ := b.FindRecipe("R-001")
	card, err := b.BuildCard(r, KgToMass(MustDec("100")))
	if err != nil {
		t.Fatal(err)
	}
	if card.LiquorML != 800_000 || card.Liquor != "800.0" {
		t.Fatalf("liquor: %d %s", card.LiquorML, card.Liquor)
	}
	want := []struct {
		mg    Mass
		weigh string
		cost  Minor
		tax   Minor
	}{
		{2_000_000, "2.000 kg", 250000, 45000}, // 2 % of 100 kg; ₹1250/kg; 18 %
		{48_000_000, "48.000 kg", 38400, 1920}, // 60 g/L × 800 L; ₹8/kg; 5 %
		{16_000_000, "16.000 kg", 48000, 0},    // 20 g/L × 800 L; ₹30/kg; no tax entered
	}
	for i, w := range want {
		l := card.Lines[i]
		if l.Mg != w.mg || l.Weigh != w.weigh || l.Cost != w.cost || l.Tax != w.tax {
			t.Errorf("line %d: %+v, want %+v", i, l, w)
		}
	}
	if card.Subtotal != 336400 || card.Tax != 46920 || card.Total != 383320 || card.PerKg != 3364 {
		t.Fatalf("totals: sub %d tax %d total %d perKg %d", card.Subtotal, card.Tax, card.Total, card.PerKg)
	}
	if card.FabricKg != "100.000" || card.RecipeVersion != 1 || len(card.Steps) != 2 {
		t.Fatalf("card header: %+v", card)
	}
}

func TestDoseMassPaleShadeAndOddWeights(t *testing.T) {
	fabric := KgToMass(MustDec("12.345"))
	// 0.0035 % owf on 12.345 kg is 0.432075 g, weighed as 0.432 g.
	if got := DoseMass(Line{Amount: MustDec("0.0035"), Unit: UnitOWF}, fabric, 0); got != 432 {
		t.Fatalf("pale dose = %d mg", got)
	}
	// 1:6.5 on 12.345 kg is 80.2425 L.
	liquor := LiquorFor(fabric, MustDec("6.5"))
	if liquor != 80243 {
		t.Fatalf("liquor = %d mL", liquor)
	}
	// 0.5 g/L in that bath is 40.1215 g → 40.122 g (half rounds up).
	if got := DoseMass(Line{Amount: MustDec("0.5"), Unit: UnitGPL}, fabric, liquor); got != 40122 {
		t.Fatalf("g/L dose = %d mg", got)
	}
}

func TestBuildCardRefusals(t *testing.T) {
	b := fixture(t)
	r, _ := b.FindRecipe("R-001")
	if _, err := b.BuildCard(r, 0); err == nil {
		t.Error("zero weight should fail")
	}
	if _, err := b.BuildCard(r, MaxFabric+1); err == nil {
		t.Error("over 100 t should fail")
	}
	r.LiquorRatio = 0
	if _, err := b.BuildCard(r, 1000); err == nil {
		t.Error("no liquor ratio should fail")
	}
	r, _ = b.FindRecipe("R-001")
	r.Lines = append(r.Lines, Line{Chemical: "gone", Amount: 1, Unit: UnitOWF})
	if _, err := b.BuildCard(r, 1000); err == nil {
		t.Error("missing chemical should fail")
	}
}

func issue(t *testing.T, b *Book, kg, date string) Batch {
	t.Helper()
	batch, err := b.IssueBatch(IssueRequest{Recipe: "R-001", FabricKg: MustDec(kg), Date: date, Machine: "Soft-flow 2", Order: "PO-778"})
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

func TestIssueBatchNumbersLots(t *testing.T) {
	b := fixture(t)
	first := issue(t, b, "100", "2026-12-08")
	second := issue(t, b, "50", "2026-12-09")
	third := issue(t, b, "50", "2027-01-02")
	if first.Lot != "LOT-2026-0001" || second.Lot != "LOT-2026-0002" || third.Lot != "LOT-2027-0001" {
		t.Fatalf("lots: %s %s %s", first.Lot, second.Lot, third.Lot)
	}
	if first.Status != StatusPlanned || first.Card.Lines[0].Mg != 2_000_000 || first.Recipe.Version != 1 {
		t.Fatalf("batch: %+v", first)
	}
	// A hand-numbered lot that collides with the next automatic one is skipped over.
	if _, err := b.IssueBatch(IssueRequest{Recipe: "R-001", FabricKg: MustDec("10"), Date: "2026-12-10", Lot: "LOT-2026-0003"}); err != nil {
		t.Fatal(err)
	}
	if got := issue(t, b, "10", "2026-12-11"); got.Lot != "LOT-2026-0004" {
		t.Fatalf("after manual lot: %s", got.Lot)
	}
	if _, err := b.IssueBatch(IssueRequest{Recipe: "R-001", FabricKg: MustDec("10"), Date: "2026-12-10", Lot: "lot-2026-0003"}); err == nil {
		t.Fatal("a duplicate lot should be refused")
	}
}

func TestIssueBatchKeepsSnapshot(t *testing.T) {
	b := fixture(t)
	batch := issue(t, b, "100", "2026-12-08")
	changed := redRecipe()
	changed.Lines[0].Amount = MustDec("3")
	if _, err := b.PutRecipe(changed, "2026-12-09"); err != nil {
		t.Fatal(err)
	}
	// Prices change too; the old card must not.
	c, _ := b.FindChemical("rr195")
	c.PricePerKg = 999999
	b.PutChemical(c)
	got := b.Batches[b.FindBatch(batch.Lot)]
	if got.Recipe.Lines[0].Amount != MustDec("2") || got.Recipe.Version != 1 || got.Card.Lines[0].Cost != 250000 {
		t.Fatalf("snapshot changed: %+v", got.Recipe.Lines[0])
	}
}

func TestIssueBatchRefusals(t *testing.T) {
	b := fixture(t)
	cases := []IssueRequest{
		{Recipe: "nope", FabricKg: MustDec("1"), Date: today},
		{Recipe: "R-001", FabricKg: MustDec("1"), Date: "tomorrow"},
		{Recipe: "R-001", FabricKg: 0, Date: today},
		{Recipe: "R-001", FabricKg: MustDec("1"), Date: today, Lot: "bad lot"},
	}
	for i, c := range cases {
		if _, err := b.IssueBatch(c); err == nil {
			t.Errorf("case %d should be refused", i)
		}
	}
}

func TestRestrictedChemicalBlocksIssue(t *testing.T) {
	b := fixture(t)
	b.Settings.Restricted = []Restricted{{CAS: "497-19-8", Name: "test entry", Source: "buyer RSL 2026"}}
	_, err := b.IssueBatch(IssueRequest{Recipe: "R-001", FabricKg: MustDec("10"), Date: today})
	if err == nil || !strings.Contains(err.Error(), "497-19-8") {
		t.Fatalf("restricted chemical should block: %v", err)
	}
	if len(b.Batches) != 0 {
		t.Fatal("nothing should be logged")
	}
}

func TestRecordResult(t *testing.T) {
	b := fixture(t)
	batch := issue(t, b, "100", today)
	notes := "  second shift "
	got, err := b.RecordResult(ResultUpdate{
		Lot: batch.Lot, Status: StatusApproved,
		Weighed:   []ActualLine{{Chemical: "rr195", Mg: 2_010_000}},
		ResultLab: &Lab{L: 45.5, A: 57.8, B: 35.0},
		Notes:     &notes,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StatusApproved || got.ResultHex == "" || got.Notes != "second shift" || got.Additions == nil {
		t.Fatalf("recorded: %+v", got)
	}
	bad := []ResultUpdate{
		{Lot: "nope", Status: StatusDyed},
		{Lot: batch.Lot, Status: "done"},
		{Lot: batch.Lot, Status: StatusDyed, Weighed: []ActualLine{{Chemical: "salt", Mg: 1}, {Chemical: "salt", Mg: 1}}},
		{Lot: batch.Lot, Status: StatusDyed, Weighed: []ActualLine{{Chemical: "other", Mg: 1}}},
		{Lot: batch.Lot, Status: StatusDyed, Weighed: []ActualLine{{Chemical: "salt", Mg: -1}}},
		{Lot: batch.Lot, Status: StatusDyed, Additions: []ActualLine{{Chemical: "ghost", Mg: 1}}},
		{Lot: batch.Lot, Status: StatusDyed, Additions: []ActualLine{{Chemical: "rr195", Mg: 0}}},
		{Lot: batch.Lot, Status: StatusDyed, LiquorML: -1},
		{Lot: batch.Lot, Status: StatusDyed, Steps: []Step{{TempC: 200}}},
		{Lot: batch.Lot, Status: StatusDyed, ResultHex: "nothex"},
		{Lot: batch.Lot, Status: StatusDyed, ResultLab: &Lab{L: -5}},
	}
	for i, u := range bad {
		if _, err := b.RecordResult(u); err == nil {
			t.Errorf("update %d should be refused", i)
		}
	}
	if err := b.RemoveBatch(batch.Lot); err != nil || len(b.Batches) != 0 {
		t.Fatal("remove batch failed")
	}
	if err := b.RemoveBatch(batch.Lot); err == nil {
		t.Fatal("removing twice should fail")
	}
}
