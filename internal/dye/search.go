package dye

import (
	"sort"
	"strings"
)

// SearchQuery asks "have we made this shade before?" — by colour, by words,
// or both.
type SearchQuery struct {
	Lab       *Lab   `json:"lab"`
	Hex       string `json:"hex"`
	Text      string `json:"text"`
	Substrate string `json:"substrate"`
	Limit     int    `json:"limit"`
}

// Hit is a recipe that answers a search, with the closest colour the house
// has on record for it: its standard, or a lot that was actually approved.
type Hit struct {
	Code        string      `json:"code"`
	Name        string      `json:"name"`
	Buyer       string      `json:"buyer"`
	ShadeCard   string      `json:"shadeCard"`
	Substrate   string      `json:"substrate"`
	DyeClass    string      `json:"dyeClass"`
	Hex         string      `json:"hex"`
	Version     int         `json:"version"`
	DeltaE      *float64    `json:"deltaE"`
	Basis       string      `json:"basis"` // "standard" or "lot <number>"
	Approximate bool        `json:"approximate"`
	Stats       RecipeStats `json:"stats"`
}

// Search ranks the recipe book against a shade. With a colour it sorts by
// CIEDE2000, closest first, and puts recipes with no colour on record last;
// with words only it filters and sorts by code.
func (b *Book) Search(q SearchQuery) ([]Hit, error) {
	var want *Lab
	wantApprox := false
	if q.Lab != nil {
		if err := q.Lab.Validate(); err != nil {
			return nil, err
		}
		want = q.Lab
	} else if strings.TrimSpace(q.Hex) != "" {
		c, err := HexToLab(q.Hex)
		if err != nil {
			return nil, err
		}
		want, wantApprox = &c, true
	}
	terms := strings.Fields(strings.ToLower(q.Text))
	substrate := strings.ToLower(strings.TrimSpace(q.Substrate))
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 20
	}

	hits := []Hit{}
	for _, r := range b.Recipes {
		if substrate != "" && !strings.Contains(strings.ToLower(r.Substrate), substrate) {
			continue
		}
		if !matchesAll(b.haystack(r), terms) {
			continue
		}
		h := Hit{Code: r.Code, Name: r.Name, Buyer: r.Buyer, ShadeCard: r.ShadeCard, Substrate: r.Substrate,
			DyeClass: r.DyeClass, Hex: r.Hex, Version: r.Version, Stats: b.Stats(r.Code)}
		if h.Hex == "" && r.Lab != nil {
			h.Hex = LabToHex(*r.Lab)
		}
		if want != nil {
			b.closest(&h, r, *want, wantApprox)
		}
		hits = append(hits, h)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, c := hits[i].DeltaE, hits[j].DeltaE
		switch {
		case a != nil && c != nil && *a != *c:
			return *a < *c
		case a != nil && c == nil:
			return true
		case a == nil && c != nil:
			return false
		}
		return strings.ToLower(hits[i].Code) < strings.ToLower(hits[j].Code)
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

// closest fills in the smallest colour difference between the wanted shade
// and anything on record for this recipe.
func (b *Book) closest(h *Hit, r Recipe, want Lab, wantApprox bool) {
	try := func(lab *Lab, hex, basis string) {
		var c Lab
		approx := wantApprox
		switch {
		case lab != nil:
			c = *lab
		case hex != "":
			parsed, err := HexToLab(hex)
			if err != nil {
				return
			}
			c, approx = parsed, true
		default:
			return
		}
		d := round2(DeltaE2000(want, c))
		if h.DeltaE == nil || *d < *h.DeltaE {
			h.DeltaE, h.Basis, h.Approximate = d, basis, approx
		}
	}
	try(r.Lab, r.Hex, "standard")
	for _, batch := range b.Batches {
		if batch.Status == StatusApproved && strings.EqualFold(batch.Recipe.Code, r.Code) {
			try(batch.ResultLab, batch.ResultHex, "lot "+batch.Lot)
		}
	}
}

func (b *Book) haystack(r Recipe) string {
	parts := []string{r.Code, r.Name, r.Buyer, r.ShadeCard, r.Substrate, r.DyeClass, r.Notes}
	for _, l := range r.Lines {
		parts = append(parts, l.Chemical)
		if c, ok := b.FindChemical(l.Chemical); ok {
			parts = append(parts, c.Name, c.CIName)
		}
	}
	return strings.ToLower(strings.Join(parts, " "))
}

func matchesAll(hay string, terms []string) bool {
	for _, t := range terms {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	return true
}
