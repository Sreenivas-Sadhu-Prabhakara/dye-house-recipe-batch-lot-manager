// Package dye holds the dye house's recipe book, batch cards and lot log as
// pure logic: no files, no network, no clock except where a caller passes a
// date in. Every quantity is an integer — milligrams of chemical, millilitres
// of liquor, minor currency units (paise or centavos) — or an exact decimal
// with four places, so a recipe scaled to a 400 kg lot weighs out the same
// grams every time and never drifts on a binary fraction.
package dye

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// DecScale is how many units of a Dec make one: four decimal places.
const DecScale = 10000

// Dec is an exact decimal with four places, held as a count of
// ten-thousandths. It is used for dye percentages (0.0035 % owf is a real
// pale-shade dose), grams per litre, liquor ratios, kilograms of fabric and
// percentage rates.
type Dec int64

// ParseDec reads "1.25", "0.0035", "1,250.5" or "" (zero). It never goes
// through a float. More than four decimal places is refused rather than
// silently rounded, because a dose typed with five places means the dyer
// expects five places to matter.
func ParseDec(raw string) (Dec, error) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	if s == "" {
		return 0, nil
	}
	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		s = s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	if !allDigits(whole) || !allDigits(frac) {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	if len(frac) > 4 {
		return 0, fmt.Errorf("%q has more than four decimal places", raw)
	}
	if whole == "" {
		whole = "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > (1<<62)/DecScale {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	f := int64(0)
	if frac != "" {
		f, _ = strconv.ParseInt(frac+strings.Repeat("0", 4-len(frac)), 10, 64)
	}
	v := w*DecScale + f
	if neg {
		v = -v
	}
	return Dec(v), nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// MustDec is ParseDec for constants and tests.
func MustDec(s string) Dec {
	d, err := ParseDec(s)
	if err != nil {
		panic(err)
	}
	return d
}

// String prints the shortest exact form: "2", "1.25", "0.0035", "-0.5".
func (d Dec) String() string {
	v := int64(d)
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	whole, frac := v/DecScale, v%DecScale
	if frac == 0 {
		return sign + strconv.FormatInt(whole, 10)
	}
	f := strings.TrimRight(fmt.Sprintf("%04d", frac), "0")
	return sign + strconv.FormatInt(whole, 10) + "." + f
}

// Places prints the value rounded half away from zero to n places (0–4),
// keeping trailing zeros: Places(2) of 1.5 is "1.50".
func (d Dec) Places(n int) string {
	if n < 0 || n > 4 {
		n = 4
	}
	step := int64(1)
	for i := 0; i < 4-n; i++ {
		step *= 10
	}
	v := MulDiv(int64(d), 1, step) // rounded count of 10^-n units
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	if n == 0 {
		return sign + strconv.FormatInt(v, 10)
	}
	unit := int64(DecScale / step)
	return fmt.Sprintf("%s%d.%0*d", sign, v/unit, n, v%unit)
}

// MarshalJSON writes a Dec as a JSON string, so no client ever parses a dose
// into a float on the way in.
func (d Dec) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON accepts "1.25" or 1.25; either way the text is parsed exactly.
func (d *Dec) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "null" {
		*d = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
	}
	v, err := ParseDec(s)
	if err != nil {
		return err
	}
	*d = v
	return nil
}

// MulDiv returns a*b/c rounded half away from zero, computed exactly so no
// intermediate product can overflow. It panics on c == 0; every caller checks
// the divisor first.
func MulDiv(a, b, c int64) int64 {
	if c == 0 {
		panic("dye: MulDiv by zero")
	}
	n := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	d := big.NewInt(c)
	neg := (n.Sign() < 0) != (d.Sign() < 0)
	n.Abs(n)
	d.Abs(d)
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if r.Lsh(r, 1).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q.Int64()
}

// Mass is a weight in milligrams. A dyer weighs dyes to a hundredth of a gram
// and salt by the kilogram; milligrams hold both without a fraction.
type Mass int64

// KgToMass turns a weight in kilograms (an exact Dec) into milligrams. One
// ten-thousandth of a kilogram is 100 mg.
func KgToMass(kg Dec) Mass { return Mass(int64(kg) * 100) }

// Grams prints the mass in grams with three decimals: "12.345".
func (m Mass) Grams() string { return Dec(MulDiv(int64(m), 10, 1)).Places(3) }

// Kg prints the mass in kilograms with three decimals: "48.000".
func (m Mass) Kg() string { return Dec(MulDiv(int64(m), 1, 100)).Places(3) }

// Label is the mass in the unit a dyer would weigh it in: grams under a
// kilogram, kilograms from there up.
func (m Mass) Label() string {
	if m < 0 {
		return "-" + (-m).Label()
	}
	if m < 1_000_000 {
		return m.Grams() + " g"
	}
	return m.Kg() + " kg"
}

// ParseGrams reads a weighed amount typed in grams ("12.35") into milligrams.
func ParseGrams(raw string) (Mass, error) {
	d, err := ParseDec(raw)
	if err != nil {
		return 0, err
	}
	if d < 0 {
		return 0, errors.New("a weight cannot be negative")
	}
	return Mass(MulDiv(int64(d), 1, 10)), nil
}

// Minor is money in minor units: paise in India, centavos in the Philippines.
type Minor int64

// ParseMoney reads "1250.50" into minor units, refusing more than two places.
func ParseMoney(raw string) (Minor, error) {
	d, err := ParseDec(raw)
	if err != nil {
		return 0, err
	}
	if int64(d)%100 != 0 {
		return 0, fmt.Errorf("%q has more than two decimal places", raw)
	}
	return Minor(int64(d) / 100), nil
}

// String prints minor units as a plain amount: "1250.50".
func (m Minor) String() string { return Dec(int64(m) * 100).Places(2) }

// MarshalJSON writes money as a decimal string, "1250.50", so the data file
// reads as rupees or pesos and no client turns it into a float.
func (m Minor) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

// UnmarshalJSON accepts "1250.50" or 1250.50, parsed exactly, at most two places.
func (m *Minor) UnmarshalJSON(data []byte) error {
	var d Dec
	if err := d.UnmarshalJSON(data); err != nil {
		return err
	}
	if int64(d)%100 != 0 {
		return fmt.Errorf("%s has more than two decimal places", d)
	}
	*m = Minor(int64(d) / 100)
	return nil
}
