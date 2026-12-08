package dye

import (
	"fmt"
	"strings"
)

// Finding severities.
const (
	// SeverityBlock stops a lot being issued: a chemical in the recipe
	// declares a CAS number the house has put on its restricted list.
	SeverityBlock = "block"
	// SeverityWarn is shown on the card but does not stop it.
	SeverityWarn = "warn"
)

// Finding is one chemical-compliance observation on a recipe.
type Finding struct {
	Chemical string `json:"chemical"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// CheckRecipe screens a recipe against the house's own restricted-substance
// list and its required ZDHC MRSL conformance level. It knows only what has
// been typed in: the CAS numbers a supplier declared and the list the owner
// copied from the current ZDHC MRSL, OEKO-TEX limit values or a buyer RSL.
// It does not, and cannot, test a product for an undeclared impurity.
func (b *Book) CheckRecipe(r Recipe) []Finding {
	out := []Finding{}
	s := b.Settings
	byCAS := map[string]Restricted{}
	for _, x := range s.Restricted {
		if c := strings.TrimSpace(x.CAS); c != "" {
			byCAS[c] = x
		}
	}
	for _, l := range r.Lines {
		chem, ok := b.FindChemical(l.Chemical)
		if !ok {
			out = append(out, Finding{l.Chemical, SeverityWarn, fmt.Sprintf("%s is not in the chemical list, so nothing is known about it", l.Chemical)})
			continue
		}
		for _, cas := range chem.CAS {
			if x, hit := byCAS[cas]; hit {
				out = append(out, Finding{chem.ID, SeverityBlock,
					fmt.Sprintf("%s declares CAS %s%s, which is on your restricted list%s", chem.Name, cas, paren(x.Name), from(x.Source))})
			}
		}
		lname := strings.ToLower(chem.Name + " " + chem.CIName)
		for _, x := range s.Restricted {
			n := strings.ToLower(strings.TrimSpace(x.Name))
			if strings.TrimSpace(x.CAS) == "" && n != "" && strings.Contains(lname, n) {
				out = append(out, Finding{chem.ID, SeverityWarn,
					fmt.Sprintf("%s's name matches restricted entry %q%s; check its safety data sheet", chem.Name, x.Name, from(x.Source))})
			}
		}
		if s.MinZDHCLevel > 0 {
			switch {
			case chem.ZDHCLevel == 0:
				out = append(out, Finding{chem.ID, SeverityWarn,
					fmt.Sprintf("%s has no ZDHC MRSL conformance level recorded; your house requires level %d", chem.Name, s.MinZDHCLevel)})
			case chem.ZDHCLevel < s.MinZDHCLevel:
				out = append(out, Finding{chem.ID, SeverityWarn,
					fmt.Sprintf("%s is declared at ZDHC MRSL level %d; your house requires level %d", chem.Name, chem.ZDHCLevel, s.MinZDHCLevel)})
			}
		}
	}
	return out
}

func paren(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return " (" + strings.TrimSpace(s) + ")"
}

func from(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return ", from " + strings.TrimSpace(s)
}
