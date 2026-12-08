package dye

import (
	"encoding/json"
	"testing"
)

func TestParseDec(t *testing.T) {
	good := map[string]Dec{
		"":         0,
		"0":        0,
		"2":        20000,
		"1.25":     12500,
		"0.0035":   35,
		".5":       5000,
		"1,250.5":  12505000,
		"-0.5":     -5000,
		" 60 ":     600000,
		"100.0000": 1000000,
	}
	for in, want := range good {
		got, err := ParseDec(in)
		if err != nil || got != want {
			t.Errorf("ParseDec(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"abc", "1.23456", "1e3", "1.2.3", "-", ".", "99999999999999999999"} {
		if _, err := ParseDec(in); err == nil {
			t.Errorf("ParseDec(%q) should fail", in)
		}
	}
}

func TestDecString(t *testing.T) {
	cases := map[Dec]string{0: "0", 20000: "2", 12500: "1.25", 35: "0.0035", -5000: "-0.5"}
	for d, want := range cases {
		if got := d.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", d, got, want)
		}
	}
	if got := MustDec("1.005").Places(2); got != "1.01" {
		t.Errorf("Places half-up: got %s", got)
	}
	if got := MustDec("-1.005").Places(2); got != "-1.01" {
		t.Errorf("Places half away from zero: got %s", got)
	}
	if got := MustDec("2").Places(3); got != "2.000" {
		t.Errorf("Places keeps zeros: got %s", got)
	}
	if got := MustDec("2.5").Places(0); got != "3" {
		t.Errorf("Places(0): got %s", got)
	}
}

func TestDecJSON(t *testing.T) {
	var v struct {
		A Dec `json:"a"`
		B Dec `json:"b"`
	}
	if err := json.Unmarshal([]byte(`{"a":"0.0035","b":1.1}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != 35 || v.B != 11000 {
		t.Fatalf("got %d %d", v.A, v.B)
	}
	out, _ := json.Marshal(v)
	if string(out) != `{"a":"0.0035","b":"1.1"}` {
		t.Fatalf("marshal: %s", out)
	}
	if err := json.Unmarshal([]byte(`{"a":"1.00001"}`), &v); err == nil {
		t.Fatal("five places should be refused")
	}
}

func TestMulDivRounding(t *testing.T) {
	cases := [][4]int64{
		{5, 1, 10, 1}, {4, 1, 10, 0}, {15, 1, 10, 2}, {-5, 1, 10, -1}, {-4, 1, 10, 0},
		{1 << 62, 4, 8, 1 << 61}, // product overflows int64 but the answer does not
	}
	for _, c := range cases {
		if got := MulDiv(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("MulDiv(%d,%d,%d) = %d, want %d", c[0], c[1], c[2], got, c[3])
		}
	}
}

func TestMassAndMoney(t *testing.T) {
	if got := KgToMass(MustDec("12.345")); got != 12_345_000 {
		t.Fatalf("KgToMass = %d", got)
	}
	if got := Mass(432).Label(); got != "0.432 g" {
		t.Errorf("Label small = %q", got)
	}
	if got := Mass(48_000_000).Label(); got != "48.000 kg" {
		t.Errorf("Label large = %q", got)
	}
	if got := Mass(-1500).Label(); got != "-1.500 g" {
		t.Errorf("Label negative = %q", got)
	}
	if m, err := ParseGrams("12.35"); err != nil || m != 12350 {
		t.Errorf("ParseGrams = %d, %v", m, err)
	}
	if _, err := ParseGrams("-1"); err == nil {
		t.Error("negative grams should fail")
	}
	if m, err := ParseMoney("1250.50"); err != nil || m != 125050 {
		t.Errorf("ParseMoney = %d, %v", m, err)
	}
	if _, err := ParseMoney("1.005"); err == nil {
		t.Error("three places of money should fail")
	}
	var price struct {
		P Minor `json:"p"`
	}
	if err := json.Unmarshal([]byte(`{"p":"1250.5"}`), &price); err != nil || price.P != 125050 {
		t.Errorf("Minor JSON in = %d, %v", price.P, err)
	}
	if out, _ := json.Marshal(price); string(out) != `{"p":"1250.50"}` {
		t.Errorf("Minor JSON out = %s", out)
	}
	if err := json.Unmarshal([]byte(`{"p":"1.001"}`), &price); err == nil {
		t.Error("three places of money in JSON should fail")
	}
	if got := Minor(336400).String(); got != "3364.00" {
		t.Errorf("Minor.String = %q", got)
	}
}
