package dye

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Lab is a colour in CIE 1976 L*a*b*, the space a spectrophotometer reports
// and a buyer's shade standard is approved in. Colour is a measurement, not
// money, so it is held in floats.
type Lab struct {
	L float64 `json:"l"`
	A float64 `json:"a"`
	B float64 `json:"b"`
}

// Validate refuses readings no instrument would give.
func (c Lab) Validate() error {
	for _, v := range []float64{c.L, c.A, c.B} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("a colour reading must be a number")
		}
	}
	if c.L < 0 || c.L > 100 {
		return fmt.Errorf("L* of %g is outside 0–100", c.L)
	}
	if math.Abs(c.A) > 128 || math.Abs(c.B) > 128 {
		return fmt.Errorf("a* and b* must be within ±128 (got %g, %g)", c.A, c.B)
	}
	return nil
}

// D65 reference white, 2° observer, scaled to Y = 100.
const (
	whiteX = 95.047
	whiteY = 100.0
	whiteZ = 108.883
)

// ParseHex reads "#1f3a8a" or "1f3a8a".
func ParseHex(raw string) (r, g, b uint8, err error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return 0, 0, 0, fmt.Errorf("%q is not a #RRGGBB colour", raw)
	}
	v, perr := strconv.ParseUint(s, 16, 32)
	if perr != nil {
		return 0, 0, 0, fmt.Errorf("%q is not a #RRGGBB colour", raw)
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), nil
}

// HexToLab converts an sRGB swatch to L*a*b* (D65). A colour picked on a
// screen is an approximation of a dyed fabric, never a measurement of one;
// callers mark results found this way as approximate.
func HexToLab(hex string) (Lab, error) {
	r, g, b, err := ParseHex(hex)
	if err != nil {
		return Lab{}, err
	}
	lin := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	R, G, B := lin(r), lin(g), lin(b)
	x := (0.4124564*R + 0.3575761*G + 0.1804375*B) * 100
	y := (0.2126729*R + 0.7151522*G + 0.0721750*B) * 100
	z := (0.0193339*R + 0.1191920*G + 0.9503041*B) * 100
	f := func(t float64) float64 {
		if t > 216.0/24389.0 {
			return math.Cbrt(t)
		}
		return (24389.0/27.0*t + 16) / 116
	}
	fx, fy, fz := f(x/whiteX), f(y/whiteY), f(z/whiteZ)
	return Lab{L: 116*fy - 16, A: 500 * (fx - fy), B: 200 * (fy - fz)}, nil
}

// LabToHex is the inverse, clamped into the sRGB gamut, used only to paint a
// swatch beside a measured reading.
func LabToHex(c Lab) string {
	fy := (c.L + 16) / 116
	fx := fy + c.A/500
	fz := fy - c.B/200
	inv := func(t float64) float64 {
		if t*t*t > 216.0/24389.0 {
			return t * t * t
		}
		return (116*t - 16) / (24389.0 / 27.0)
	}
	x, y, z := inv(fx)*whiteX/100, inv(fy)*whiteY/100, inv(fz)*whiteZ/100
	R := 3.2404542*x - 1.5371385*y - 0.4985314*z
	G := -0.9692660*x + 1.8760108*y + 0.0415560*z
	B := 0.0556434*x - 0.2040259*y + 1.0572252*z
	gamma := func(v float64) uint8 {
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255))
	}
	return fmt.Sprintf("#%02x%02x%02x", gamma(R), gamma(G), gamma(B))
}

// DeltaE76 is the straight-line distance in L*a*b* (CIE 1976).
func DeltaE76(p, q Lab) float64 {
	return math.Sqrt(sq(p.L-q.L) + sq(p.A-q.A) + sq(p.B-q.B))
}

func sq(v float64) float64 { return v * v }

// DeltaE2000 is the CIEDE2000 colour difference (CIE 142-2001) with the
// parametric factors kL = kC = kH = 1. It is the figure most shade
// approvals are now quoted in. Implemented after Sharma, Wu and Dalal (2005),
// and tested against their published worked pairs.
func DeltaE2000(p, q Lab) float64 {
	const deg = math.Pi / 180
	c1 := math.Hypot(p.A, p.B)
	c2 := math.Hypot(q.A, q.B)
	cBar7 := math.Pow((c1+c2)/2, 7)
	g := 0.5 * (1 - math.Sqrt(cBar7/(cBar7+math.Pow(25, 7))))
	a1, a2 := (1+g)*p.A, (1+g)*q.A
	C1, C2 := math.Hypot(a1, p.B), math.Hypot(a2, q.B)
	hue := func(b, a float64) float64 {
		if a == 0 && b == 0 {
			return 0
		}
		h := math.Atan2(b, a) / deg
		if h < 0 {
			h += 360
		}
		return h
	}
	h1, h2 := hue(p.B, a1), hue(q.B, a2)

	dL := q.L - p.L
	dC := C2 - C1
	var dh float64
	if C1*C2 != 0 {
		dh = h2 - h1
		if dh > 180 {
			dh -= 360
		} else if dh < -180 {
			dh += 360
		}
	}
	dH := 2 * math.Sqrt(C1*C2) * math.Sin(dh/2*deg)

	LBar := (p.L + q.L) / 2
	CBar := (C1 + C2) / 2
	var hBar float64
	switch {
	case C1*C2 == 0:
		hBar = h1 + h2
	case math.Abs(h1-h2) <= 180:
		hBar = (h1 + h2) / 2
	case h1+h2 < 360:
		hBar = (h1 + h2 + 360) / 2
	default:
		hBar = (h1 + h2 - 360) / 2
	}
	t := 1 - 0.17*math.Cos((hBar-30)*deg) + 0.24*math.Cos(2*hBar*deg) +
		0.32*math.Cos((3*hBar+6)*deg) - 0.20*math.Cos((4*hBar-63)*deg)
	dTheta := 30 * math.Exp(-sq((hBar-275)/25))
	CBar7 := math.Pow(CBar, 7)
	rc := 2 * math.Sqrt(CBar7/(CBar7+math.Pow(25, 7)))
	sl := 1 + 0.015*sq(LBar-50)/math.Sqrt(20+sq(LBar-50))
	sc := 1 + 0.045*CBar
	sh := 1 + 0.015*CBar*t
	rt := -math.Sin(2*dTheta*deg) * rc
	return math.Sqrt(sq(dL/sl) + sq(dC/sc) + sq(dH/sh) + rt*(dC/sc)*(dH/sh))
}
