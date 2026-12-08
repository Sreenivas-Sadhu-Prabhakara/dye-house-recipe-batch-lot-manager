package dye

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Kinds of chemical in the master list.
const (
	KindDye       = "dye"
	KindAuxiliary = "auxiliary"
)

// Units a recipe line is dosed in.
const (
	// UnitOWF is per cent on the weight of fabric (or yarn): 2 % owf on a
	// 100 kg lot is 2 kg.
	UnitOWF = "owf"
	// UnitGPL is grams per litre of dyebath: 60 g/L in 800 L is 48 kg. It
	// depends on the liquor ratio, which is why the ratio is part of the
	// recipe and not an afterthought.
	UnitGPL = "gpl"
)

// Batch statuses.
const (
	StatusPlanned  = "planned"
	StatusDyed     = "dyed"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

// Chemical is one dye or auxiliary in the house's master list, with the price
// it is costed at and what its supplier has declared about it.
type Chemical struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	CIName   string   `json:"ciName"` // Colour Index generic name, if the supplier gives one
	CAS      []string `json:"cas"`    // CAS registry numbers of declared constituents
	Supplier string   `json:"supplier"`
	HSN      string   `json:"hsn"` // HSN code on the purchase invoice, as printed
	// PricePerKg is in minor units (paise or centavos) per kilogram, before tax.
	PricePerKg Minor `json:"pricePerKg"`
	// TaxRate is the GST or VAT rate charged on this chemical, as a percentage.
	// It is whatever the owner's purchase invoice shows; no rate is shipped.
	TaxRate Dec `json:"taxRate"`
	// ZDHCLevel is the ZDHC MRSL conformance level the supplier has declared
	// for this product (1, 2 or 3), or 0 when nothing has been declared.
	ZDHCLevel int    `json:"zdhcLevel"`
	Notes     string `json:"notes"`
}

// Line is one ingredient of a recipe.
type Line struct {
	Chemical string `json:"chemical"`
	Amount   Dec    `json:"amount"`
	Unit     string `json:"unit"`
}

// Step is one stage of the dyeing cycle: hold at a temperature for a time.
type Step struct {
	Name    string `json:"name"`
	TempC   int    `json:"tempC"`
	Minutes int    `json:"minutes"`
	PH      Dec    `json:"ph"` // 0 when not controlled
}

// Recipe is a shade the house knows how to make.
type Recipe struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Buyer     string `json:"buyer"`
	ShadeCard string `json:"shadeCard"` // buyer's shade card or standard reference
	Substrate string `json:"substrate"` // cotton, polyester, viscose, blend…
	DyeClass  string `json:"dyeClass"`  // reactive, disperse, vat, acid, direct…
	// Lab is the target shade as measured on the approved standard, if the
	// house has a spectrophotometer reading.
	Lab *Lab `json:"lab"`
	// Hex is a screen swatch for the shade. It is only ever an approximation.
	Hex string `json:"hex"`
	// LiquorRatio is N in 1:N — litres of bath per kilogram of goods.
	LiquorRatio Dec    `json:"liquorRatio"`
	Lines       []Line `json:"lines"`
	Steps       []Step `json:"steps"`
	// Tolerance is the colour difference, in CIEDE2000 units, inside which a
	// lot passes against this shade. Zero means the house default.
	Tolerance Dec    `json:"tolerance"`
	Notes     string `json:"notes"`
	Version   int    `json:"version"`
	Updated   string `json:"updated"`
}

// Restricted is one entry of the house's own restricted-substance list,
// typed in from the current ZDHC MRSL, the OEKO-TEX limit values or a
// buyer's RSL.
type Restricted struct {
	CAS    string `json:"cas"`
	Name   string `json:"name"`
	Source string `json:"source"` // e.g. the list and version it was copied from
	Note   string `json:"note"`
}

// Settings are the owner's own figures. Every tolerance here is a house
// convention, editable, and shipped with a stated default.
type Settings struct {
	Business  string `json:"business"`
	Currency  string `json:"currency"`
	TaxLabel  string `json:"taxLabel"`
	LotPrefix string `json:"lotPrefix"`
	// DefaultTaxRate pre-fills a new chemical's tax rate. Shipped at zero.
	DefaultTaxRate Dec `json:"defaultTaxRate"`
	// WeighTolerance is how far, in per cent of target, a weighed amount may
	// differ before the lot report flags it.
	WeighTolerance Dec `json:"weighTolerance"`
	TempTolerance  int `json:"tempTolerance"` // °C
	TimeTolerance  int `json:"timeTolerance"` // minutes
	// LiquorTolerance is the per cent the actual bath volume may differ.
	LiquorTolerance Dec `json:"liquorTolerance"`
	// ShadeTolerance is the default CIEDE2000 pass limit.
	ShadeTolerance Dec `json:"shadeTolerance"`
	// MinZDHCLevel is the conformance level the house requires of every
	// chemical it uses; 0 turns the check off.
	MinZDHCLevel int          `json:"minZdhcLevel"`
	Restricted   []Restricted `json:"restricted"`
}

// DefaultSettings are the starting figures. None of them is a regulation.
func DefaultSettings() Settings {
	return Settings{
		Currency:        "INR",
		TaxLabel:        "GST",
		LotPrefix:       "LOT",
		WeighTolerance:  MustDec("2"),
		TempTolerance:   2,
		TimeTolerance:   5,
		LiquorTolerance: MustDec("5"),
		ShadeTolerance:  MustDec("1"),
		Restricted:      []Restricted{},
	}
}

// Validate checks the settings before they are saved.
func (s Settings) Validate() error {
	if s.WeighTolerance < 0 || s.WeighTolerance > MustDec("100") {
		return errors.New("the weighing tolerance must be between 0 and 100 per cent")
	}
	if s.LiquorTolerance < 0 || s.LiquorTolerance > MustDec("100") {
		return errors.New("the liquor tolerance must be between 0 and 100 per cent")
	}
	if s.TempTolerance < 0 || s.TempTolerance > 50 || s.TimeTolerance < 0 || s.TimeTolerance > 600 {
		return errors.New("the temperature or time tolerance is out of range")
	}
	if s.ShadeTolerance <= 0 || s.ShadeTolerance > MustDec("20") {
		return errors.New("the shade tolerance must be above 0 and at most 20 ΔE00")
	}
	if s.DefaultTaxRate < 0 || s.DefaultTaxRate > MustDec("100") {
		return errors.New("the default tax rate must be between 0 and 100 per cent")
	}
	if s.MinZDHCLevel < 0 || s.MinZDHCLevel > 3 {
		return errors.New("the required ZDHC level must be 0 (off), 1, 2 or 3")
	}
	if !lotPrefixRE.MatchString(s.LotPrefix) {
		return errors.New("the lot prefix must be 1–12 letters, digits or hyphens")
	}
	for i, r := range s.Restricted {
		if strings.TrimSpace(r.CAS) == "" && strings.TrimSpace(r.Name) == "" {
			return fmt.Errorf("restricted entry %d needs a CAS number or a name", i+1)
		}
		if r.CAS != "" && !ValidCAS(r.CAS) {
			return fmt.Errorf("%q is not a valid CAS number (check the digits)", r.CAS)
		}
	}
	return nil
}

// Book is the whole data file: the master list, the recipes and the lot log.
type Book struct {
	Settings  Settings   `json:"settings"`
	Chemicals []Chemical `json:"chemicals"`
	Recipes   []Recipe   `json:"recipes"`
	Batches   []Batch    `json:"batches"`
	// NextLot numbers lots per year: year → last number issued.
	NextLot map[string]int `json:"nextLot"`
}

// New starts an empty book.
func New() *Book {
	return &Book{Settings: DefaultSettings(), Chemicals: []Chemical{}, Recipes: []Recipe{}, Batches: []Batch{}, NextLot: map[string]int{}}
}

// Normalise fills anything a hand-edited or older file left out.
func (b *Book) Normalise() {
	d := DefaultSettings()
	if b.Settings.Currency == "" {
		b.Settings.Currency = d.Currency
	}
	if b.Settings.TaxLabel == "" {
		b.Settings.TaxLabel = d.TaxLabel
	}
	if b.Settings.LotPrefix == "" {
		b.Settings.LotPrefix = d.LotPrefix
	}
	if b.Settings.ShadeTolerance == 0 {
		b.Settings.ShadeTolerance = d.ShadeTolerance
	}
	if b.Settings.Restricted == nil {
		b.Settings.Restricted = []Restricted{}
	}
	if b.Chemicals == nil {
		b.Chemicals = []Chemical{}
	}
	if b.Recipes == nil {
		b.Recipes = []Recipe{}
	}
	if b.Batches == nil {
		b.Batches = []Batch{}
	}
	if b.NextLot == nil {
		b.NextLot = map[string]int{}
	}
	sort.SliceStable(b.Chemicals, func(i, j int) bool { return b.Chemicals[i].ID < b.Chemicals[j].ID })
	sort.SliceStable(b.Recipes, func(i, j int) bool { return strings.ToLower(b.Recipes[i].Code) < strings.ToLower(b.Recipes[j].Code) })
}

var (
	idRE        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	codeRE      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,31}$`)
	lotPrefixRE = regexp.MustCompile(`^[A-Za-z0-9-]{1,12}$`)
	casRE       = regexp.MustCompile(`^\d{2,7}-\d{2}-\d$`)
)

// ValidCAS reports whether a CAS registry number is well formed and its
// check digit is right: the last digit is the sum of the other digits, each
// weighted by its position counted from the right, modulo 10.
func ValidCAS(cas string) bool {
	cas = strings.TrimSpace(cas)
	if !casRE.MatchString(cas) {
		return false
	}
	digits := strings.ReplaceAll(cas, "-", "")
	check := int(digits[len(digits)-1] - '0')
	sum := 0
	for i, w := len(digits)-2, 1; i >= 0; i, w = i-1, w+1 {
		sum += int(digits[i]-'0') * w
	}
	return sum%10 == check
}

// FindChemical returns the chemical with that ID.
func (b *Book) FindChemical(id string) (Chemical, bool) {
	for _, c := range b.Chemicals {
		if c.ID == id {
			return c, true
		}
	}
	return Chemical{}, false
}

// PutChemical adds a chemical or replaces the one with the same ID.
func (b *Book) PutChemical(c Chemical) (Chemical, error) {
	c.ID = strings.ToLower(strings.TrimSpace(c.ID))
	c.Name = strings.TrimSpace(c.Name)
	if !idRE.MatchString(c.ID) {
		return c, errors.New("a chemical code is 1–40 lower-case letters, digits or hyphens")
	}
	if c.Name == "" {
		return c, errors.New("a chemical needs a name")
	}
	if c.Kind != KindDye && c.Kind != KindAuxiliary {
		return c, errors.New(`a chemical is a "dye" or an "auxiliary"`)
	}
	if c.PricePerKg < 0 {
		return c, errors.New("a price cannot be negative")
	}
	if c.TaxRate < 0 || c.TaxRate > MustDec("100") {
		return c, errors.New("a tax rate is between 0 and 100 per cent")
	}
	if c.ZDHCLevel < 0 || c.ZDHCLevel > 3 {
		return c, errors.New("a ZDHC conformance level is 0 (not declared), 1, 2 or 3")
	}
	cas := []string{}
	for _, n := range c.CAS {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if !ValidCAS(n) {
			return c, fmt.Errorf("%q is not a valid CAS number (check the digits)", n)
		}
		cas = append(cas, n)
	}
	c.CAS = cas
	for i := range b.Chemicals {
		if b.Chemicals[i].ID == c.ID {
			b.Chemicals[i] = c
			return c, nil
		}
	}
	b.Chemicals = append(b.Chemicals, c)
	b.Normalise()
	return c, nil
}

// RemoveChemical deletes a chemical no recipe uses. Lots already issued keep
// their own copy of what they used, so they are unaffected either way.
func (b *Book) RemoveChemical(id string) error {
	for _, r := range b.Recipes {
		for _, l := range r.Lines {
			if l.Chemical == id {
				return fmt.Errorf("recipe %s still uses %s; change the recipe first", r.Code, id)
			}
		}
	}
	for i := range b.Chemicals {
		if b.Chemicals[i].ID == id {
			b.Chemicals = append(b.Chemicals[:i], b.Chemicals[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no chemical %q", id)
}

// FindRecipe looks a recipe up by code, ignoring case.
func (b *Book) FindRecipe(code string) (Recipe, bool) {
	for _, r := range b.Recipes {
		if strings.EqualFold(r.Code, strings.TrimSpace(code)) {
			return r, true
		}
	}
	return Recipe{}, false
}

// validateRecipe checks a recipe against the master list.
func (b *Book) validateRecipe(r *Recipe) error {
	r.Code = strings.TrimSpace(r.Code)
	r.Name = strings.TrimSpace(r.Name)
	r.Hex = strings.ToLower(strings.TrimSpace(r.Hex))
	if !codeRE.MatchString(r.Code) {
		return errors.New("a recipe code is 1–32 letters, digits, dots, slashes or hyphens")
	}
	if r.Name == "" {
		return errors.New("a recipe needs a shade name")
	}
	if r.Lab != nil {
		if err := r.Lab.Validate(); err != nil {
			return err
		}
	}
	if r.Hex != "" {
		if _, _, _, err := ParseHex(r.Hex); err != nil {
			return err
		}
		if !strings.HasPrefix(r.Hex, "#") {
			r.Hex = "#" + r.Hex
		}
	}
	if r.LiquorRatio <= 0 || r.LiquorRatio > MustDec("100") {
		return errors.New("the liquor ratio 1:N needs N above 0 and at most 100")
	}
	if len(r.Lines) == 0 {
		return errors.New("a recipe needs at least one dye or auxiliary")
	}
	seen := map[string]bool{}
	for i, l := range r.Lines {
		if _, ok := b.FindChemical(l.Chemical); !ok {
			return fmt.Errorf("line %d: %q is not in the chemical list", i+1, l.Chemical)
		}
		if seen[l.Chemical] {
			return fmt.Errorf("line %d: %s appears twice; combine the doses", i+1, l.Chemical)
		}
		seen[l.Chemical] = true
		if l.Amount <= 0 {
			return fmt.Errorf("line %d: the dose must be above zero", i+1)
		}
		switch l.Unit {
		case UnitOWF:
			if l.Amount > MustDec("100") {
				return fmt.Errorf("line %d: %s %% owf is more than the weight of the goods", i+1, l.Amount)
			}
		case UnitGPL:
			if l.Amount > MustDec("1000") {
				return fmt.Errorf("line %d: %s g/L is more than a litre can hold", i+1, l.Amount)
			}
		default:
			return fmt.Errorf(`line %d: the unit is "owf" (%% on weight of fabric) or "gpl" (g/L)`, i+1)
		}
	}
	for i, s := range r.Steps {
		if s.TempC < 0 || s.TempC > 140 {
			return fmt.Errorf("step %d: %d °C is outside 0–140", i+1, s.TempC)
		}
		if s.Minutes < 0 || s.Minutes > 1440 {
			return fmt.Errorf("step %d: %d minutes is outside 0–1440", i+1, s.Minutes)
		}
		if s.PH < 0 || s.PH > MustDec("14") {
			return fmt.Errorf("step %d: pH must be within 0–14", i+1)
		}
	}
	if r.Tolerance < 0 || r.Tolerance > MustDec("20") {
		return errors.New("the shade tolerance must be between 0 and 20 ΔE00")
	}
	if r.Lines == nil {
		r.Lines = []Line{}
	}
	if r.Steps == nil {
		r.Steps = []Step{}
	}
	return nil
}

// PutRecipe adds a recipe or saves a new version of an existing one. The
// version number goes up only when something that changes the shade or the
// card changes; lots already issued keep the version they were dyed to.
func (b *Book) PutRecipe(r Recipe, today string) (Recipe, error) {
	if err := b.validateRecipe(&r); err != nil {
		return r, err
	}
	if _, err := time.Parse(time.DateOnly, today); err != nil {
		return r, fmt.Errorf("%q is not a date", today)
	}
	for i, old := range b.Recipes {
		if !strings.EqualFold(old.Code, r.Code) {
			continue
		}
		r.Code = old.Code
		r.Version, r.Updated = old.Version, old.Updated
		if !reflect.DeepEqual(old, r) {
			r.Version = old.Version + 1
			r.Updated = today
		}
		b.Recipes[i] = r
		return r, nil
	}
	r.Version, r.Updated = 1, today
	b.Recipes = append(b.Recipes, r)
	b.Normalise()
	return r, nil
}

// RemoveRecipe deletes a recipe. Its lots stay in the log with their own copy.
func (b *Book) RemoveRecipe(code string) error {
	for i := range b.Recipes {
		if strings.EqualFold(b.Recipes[i].Code, code) {
			b.Recipes = append(b.Recipes[:i], b.Recipes[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no recipe %q", code)
}

// ShadeTolerance is the pass limit for a recipe: its own, or the default.
func (b *Book) ShadeTolerance(r Recipe) Dec {
	if r.Tolerance > 0 {
		return r.Tolerance
	}
	return b.Settings.ShadeTolerance
}
