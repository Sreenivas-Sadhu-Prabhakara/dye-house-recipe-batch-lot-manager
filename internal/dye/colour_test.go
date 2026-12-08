package dye

import (
	"math"
	"testing"
)

// Worked pairs from Sharma, Wu and Dalal, "The CIEDE2000 color-difference
// formula: implementation notes, supplementary test data, and mathematical
// observations" (Color Research & Application, 2005).
func TestDeltaE2000SharmaPairs(t *testing.T) {
	cases := []struct {
		p, q Lab
		want float64
	}{
		{Lab{50, 2.6772, -79.7751}, Lab{50, 0, -82.7485}, 2.0425},
		{Lab{50, 3.1571, -77.2803}, Lab{50, 0, -82.7485}, 2.8615},
		{Lab{50, 2.8361, -74.0200}, Lab{50, 0, -82.7485}, 3.4412},
		{Lab{50, 0, 0}, Lab{50, -1, 2}, 2.3669},
		{Lab{50, 2.5, 0}, Lab{73, 25, -18}, 27.1492},
		{Lab{50, 2.5, 0}, Lab{61, -5, 29}, 22.8977},
		{Lab{50, 2.5, 0}, Lab{56, -27, -3}, 31.9030},
		{Lab{50, 2.5, 0}, Lab{58, 24, 15}, 19.4535},
		{Lab{50, 2.5, 0}, Lab{50, 3.1736, 0.5854}, 1.0000},
		{Lab{60.2574, -34.0099, 36.2677}, Lab{60.4626, -34.1751, 39.4387}, 1.2644},
	}
	for i, c := range cases {
		got := DeltaE2000(c.p, c.q)
		if math.Abs(got-c.want) > 1e-4 {
			t.Errorf("pair %d: ΔE00 = %.4f, want %.4f", i+1, got, c.want)
		}
		if back := DeltaE2000(c.q, c.p); math.Abs(back-got) > 1e-9 {
			t.Errorf("pair %d: not symmetric (%.6f vs %.6f)", i+1, got, back)
		}
	}
	if d := DeltaE2000(Lab{40, 10, -20}, Lab{40, 10, -20}); d != 0 {
		t.Errorf("identical colours: %v", d)
	}
}

func TestDeltaE76(t *testing.T) {
	if d := DeltaE76(Lab{50, 0, 0}, Lab{53, 4, 0}); d != 5 {
		t.Fatalf("ΔE76 = %v, want 5", d)
	}
}

func TestHexToLab(t *testing.T) {
	cases := []struct {
		hex  string
		want Lab
	}{
		{"#ffffff", Lab{100, 0, 0}},
		{"#000000", Lab{0, 0, 0}},
		{"#ff0000", Lab{53.24, 80.09, 67.20}},
		{"0000ff", Lab{32.30, 79.19, -107.86}},
	}
	for _, c := range cases {
		got, err := HexToLab(c.hex)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(got.L-c.want.L) > 0.05 || math.Abs(got.A-c.want.A) > 0.05 || math.Abs(got.B-c.want.B) > 0.05 {
			t.Errorf("%s → %+v, want %+v", c.hex, got, c.want)
		}
	}
	for _, bad := range []string{"", "#fff", "#gggggg", "12345678"} {
		if _, err := HexToLab(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestLabToHexRoundTrip(t *testing.T) {
	for _, hex := range []string{"#1f3a8a", "#7e22ce", "#c2410c", "#0f766e", "#ffffff", "#000000", "#808080"} {
		lab, _ := HexToLab(hex)
		if got := LabToHex(lab); got != hex {
			t.Errorf("round trip %s → %s", hex, got)
		}
	}
	// Out of gamut is clamped, not wrapped.
	if got := LabToHex(Lab{50, 127, 127}); len(got) != 7 {
		t.Errorf("clamped hex %q", got)
	}
}

func TestLabValidate(t *testing.T) {
	if err := (Lab{50, 10, -10}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Lab{{-1, 0, 0}, {101, 0, 0}, {50, 200, 0}, {math.NaN(), 0, 0}} {
		if err := bad.Validate(); err == nil {
			t.Errorf("%+v should fail", bad)
		}
	}
}
