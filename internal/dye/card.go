package dye

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// MaxFabric is the largest lot the tool will scale a recipe to: 100 tonnes,
// far above any machine a small dye house runs.
const MaxFabric = Mass(100_000 * 1_000_000)

// CardLine is one ingredient scaled to a lot: what to weigh out, and what it
// costs at the master-list price.
type CardLine struct {
	Chemical string `json:"chemical"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Amount   Dec    `json:"amount"`
	Unit     string `json:"unit"`
	Mg       Mass   `json:"mg"`
	Weigh    string `json:"weigh"` // the mass in grams or kilograms, for the card
	Cost     Minor  `json:"cost"`
	TaxRate  Dec    `json:"taxRate"`
	Tax      Minor  `json:"tax"`
}

// Card is a batch card: a recipe scaled to one weight of goods.
type Card struct {
	RecipeCode    string     `json:"recipeCode"`
	RecipeVersion int        `json:"recipeVersion"`
	FabricMg      Mass       `json:"fabricMg"`
	FabricKg      string     `json:"fabricKg"`
	LiquorRatio   Dec        `json:"liquorRatio"`
	LiquorML      int64      `json:"liquorMl"`
	Liquor        string     `json:"liquor"` // litres, for the card
	Lines         []CardLine `json:"lines"`
	Steps         []Step     `json:"steps"`
	Subtotal      Minor      `json:"subtotal"`
	Tax           Minor      `json:"tax"`
	Total         Minor      `json:"total"`
	PerKg         Minor      `json:"perKg"` // chemical cost per kilogram of goods, before tax
	Currency      string     `json:"currency"`
	TaxLabel      string     `json:"taxLabel"`
	Findings      []Finding  `json:"findings"`
}

// LiquorFor is the bath volume, in millilitres, for a weight of goods at a
// liquor ratio of 1:N. One kilogram at 1:8 is eight litres.
func LiquorFor(fabric Mass, ratio Dec) int64 {
	return MulDiv(int64(fabric), int64(ratio), 1000*DecScale)
}

// DoseMass is the weight of chemical a line calls for.
func DoseMass(l Line, fabric Mass, liquorML int64) Mass {
	if l.Unit == UnitGPL {
		// g/L is mg/mL, and the dose is held in ten-thousandths.
		return Mass(MulDiv(liquorML, int64(l.Amount), DecScale))
	}
	// per cent on weight of goods: fabric × amount / 100.
	return Mass(MulDiv(int64(fabric), int64(l.Amount), 100*DecScale))
}

// LitresLabel prints millilitres as litres with one decimal.
func LitresLabel(ml int64) string { return Dec(MulDiv(ml, 10, 1)).Places(1) }

// BuildCard scales a recipe to a lot. Costs come from the current master
// list; once a lot is issued its card is stored with it, so a later price
// change does not rewrite what an old lot cost.
func (b *Book) BuildCard(r Recipe, fabric Mass) (Card, error) {
	if fabric <= 0 {
		return Card{}, errors.New("the weight of goods must be above zero")
	}
	if fabric > MaxFabric {
		return Card{}, errors.New("that lot is larger than 100 tonnes")
	}
	if r.LiquorRatio <= 0 {
		return Card{}, errors.New("the recipe has no liquor ratio")
	}
	liquor := LiquorFor(fabric, r.LiquorRatio)
	card := Card{
		RecipeCode: r.Code, RecipeVersion: r.Version,
		FabricMg: fabric, FabricKg: fabric.Kg(),
		LiquorRatio: r.LiquorRatio, LiquorML: liquor, Liquor: LitresLabel(liquor),
		Lines: []CardLine{}, Steps: append([]Step{}, r.Steps...),
		Currency: b.Settings.Currency, TaxLabel: b.Settings.TaxLabel,
	}
	for _, l := range r.Lines {
		chem, ok := b.FindChemical(l.Chemical)
		if !ok {
			return Card{}, fmt.Errorf("%q is no longer in the chemical list", l.Chemical)
		}
		mg := DoseMass(l, fabric, liquor)
		cost := Minor(MulDiv(int64(mg), int64(chem.PricePerKg), 1_000_000))
		tax := Minor(MulDiv(int64(cost), int64(chem.TaxRate), 100*DecScale))
		card.Lines = append(card.Lines, CardLine{
			Chemical: chem.ID, Name: chem.Name, Kind: chem.Kind,
			Amount: l.Amount, Unit: l.Unit, Mg: mg, Weigh: mg.Label(),
			Cost: cost, TaxRate: chem.TaxRate, Tax: tax,
		})
		card.Subtotal += cost
		card.Tax += tax
	}
	card.Total = card.Subtotal + card.Tax
	card.PerKg = Minor(MulDiv(int64(card.Subtotal), 1_000_000, int64(fabric)))
	card.Findings = b.CheckRecipe(r)
	return card, nil
}

// ActualLine is a weighed amount: what actually went into the machine.
type ActualLine struct {
	Chemical string `json:"chemical"`
	Mg       Mass   `json:"mg"`
}

// Batch is one lot in the log: the recipe as it stood when the lot was
// issued, the card it was weighed out from, and what actually happened.
type Batch struct {
	Lot     string `json:"lot"`
	Date    string `json:"date"`
	Machine string `json:"machine"`
	Order   string `json:"order"` // buyer's order or PO reference
	Notes   string `json:"notes"`
	Recipe  Recipe `json:"recipe"`
	Card    Card   `json:"card"`
	Status  string `json:"status"`
	// Actuals, filled in after the lot is dyed.
	Weighed   []ActualLine `json:"weighed"`
	LiquorML  int64        `json:"liquorMl"` // 0 when not recorded
	Steps     []Step       `json:"steps"`
	Additions []ActualLine `json:"additions"` // shading additions after the first drop
	ResultLab *Lab         `json:"resultLab"`
	ResultHex string       `json:"resultHex"`
}

// IssueRequest asks for a new lot.
type IssueRequest struct {
	Recipe   string `json:"recipe"`
	FabricKg Dec    `json:"fabricKg"`
	Date     string `json:"date"`
	Lot      string `json:"lot"` // optional; numbered automatically when empty
	Machine  string `json:"machine"`
	Order    string `json:"order"`
	Notes    string `json:"notes"`
}

// FindBatch returns the index of a lot, or -1.
func (b *Book) FindBatch(lot string) int {
	for i := range b.Batches {
		if strings.EqualFold(b.Batches[i].Lot, strings.TrimSpace(lot)) {
			return i
		}
	}
	return -1
}

// IssueBatch generates a batch card for a lot and enters it in the log.
func (b *Book) IssueBatch(req IssueRequest) (Batch, error) {
	r, ok := b.FindRecipe(req.Recipe)
	if !ok {
		return Batch{}, fmt.Errorf("no recipe %q", req.Recipe)
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(req.Date))
	if err != nil {
		return Batch{}, fmt.Errorf("%q is not a date (YYYY-MM-DD)", req.Date)
	}
	card, err := b.BuildCard(r, KgToMass(req.FabricKg))
	if err != nil {
		return Batch{}, err
	}
	for _, f := range card.Findings {
		if f.Severity == SeverityBlock {
			return Batch{}, fmt.Errorf("this recipe cannot be issued: %s", f.Message)
		}
	}
	year := day.Format("2006")
	lot := strings.TrimSpace(req.Lot)
	if lot == "" {
		n := b.NextLot[year]
		for {
			n++
			lot = fmt.Sprintf("%s-%s-%04d", b.Settings.LotPrefix, year, n)
			if b.FindBatch(lot) < 0 {
				break
			}
		}
		b.NextLot[year] = n
	} else if !codeRE.MatchString(lot) {
		return Batch{}, errors.New("a lot number is 1–32 letters, digits, dots, slashes or hyphens")
	} else if b.FindBatch(lot) >= 0 {
		return Batch{}, fmt.Errorf("lot %s is already in the log", lot)
	}
	batch := Batch{
		Lot: lot, Date: day.Format(time.DateOnly),
		Machine: strings.TrimSpace(req.Machine), Order: strings.TrimSpace(req.Order), Notes: strings.TrimSpace(req.Notes),
		Recipe: r, Card: card, Status: StatusPlanned,
		Weighed: []ActualLine{}, Steps: []Step{}, Additions: []ActualLine{},
	}
	b.Batches = append(b.Batches, batch)
	return batch, nil
}

// ResultUpdate records what actually happened to a lot.
type ResultUpdate struct {
	Lot       string       `json:"lot"`
	Status    string       `json:"status"`
	Weighed   []ActualLine `json:"weighed"`
	LiquorML  int64        `json:"liquorMl"`
	Steps     []Step       `json:"steps"`
	Additions []ActualLine `json:"additions"`
	ResultLab *Lab         `json:"resultLab"`
	ResultHex string       `json:"resultHex"`
	Notes     *string      `json:"notes"`
}

// RecordResult saves the actuals for a lot.
func (b *Book) RecordResult(u ResultUpdate) (Batch, error) {
	i := b.FindBatch(u.Lot)
	if i < 0 {
		return Batch{}, fmt.Errorf("no lot %q", u.Lot)
	}
	batch := b.Batches[i]
	switch u.Status {
	case StatusPlanned, StatusDyed, StatusApproved, StatusRejected:
	default:
		return Batch{}, fmt.Errorf("%q is not a status: planned, dyed, approved or rejected", u.Status)
	}
	onCard := map[string]bool{}
	for _, l := range batch.Card.Lines {
		onCard[l.Chemical] = true
	}
	seen := map[string]bool{}
	for _, w := range u.Weighed {
		if !onCard[w.Chemical] {
			return Batch{}, fmt.Errorf("%s is not on this lot's card; record it as an addition", w.Chemical)
		}
		if seen[w.Chemical] {
			return Batch{}, fmt.Errorf("%s is weighed twice", w.Chemical)
		}
		seen[w.Chemical] = true
		if w.Mg < 0 || w.Mg > MaxFabric {
			return Batch{}, fmt.Errorf("the weight of %s is out of range", w.Chemical)
		}
	}
	for _, a := range u.Additions {
		if _, ok := b.FindChemical(a.Chemical); !ok && !onCard[a.Chemical] {
			return Batch{}, fmt.Errorf("addition %q is not in the chemical list", a.Chemical)
		}
		if a.Mg <= 0 || a.Mg > MaxFabric {
			return Batch{}, fmt.Errorf("the addition of %s must be above zero", a.Chemical)
		}
	}
	if u.LiquorML < 0 || u.LiquorML > int64(MaxFabric)/10 {
		return Batch{}, errors.New("the liquor volume is out of range")
	}
	for i, s := range u.Steps {
		if s.TempC < 0 || s.TempC > 140 || s.Minutes < 0 || s.Minutes > 1440 {
			return Batch{}, fmt.Errorf("actual step %d is out of range", i+1)
		}
	}
	u.ResultHex = strings.ToLower(strings.TrimSpace(u.ResultHex))
	if u.ResultHex != "" {
		if _, _, _, err := ParseHex(u.ResultHex); err != nil {
			return Batch{}, err
		}
		if !strings.HasPrefix(u.ResultHex, "#") {
			u.ResultHex = "#" + u.ResultHex
		}
	}
	if u.ResultLab != nil {
		if err := u.ResultLab.Validate(); err != nil {
			return Batch{}, err
		}
		if u.ResultHex == "" {
			u.ResultHex = LabToHex(*u.ResultLab)
		}
	}
	batch.Status = u.Status
	batch.Weighed = nonNil(u.Weighed)
	batch.LiquorML = u.LiquorML
	batch.Steps = append([]Step{}, u.Steps...)
	batch.Additions = nonNil(u.Additions)
	batch.ResultLab = u.ResultLab
	batch.ResultHex = u.ResultHex
	if u.Notes != nil {
		batch.Notes = strings.TrimSpace(*u.Notes)
	}
	b.Batches[i] = batch
	return batch, nil
}

func nonNil(in []ActualLine) []ActualLine {
	if in == nil {
		return []ActualLine{}
	}
	return append([]ActualLine{}, in...)
}

// RemoveBatch deletes a lot from the log.
func (b *Book) RemoveBatch(lot string) error {
	i := b.FindBatch(lot)
	if i < 0 {
		return fmt.Errorf("no lot %q", lot)
	}
	b.Batches = append(b.Batches[:i], b.Batches[i+1:]...)
	return nil
}
