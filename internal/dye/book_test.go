package dye

import (
	"strings"
	"testing"
)

const today = "2026-12-08"

// fixture is a small reactive-dye house: one red dye, salt and soda ash, and
// one recipe at 1:8. The prices and tax rates are test inputs, not claims
// about any real invoice.
func fixture(t *testing.T) *Book {
	t.Helper()
	b := New()
	for _, c := range []Chemical{
		{ID: "rr195", Name: "Reactive Red 195", Kind: KindDye, CIName: "C.I. Reactive Red 195", PricePerKg: 125000, TaxRate: MustDec("18")},
		{ID: "salt", Name: "Common salt", Kind: KindAuxiliary, CAS: []string{"7647-14-5"}, PricePerKg: 800, TaxRate: MustDec("5")},
		{ID: "soda", Name: "Soda ash", Kind: KindAuxiliary, CAS: []string{"497-19-8"}, PricePerKg: 3000},
	} {
		if _, err := b.PutChemical(c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.PutRecipe(redRecipe(), today); err != nil {
		t.Fatal(err)
	}
	return b
}

func redRecipe() Recipe {
	return Recipe{
		Code: "R-001", Name: "Tomato Red", Buyer: "Acme Garments", ShadeCard: "AC-RD-12",
		Substrate: "cotton knit", DyeClass: "reactive",
		Lab:         &Lab{L: 45.2, A: 58.1, B: 35.4},
		LiquorRatio: MustDec("8"),
		Lines: []Line{
			{Chemical: "rr195", Amount: MustDec("2"), Unit: UnitOWF},
			{Chemical: "salt", Amount: MustDec("60"), Unit: UnitGPL},
			{Chemical: "soda", Amount: MustDec("20"), Unit: UnitGPL},
		},
		Steps: []Step{
			{Name: "Exhaust", TempC: 60, Minutes: 30},
			{Name: "Fix", TempC: 60, Minutes: 60, PH: MustDec("10.8")},
		},
	}
}

func TestValidCAS(t *testing.T) {
	for _, ok := range []string{"7732-18-5", "7647-14-5", "497-19-8", "50-00-0", "25154-52-3"} {
		if !ValidCAS(ok) {
			t.Errorf("%s should be valid", ok)
		}
	}
	for _, bad := range []string{"7732-18-6", "7732185", "1-00-0", "abc-de-f", ""} {
		if ValidCAS(bad) {
			t.Errorf("%s should be invalid", bad)
		}
	}
}

func TestPutChemicalValidation(t *testing.T) {
	b := New()
	bad := []Chemical{
		{ID: "Has Space", Name: "x", Kind: KindDye},
		{ID: "x", Name: "", Kind: KindDye},
		{ID: "x", Name: "x", Kind: "pigment"},
		{ID: "x", Name: "x", Kind: KindDye, PricePerKg: -1},
		{ID: "x", Name: "x", Kind: KindDye, TaxRate: MustDec("101")},
		{ID: "x", Name: "x", Kind: KindDye, ZDHCLevel: 4},
		{ID: "x", Name: "x", Kind: KindDye, CAS: []string{"7732-18-6"}},
	}
	for i, c := range bad {
		if _, err := b.PutChemical(c); err == nil {
			t.Errorf("case %d should be refused", i)
		}
	}
	c, err := b.PutChemical(Chemical{ID: " WATER ", Name: "Water", Kind: KindAuxiliary, CAS: []string{"7732-18-5", " "}})
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != "water" || len(c.CAS) != 1 {
		t.Fatalf("normalised chemical: %+v", c)
	}
	// Same ID replaces.
	if _, err := b.PutChemical(Chemical{ID: "water", Name: "Soft water", Kind: KindAuxiliary}); err != nil {
		t.Fatal(err)
	}
	if len(b.Chemicals) != 1 || b.Chemicals[0].Name != "Soft water" {
		t.Fatalf("replace: %+v", b.Chemicals)
	}
}

func TestRemoveChemicalInUse(t *testing.T) {
	b := fixture(t)
	if err := b.RemoveChemical("salt"); err == nil || !strings.Contains(err.Error(), "R-001") {
		t.Fatalf("removing a chemical in use: %v", err)
	}
	if _, err := b.PutChemical(Chemical{ID: "spare", Name: "Spare", Kind: KindAuxiliary}); err != nil {
		t.Fatal(err)
	}
	if err := b.RemoveChemical("spare"); err != nil {
		t.Fatal(err)
	}
	if err := b.RemoveChemical("spare"); err == nil {
		t.Fatal("removing twice should fail")
	}
}

func TestRecipeValidation(t *testing.T) {
	b := fixture(t)
	mutate := []func(*Recipe){
		func(r *Recipe) { r.Code = "" },
		func(r *Recipe) { r.Code = "has space" },
		func(r *Recipe) { r.Name = " " },
		func(r *Recipe) { r.LiquorRatio = 0 },
		func(r *Recipe) { r.LiquorRatio = MustDec("101") },
		func(r *Recipe) { r.Lines = nil },
		func(r *Recipe) { r.Lines[0].Chemical = "nope" },
		func(r *Recipe) { r.Lines[0].Amount = 0 },
		func(r *Recipe) { r.Lines[0].Unit = "kg" },
		func(r *Recipe) { r.Lines[0].Amount = MustDec("101") },
		func(r *Recipe) { r.Lines[1].Amount = MustDec("1001") },
		func(r *Recipe) { r.Lines = append(r.Lines, r.Lines[0]) },
		func(r *Recipe) { r.Steps[0].TempC = 150 },
		func(r *Recipe) { r.Steps[0].Minutes = -1 },
		func(r *Recipe) { r.Steps[0].PH = MustDec("15") },
		func(r *Recipe) { r.Lab = &Lab{L: 120} },
		func(r *Recipe) { r.Hex = "red" },
		func(r *Recipe) { r.Tolerance = MustDec("25") },
	}
	for i, m := range mutate {
		r := redRecipe()
		m(&r)
		if _, err := b.PutRecipe(r, today); err == nil {
			t.Errorf("mutation %d should be refused", i)
		}
	}
	r := redRecipe()
	if _, err := b.PutRecipe(r, "08/12/2026"); err == nil {
		t.Error("a bad date should be refused")
	}
}

func TestRecipeVersioning(t *testing.T) {
	b := fixture(t)
	r, _ := b.FindRecipe("r-001") // lookup ignores case
	if r.Version != 1 || r.Updated != today {
		t.Fatalf("first save: v%d %s", r.Version, r.Updated)
	}
	// Saving the same content again does not bump the version.
	same, err := b.PutRecipe(redRecipe(), "2026-12-09")
	if err != nil {
		t.Fatal(err)
	}
	if same.Version != 1 || same.Updated != today {
		t.Fatalf("unchanged save bumped: v%d %s", same.Version, same.Updated)
	}
	changed := redRecipe()
	changed.Code = "r-001" // case-insensitive match keeps the stored spelling
	changed.Lines[0].Amount = MustDec("2.1")
	got, err := b.PutRecipe(changed, "2026-12-10")
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 || got.Updated != "2026-12-10" || got.Code != "R-001" {
		t.Fatalf("changed save: %+v", got)
	}
	if len(b.Recipes) != 1 {
		t.Fatalf("recipes: %d", len(b.Recipes))
	}
	if err := b.RemoveRecipe("R-001"); err != nil || len(b.Recipes) != 0 {
		t.Fatal("remove failed")
	}
	if err := b.RemoveRecipe("R-001"); err == nil {
		t.Fatal("removing twice should fail")
	}
}

func TestHexNormalised(t *testing.T) {
	b := fixture(t)
	r := redRecipe()
	r.Hex = "C0392B"
	got, err := b.PutRecipe(r, today)
	if err != nil {
		t.Fatal(err)
	}
	if got.Hex != "#c0392b" {
		t.Fatalf("hex = %q", got.Hex)
	}
}

func TestSettingsValidate(t *testing.T) {
	if err := DefaultSettings().Validate(); err != nil {
		t.Fatal(err)
	}
	mutate := []func(*Settings){
		func(s *Settings) { s.WeighTolerance = -1 },
		func(s *Settings) { s.LiquorTolerance = MustDec("101") },
		func(s *Settings) { s.TempTolerance = 60 },
		func(s *Settings) { s.ShadeTolerance = 0 },
		func(s *Settings) { s.DefaultTaxRate = MustDec("150") },
		func(s *Settings) { s.MinZDHCLevel = 5 },
		func(s *Settings) { s.LotPrefix = "has space" },
		func(s *Settings) { s.Restricted = []Restricted{{}} },
		func(s *Settings) { s.Restricted = []Restricted{{CAS: "50-00-1"}} },
	}
	for i, m := range mutate {
		s := DefaultSettings()
		m(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("settings mutation %d should fail", i)
		}
	}
}

func TestNormaliseFillsGaps(t *testing.T) {
	b := &Book{}
	b.Normalise()
	if b.Settings.Currency != "INR" || b.Settings.LotPrefix != "LOT" || b.Settings.ShadeTolerance != MustDec("1") ||
		b.Chemicals == nil || b.Recipes == nil || b.Batches == nil || b.NextLot == nil || b.Settings.Restricted == nil {
		t.Fatalf("normalise: %+v", b)
	}
}
