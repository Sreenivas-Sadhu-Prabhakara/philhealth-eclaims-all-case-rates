package eclaims

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Facility levels a rate row can apply to. PhilHealth case rates are often
// set for hospitals of a level; birthing homes and infirmaries have packages
// of their own that this tool ships no row for.
var FacilityLevels = []string{"L1", "L2", "L3", "infirmary", "birthing-home", "other"}

// Package classes, from PhilHealth Circular No. 2026-0023 section V.A.3 and
// Annex A. Only a "standard" first case rate can carry the TAPAT top-up.
var PackageClasses = map[string]string{
	"standard":     "Standard All Case Rates package",
	"rationalized": "Rationalized Case Rate (PC 2026-0023 Annex A item 2)",
	"z":            "Z Benefit package (Annex A item 1)",
	"outpatient":   "Special outpatient, standalone, primary care or outpatient package (Annex A items 3 and 5)",
	"multisession": "Procedure with multiple sessions (Annex A item 4)",
	"":             "not set",
}

// RateRow is one case rate the operator relies on: one code, one amount, the
// facility levels and admission dates it applies to, and the circular it came
// from. Rows are never edited in place. A wrong row is withdrawn and a new one
// added, so a claim filed against the old figure still shows what it used.
type RateRow struct {
	ID                 string        `json:"id"`
	CodeType           CodeType      `json:"codeType"`
	Code               string        `json:"code"`
	Description        string        `json:"description"`
	Amount             Centavos      `json:"amount"`
	Levels             []string      `json:"levels"`
	From               Date          `json:"from"`
	To                 Date          `json:"to,omitempty"`
	Circular           string        `json:"circular"`
	Section            string        `json:"section,omitempty"`
	SourceURL          string        `json:"sourceUrl,omitempty"`
	Class              string        `json:"class"`
	SecondCaseRate     string        `json:"secondCaseRate"` // "no", "50", "100", or "" when not known
	RequiresIndication bool          `json:"requiresIndication,omitempty"`
	Indications        []string      `json:"indications,omitempty"`
	RequiresCF4Detail  bool          `json:"requiresCF4Detail,omitempty"`
	HAMAPaysSOA        bool          `json:"hamaPaysSOA,omitempty"`
	Note               string        `json:"note,omitempty"`
	Seeded             bool          `json:"seeded,omitempty"`
	AddedAt            string        `json:"addedAt"`
	Confirmed          *Confirmation `json:"confirmed,omitempty"`
	Withdrawn          *Withdrawal   `json:"withdrawn,omitempty"`
}

// Confirmation is the operator saying: I checked this row's amount and its
// start date against my own copy of the circular.
type Confirmation struct {
	On     Date     `json:"on"`
	By     string   `json:"by"`
	From   Date     `json:"from"` // the start date the operator confirmed
	Amount Centavos `json:"amount"`
}

// Withdrawal takes a row out of use. It stays in the file.
type Withdrawal struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
}

// Active reports whether a row may be used at all.
func (r RateRow) Active() bool { return r.Withdrawn == nil }

// IsConfirmed reports whether the operator confirmed this exact amount.
func (r RateRow) IsConfirmed() bool {
	return r.Confirmed != nil && r.Confirmed.Amount == r.Amount
}

// Source is the row's citation as one line.
func (r RateRow) Source() string {
	s := r.Circular
	if r.Section != "" {
		s += ", " + r.Section
	}
	return s
}

// AppliesTo reports whether the row covers this code, facility level and admission day.
func (r RateRow) AppliesTo(t CodeType, code, level string, admitted Date) bool {
	if !r.Active() || r.CodeType != t || r.Code != code {
		return false
	}
	if len(r.Levels) > 0 && !slices.Contains(r.Levels, level) {
		return false
	}
	return admitted.Within(r.From, r.To)
}

// Validate checks a row before it is added. A row the operator types in must
// carry its circular: a peso figure with no source is exactly what this tool
// exists to keep out.
func (r *RateRow) Validate() error {
	code, err := NormaliseCode(r.CodeType, r.Code)
	if err != nil {
		return err
	}
	r.Code = code
	r.Description = strings.TrimSpace(r.Description)
	r.Circular = strings.TrimSpace(r.Circular)
	if r.Description == "" {
		return fmt.Errorf("give the package a description, as the circular words it")
	}
	if r.Circular == "" {
		return fmt.Errorf("name the circular this rate comes from: a rate with no source cannot be added")
	}
	for _, d := range []*Date{&r.From, &r.To} {
		n, err := ParseDate(string(*d))
		if err != nil {
			return err
		}
		*d = n
	}
	if r.Amount <= 0 {
		return fmt.Errorf("the case rate must be more than zero")
	}
	if r.From.Zero() {
		return fmt.Errorf("give the first admission date this rate applies to")
	}
	if !r.To.Zero() && r.To.Before(r.From) {
		return fmt.Errorf("the rate ends on %s, before it starts on %s", r.To, r.From)
	}
	for _, l := range r.Levels {
		if !slices.Contains(FacilityLevels, l) {
			return fmt.Errorf("%q is not a facility level: use %s", l, strings.Join(FacilityLevels, ", "))
		}
	}
	if _, ok := PackageClasses[r.Class]; !ok {
		return fmt.Errorf("%q is not a package class", r.Class)
	}
	switch r.SecondCaseRate {
	case "", "no", "50", "100":
	default:
		return fmt.Errorf("second case rate share %q must be no, 50, 100 or left unknown", r.SecondCaseRate)
	}
	var ind []string
	for _, e := range r.Indications {
		if strings.TrimSpace(e) == "" {
			continue
		}
		c, err := NormaliseCode(ICD10, e)
		if err != nil {
			return fmt.Errorf("indication list: %w", err)
		}
		if !slices.Contains(ind, c) {
			ind = append(ind, c)
		}
	}
	r.Indications = ind
	return nil
}

//go:embed rates.json
var seedRates []byte

type seedFile struct {
	Rows   []RateRow `json:"rows"`
	Common RateRow   `json:"common"`
}

// SeedRates returns the rows a new register starts with: every one sourced,
// every one unconfirmed.
func SeedRates(addedAt string) []RateRow {
	var f seedFile
	if err := json.Unmarshal(seedRates, &f); err != nil {
		panic("rates.json is broken: " + err.Error())
	}
	out := make([]RateRow, 0, len(f.Rows))
	for i, r := range f.Rows {
		c := f.Common
		c.CodeType, c.Code, c.Description, c.Amount = r.CodeType, r.Code, r.Description, r.Amount
		c.RequiresIndication = r.RequiresIndication
		c.Levels = slices.Clone(f.Common.Levels)
		c.ID = fmt.Sprintf("R%03d", i+1)
		c.Seeded = true
		c.AddedAt = addedAt
		if err := c.Validate(); err != nil {
			panic("rates.json row " + r.Code + ": " + err.Error())
		}
		out = append(out, c)
	}
	return out
}
