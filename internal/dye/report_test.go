package dye

import (
	"strings"
	"testing"
)

func TestReportDeviations(t *testing.T) {
	b := fixture(t)
	batch := issue(t, b, "100", today)
	_, err := b.RecordResult(ResultUpdate{
		Lot: batch.Lot, Status: StatusApproved,
		Weighed: []ActualLine{
			{Chemical: "rr195", Mg: 2_010_000}, // +0.5 %, inside ±2 %
			{Chemical: "salt", Mg: 45_000_000}, // −6.25 %, outside
		},
		LiquorML:  880_000, // +10 %, outside ±5 %
		Steps:     []Step{{TempC: 60, Minutes: 30}, {TempC: 55, Minutes: 75}},
		Additions: []ActualLine{{Chemical: "rr195", Mg: 100_000}},
		ResultLab: &Lab{L: 45.2, A: 58.1, B: 35.4},
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.Report(batch.Lot)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Lines[0].Within || r.Lines[0].DiffPct != MustDec("0.5") {
		t.Errorf("dye line: %+v", r.Lines[0])
	}
	if r.Lines[1].Within || r.Lines[1].DiffPct != MustDec("-6.25") || r.Lines[1].DiffMg != -3_000_000 {
		t.Errorf("salt line: %+v", r.Lines[1])
	}
	if r.Lines[2].Recorded || !r.Lines[2].Within {
		t.Errorf("unweighed soda should be unrecorded and not flagged: %+v", r.Lines[2])
	}
	if r.LiquorOK || r.LiquorDiffPct != MustDec("10") || r.LiquorActual != "880.0" {
		t.Errorf("liquor: %+v", r)
	}
	if !r.Steps[0].TempOK || !r.Steps[0].TimeOK || r.Steps[1].TempOK || r.Steps[1].TimeOK {
		t.Errorf("steps: %+v", r.Steps)
	}
	if len(r.Additions) != 1 || r.Additions[0].OfTarget != MustDec("5") {
		t.Errorf("additions: %+v", r.Additions)
	}
	if r.RightFirstTime {
		t.Error("an approved lot with an addition is not right first time")
	}
	if r.Shade != "pass" || r.DeltaE == nil || *r.DeltaE != 0 || r.Approximate {
		t.Errorf("shade: %s %v", r.Shade, r.DeltaE)
	}
	// Flags: salt, liquor, step 2 temp, step 2 time, the addition.
	if len(r.Flags) != 5 {
		t.Errorf("flags (%d): %s", len(r.Flags), strings.Join(r.Flags, " | "))
	}
	// Achieved: 2.11 kg dye on 100 kg = 2.11 %; salt 45 kg in the actual 880 L
	// bath = 51.1364 g/L; soda unweighed so its target 16 kg / 880 L = 18.1818 g/L.
	wantAchieved := []Dec{MustDec("2.11"), MustDec("51.1364"), MustDec("18.1818")}
	for i, w := range wantAchieved {
		if r.Achieved[i].Amount != w {
			t.Errorf("achieved %d = %s, want %s", i, r.Achieved[i].Amount, w)
		}
	}
}

func TestReportShadeFailAndApprox(t *testing.T) {
	b := fixture(t)
	batch := issue(t, b, "10", today)
	b.RecordResult(ResultUpdate{Lot: batch.Lot, Status: StatusRejected, ResultLab: &Lab{L: 50, A: 50, B: 30}})
	r, _ := b.Report(batch.Lot)
	if r.Shade != "fail" || *r.DeltaE <= 1 || r.RightFirstTime {
		t.Fatalf("expected a fail: %+v", r)
	}

	// No spectro reading on the lot: a screen swatch gives an approximate answer.
	second := issue(t, b, "10", today)
	b.RecordResult(ResultUpdate{Lot: second.Lot, Status: StatusDyed, ResultHex: LabToHex(Lab{L: 45.2, A: 58.1, B: 35.4})})
	r2, _ := b.Report(second.Lot)
	if !r2.Approximate || r2.DeltaE == nil || *r2.DeltaE > 1 {
		t.Fatalf("approximate shade: %+v", r2)
	}

	// Nothing measured at all.
	third := issue(t, b, "10", today)
	r3, _ := b.Report(third.Lot)
	if r3.Shade != "not measured" || r3.DeltaE != nil || len(r3.Flags) != 0 {
		t.Fatalf("unmeasured: %+v", r3)
	}
	if _, err := b.Report("nope"); err == nil {
		t.Fatal("unknown lot should fail")
	}
}

func TestReportAdditionOffCard(t *testing.T) {
	b := fixture(t)
	if _, err := b.PutChemical(Chemical{ID: "ry145", Name: "Reactive Yellow 145", Kind: KindDye}); err != nil {
		t.Fatal(err)
	}
	batch := issue(t, b, "100", today)
	b.RecordResult(ResultUpdate{Lot: batch.Lot, Status: StatusApproved,
		Additions: []ActualLine{{Chemical: "ry145", Mg: 50_000}, {Chemical: "ry145", Mg: 25_000}}})
	r, _ := b.Report(batch.Lot)
	last := r.Achieved[len(r.Achieved)-1]
	if len(r.Achieved) != 4 || last.Chemical != "ry145" || last.Unit != UnitOWF || last.Amount != MustDec("0.075") {
		t.Fatalf("achieved: %+v", r.Achieved)
	}
	if r.Additions[0].OfTarget != 0 || r.Additions[0].Name != "Reactive Yellow 145" {
		t.Fatalf("off-card addition: %+v", r.Additions[0])
	}
}

func TestStatsRightFirstTime(t *testing.T) {
	b := fixture(t)
	rec := func(status string, adds []ActualLine, lab *Lab, date string) {
		batch := issue(t, b, "50", date)
		if _, err := b.RecordResult(ResultUpdate{Lot: batch.Lot, Status: status, Additions: adds, ResultLab: lab}); err != nil {
			t.Fatal(err)
		}
	}
	std := &Lab{L: 45.2, A: 58.1, B: 35.4}
	rec(StatusApproved, nil, std, "2026-11-01")
	rec(StatusApproved, nil, nil, "2026-11-05")
	rec(StatusApproved, []ActualLine{{Chemical: "rr195", Mg: 1000}}, nil, "2026-11-10")
	rec(StatusRejected, nil, nil, "2026-11-12")
	rec(StatusDyed, nil, nil, "2026-11-20") // not yet assessed
	s := b.Stats("r-001")
	if s.Lots != 5 || s.Assessed != 4 || s.Approved != 3 || s.RightFirstTime != 2 || s.RFTPct != MustDec("50") {
		t.Fatalf("stats: %+v", s)
	}
	if s.LastDate != "2026-11-20" || s.MeanDeltaE == nil || *s.MeanDeltaE != 0 {
		t.Fatalf("last / mean: %+v", s)
	}
	if empty := b.Stats("none"); empty.Lots != 0 || empty.RFTPct != 0 || empty.MeanDeltaE != nil {
		t.Fatalf("empty stats: %+v", empty)
	}
}

func TestCheckRecipeZDHCAndNames(t *testing.T) {
	b := fixture(t)
	r, _ := b.FindRecipe("R-001")
	if f := b.CheckRecipe(r); len(f) != 0 {
		t.Fatalf("clean recipe: %+v", f)
	}
	b.Settings.MinZDHCLevel = 2
	c, _ := b.FindChemical("salt")
	c.ZDHCLevel = 1
	b.PutChemical(c)
	c, _ = b.FindChemical("soda")
	c.ZDHCLevel = 3
	b.PutChemical(c)
	b.Settings.Restricted = []Restricted{{Name: "red 195", Source: "house list"}}
	f := b.CheckRecipe(r)
	// rr195: undeclared level + name match; salt: level 1 < 2; soda: fine.
	if len(f) != 3 {
		t.Fatalf("findings: %+v", f)
	}
	for _, x := range f {
		if x.Severity != SeverityWarn {
			t.Errorf("%+v should only warn", x)
		}
	}
	r.Lines = append(r.Lines, Line{Chemical: "ghost", Amount: 1, Unit: UnitOWF})
	if f := b.CheckRecipe(r); f[len(f)-1].Chemical != "ghost" {
		t.Fatalf("unknown chemical: %+v", f)
	}
}
