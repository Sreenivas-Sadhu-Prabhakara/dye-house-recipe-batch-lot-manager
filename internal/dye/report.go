package dye

import (
	"fmt"
	"math"
	"strings"
)

// LineDeviation compares one weighed ingredient with its card.
type LineDeviation struct {
	Chemical string `json:"chemical"`
	Name     string `json:"name"`
	TargetMg Mass   `json:"targetMg"`
	Target   string `json:"target"`
	Recorded bool   `json:"recorded"`
	ActualMg Mass   `json:"actualMg"`
	Actual   string `json:"actual"`
	DiffMg   Mass   `json:"diffMg"`
	DiffPct  Dec    `json:"diffPct"`
	Within   bool   `json:"within"`
}

// StepDeviation compares one stage of the cycle with the recipe.
type StepDeviation struct {
	Step          int    `json:"step"`
	Name          string `json:"name"`
	TargetTemp    int    `json:"targetTemp"`
	ActualTemp    int    `json:"actualTemp"`
	TargetMinutes int    `json:"targetMinutes"`
	ActualMinutes int    `json:"actualMinutes"`
	TempOK        bool   `json:"tempOk"`
	TimeOK        bool   `json:"timeOk"`
}

// AdditionLine is a shading addition with its size against the original dose.
type AdditionLine struct {
	Chemical string `json:"chemical"`
	Name     string `json:"name"`
	Mg       Mass   `json:"mg"`
	Weigh    string `json:"weigh"`
	// OfTarget is the addition as a per cent of what the card called for of
	// the same chemical; zero when the chemical was not on the card.
	OfTarget Dec `json:"ofTarget"`
}

// Report is the actual-versus-target sheet for a lot.
type Report struct {
	Lot           string          `json:"lot"`
	Status        string          `json:"status"`
	Lines         []LineDeviation `json:"lines"`
	LiquorTarget  string          `json:"liquorTarget"`
	LiquorActual  string          `json:"liquorActual"`
	LiquorDiffPct Dec             `json:"liquorDiffPct"`
	LiquorOK      bool            `json:"liquorOk"`
	Steps         []StepDeviation `json:"steps"`
	Additions     []AdditionLine  `json:"additions"`
	// Shade: CIEDE2000 between the recipe's standard and this lot.
	DeltaE      *float64 `json:"deltaE"`
	DeltaE76    *float64 `json:"deltaE76"`
	Tolerance   Dec      `json:"tolerance"`
	Shade       string   `json:"shade"` // pass, fail, or not measured
	Approximate bool     `json:"approximate"`
	// RightFirstTime: approved without a single shading addition.
	RightFirstTime bool     `json:"rightFirstTime"`
	Flags          []string `json:"flags"`
	// Achieved is the recipe this lot actually received, additions included,
	// expressed in the recipe's own units — the starting point for the next
	// lot of the same shade.
	Achieved []Line `json:"achieved"`
}

func round2(v float64) *float64 {
	r := math.Round(v*100) / 100
	return &r
}

func absDec(d Dec) Dec {
	if d < 0 {
		return -d
	}
	return d
}

// pctOf is diff as a per cent of base, exact to four places.
func pctOf(diff, base int64) Dec {
	if base == 0 {
		return 0
	}
	return Dec(MulDiv(diff, 100*DecScale, base))
}

// colourPair finds the two colours to compare and whether either side was
// only a screen swatch.
func colourPair(stdLab *Lab, stdHex string, lotLab *Lab, lotHex string) (Lab, Lab, bool, bool) {
	approx := false
	pick := func(l *Lab, hex string) (Lab, bool) {
		if l != nil {
			return *l, true
		}
		if hex != "" {
			if c, err := HexToLab(hex); err == nil {
				approx = true
				return c, true
			}
		}
		return Lab{}, false
	}
	p, ok1 := pick(stdLab, stdHex)
	q, ok2 := pick(lotLab, lotHex)
	return p, q, ok1 && ok2, approx
}

// Report builds the actual-versus-target sheet for one lot.
func (b *Book) Report(lot string) (Report, error) {
	i := b.FindBatch(lot)
	if i < 0 {
		return Report{}, fmt.Errorf("no lot %q", lot)
	}
	batch := b.Batches[i]
	s := b.Settings
	card := batch.Card
	out := Report{
		Lot: batch.Lot, Status: batch.Status,
		Lines: []LineDeviation{}, Steps: []StepDeviation{}, Additions: []AdditionLine{},
		Flags: []string{}, Achieved: []Line{},
		LiquorTarget: LitresLabel(card.LiquorML), LiquorOK: true,
		Tolerance: b.ShadeTolerance(batch.Recipe), Shade: "not measured",
	}

	weighed := map[string]Mass{}
	for _, w := range batch.Weighed {
		weighed[w.Chemical] = w.Mg
	}
	added := map[string]Mass{}
	for _, a := range batch.Additions {
		added[a.Chemical] += a.Mg
	}
	targets := map[string]Mass{}

	for _, l := range card.Lines {
		targets[l.Chemical] = l.Mg
		d := LineDeviation{Chemical: l.Chemical, Name: l.Name, TargetMg: l.Mg, Target: l.Mg.Label(), Within: true}
		if mg, ok := weighed[l.Chemical]; ok {
			d.Recorded, d.ActualMg, d.Actual = true, mg, mg.Label()
			d.DiffMg = mg - l.Mg
			d.DiffPct = pctOf(int64(d.DiffMg), int64(l.Mg))
			d.Within = absDec(d.DiffPct) <= s.WeighTolerance
			if !d.Within {
				out.Flags = append(out.Flags, fmt.Sprintf("%s weighed %s against %s (%s%%), outside ±%s%%",
					l.Name, d.Actual, d.Target, signed(d.DiffPct.Places(2)), s.WeighTolerance))
			}
		}
		out.Lines = append(out.Lines, d)
	}

	liquor := card.LiquorML
	if batch.LiquorML > 0 {
		liquor = batch.LiquorML
		out.LiquorActual = LitresLabel(batch.LiquorML)
		out.LiquorDiffPct = pctOf(batch.LiquorML-card.LiquorML, card.LiquorML)
		out.LiquorOK = absDec(out.LiquorDiffPct) <= s.LiquorTolerance
		if !out.LiquorOK {
			out.Flags = append(out.Flags, fmt.Sprintf("bath was %s L against %s L (%s%%), outside ±%s%% — every g/L dose shifted with it",
				out.LiquorActual, out.LiquorTarget, signed(out.LiquorDiffPct.Places(2)), s.LiquorTolerance))
		}
	}

	for j, st := range batch.Steps {
		if j >= len(card.Steps) {
			out.Flags = append(out.Flags, fmt.Sprintf("actual step %d has no matching step in the recipe", j+1))
			continue
		}
		t := card.Steps[j]
		d := StepDeviation{Step: j + 1, Name: t.Name, TargetTemp: t.TempC, ActualTemp: st.TempC,
			TargetMinutes: t.Minutes, ActualMinutes: st.Minutes}
		d.TempOK = abs(st.TempC-t.TempC) <= s.TempTolerance
		d.TimeOK = abs(st.Minutes-t.Minutes) <= s.TimeTolerance
		if !d.TempOK {
			out.Flags = append(out.Flags, fmt.Sprintf("step %d (%s) ran at %d °C against %d °C", j+1, t.Name, st.TempC, t.TempC))
		}
		if !d.TimeOK {
			out.Flags = append(out.Flags, fmt.Sprintf("step %d (%s) ran %d min against %d min", j+1, t.Name, st.Minutes, t.Minutes))
		}
		out.Steps = append(out.Steps, d)
	}

	for _, a := range batch.Additions {
		name := a.Chemical
		if c, ok := b.FindChemical(a.Chemical); ok {
			name = c.Name
		}
		for _, l := range card.Lines {
			if l.Chemical == a.Chemical {
				name = l.Name
			}
		}
		out.Additions = append(out.Additions, AdditionLine{Chemical: a.Chemical, Name: name, Mg: a.Mg, Weigh: a.Mg.Label(),
			OfTarget: pctOf(int64(a.Mg), int64(targets[a.Chemical]))})
	}
	if len(batch.Additions) > 0 {
		out.Flags = append(out.Flags, fmt.Sprintf("%d shading addition(s) — not right first time", len(batch.Additions)))
	}

	std, got, ok, approx := colourPair(batch.Recipe.Lab, batch.Recipe.Hex, batch.ResultLab, batch.ResultHex)
	if ok {
		out.DeltaE = round2(DeltaE2000(std, got))
		out.DeltaE76 = round2(DeltaE76(std, got))
		out.Approximate = approx
		limit := float64(out.Tolerance) / DecScale
		if *out.DeltaE <= limit {
			out.Shade = "pass"
		} else {
			out.Shade = "fail"
			out.Flags = append(out.Flags, fmt.Sprintf("shade is ΔE00 %.2f from standard, over the %s limit", *out.DeltaE, out.Tolerance))
		}
	}
	out.RightFirstTime = batch.Status == StatusApproved && len(batch.Additions) == 0

	// What the lot actually received, in the recipe's own units.
	for _, l := range card.Lines {
		mg := l.Mg
		if w, ok := weighed[l.Chemical]; ok {
			mg = w
		}
		mg += added[l.Chemical]
		out.Achieved = append(out.Achieved, Line{Chemical: l.Chemical, Unit: l.Unit, Amount: doseOf(mg, l.Unit, card.FabricMg, liquor)})
		delete(added, l.Chemical)
	}
	for _, a := range batch.Additions {
		if mg, ok := added[a.Chemical]; ok {
			out.Achieved = append(out.Achieved, Line{Chemical: a.Chemical, Unit: UnitOWF, Amount: doseOf(mg, UnitOWF, card.FabricMg, liquor)})
			delete(added, a.Chemical)
		}
	}
	return out, nil
}

// doseOf turns a weighed mass back into a dose: the inverse of DoseMass.
func doseOf(mg Mass, unit string, fabric Mass, liquorML int64) Dec {
	if unit == UnitGPL {
		if liquorML == 0 {
			return 0
		}
		return Dec(MulDiv(int64(mg), DecScale, liquorML))
	}
	if fabric == 0 {
		return 0
	}
	return Dec(MulDiv(int64(mg), 100*DecScale, int64(fabric)))
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func signed(s string) string {
	if strings.HasPrefix(s, "-") {
		return s
	}
	return "+" + s
}

// RecipeStats is how reliably a recipe reproduces.
type RecipeStats struct {
	Code           string   `json:"code"`
	Lots           int      `json:"lots"`
	Assessed       int      `json:"assessed"` // approved or rejected
	Approved       int      `json:"approved"`
	RightFirstTime int      `json:"rightFirstTime"`
	RFTPct         Dec      `json:"rftPct"`
	MeanDeltaE     *float64 `json:"meanDeltaE"`
	LastLot        string   `json:"lastLot"`
	LastDate       string   `json:"lastDate"`
}

// Stats summarises every lot dyed to a recipe code, across all its versions.
func (b *Book) Stats(code string) RecipeStats {
	out := RecipeStats{Code: code}
	sum, n := 0.0, 0
	for _, batch := range b.Batches {
		if !strings.EqualFold(batch.Recipe.Code, code) {
			continue
		}
		out.Lots++
		if batch.Date >= out.LastDate {
			out.LastDate, out.LastLot = batch.Date, batch.Lot
		}
		switch batch.Status {
		case StatusApproved:
			out.Assessed++
			out.Approved++
			if len(batch.Additions) == 0 {
				out.RightFirstTime++
			}
		case StatusRejected:
			out.Assessed++
		}
		if std, got, ok, _ := colourPair(batch.Recipe.Lab, batch.Recipe.Hex, batch.ResultLab, batch.ResultHex); ok {
			sum += DeltaE2000(std, got)
			n++
		}
	}
	out.RFTPct = pctOf(int64(out.RightFirstTime), int64(out.Assessed))
	if n > 0 {
		out.MeanDeltaE = round2(sum / float64(n))
	}
	return out
}
