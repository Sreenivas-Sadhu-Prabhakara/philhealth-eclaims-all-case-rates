package eclaims

import (
	"fmt"
	"slices"
	"strings"
)

// Documents the tool tracks as ready or not. It holds none of them: a tick is
// the operator saying "this document is prepared", nothing more.
var DocumentKeys = []string{"CF1", "CF2", "CF4", "CF5", "CSF", "ESOA_XML", "PBEF", "SOOF"}

// Member categories, as far as the TAPAT top-up needs them (PC 2026-0023 IV.B, V.B.4–6).
var Categories = map[string]string{
	"":                    "not recorded",
	"direct":              "Direct Contributor",
	"indirect":            "Indirect Contributor",
	"lifetime":            "Lifetime member (not resumed contributing)",
	"direct-share-waived": "Employed PWD or solo parent whose employee share is not collected",
}

var (
	relationships = []string{"member", "spouse", "child", "parent"}
	dispositions  = []string{"", "improved", "recovered", "transferred", "hama", "absconded", "expired"}
	patientTypes  = []string{"inpatient", "outpatient"}
)

// CaseRef names the code a case rate is claimed under.
type CaseRef struct {
	Type CodeType `json:"type"`
	Code string   `json:"code"`
}

// ClaimData is everything the operator types about one confinement. It is
// the worksheet: editable while the claim is a draft or has been returned,
// frozen into the claim's record each time it is filed.
type ClaimData struct {
	PatientLast   string `json:"patientLast"`
	PatientFirst  string `json:"patientFirst"`
	PatientMiddle string `json:"patientMiddle"`
	PatientBirth  Date   `json:"patientBirth"`
	PatientSex    string `json:"patientSex"`
	PatientPIN    string `json:"patientPin"`
	Relationship  string `json:"relationship"`
	MemberName    string `json:"memberName"`
	MemberPIN     string `json:"memberPin"`
	Category      string `json:"category"`

	PBEFOn     Date   `json:"pbefOn"`
	PBEFResult string `json:"pbefResult"` // "eligible", "not-eligible" or ""
	PBEFRef    string `json:"pbefRef"`

	// The TAPAT contribution test, as read off the member's contribution record.
	// SPRFor is the admission date the counts were entered against: if the
	// admission date changes, the counts belong to a different window and are stale.
	SPRPaid      *int `json:"sprPaid"`      // monthly premiums paid as a Direct Contributor in the window
	SPRRetroLate *int `json:"sprRetroLate"` // of those, retroactive payments made less than the lead before admission
	SPRFor       Date `json:"sprFor"`

	Level         string `json:"level"`
	Accreditation string `json:"accreditation"`
	PhysicianPAN  string `json:"physicianPan"`
	PatientType   string `json:"patientType"`
	Admitted      Date   `json:"admitted"`
	Discharged    Date   `json:"discharged"`
	Disposition   string `json:"disposition"`

	Diagnoses  []string `json:"diagnoses"`
	Procedures []string `json:"procedures"`
	First      *CaseRef `json:"first"`
	Second     *CaseRef `json:"second"`

	SOATotal *Centavos       `json:"soaTotal"`
	Docs     map[string]bool `json:"docs"`
	Notes    string          `json:"notes"`
}

// digitsOnly keeps the digits of a typed number: "01-234567890-1" → "012345678901".
func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatPIN writes a 12-digit PIN as XX-XXXXXXXXX-X; anything else as stored.
func FormatPIN(pin string) string {
	if len(pin) != 12 {
		return pin
	}
	return pin[:2] + "-" + pin[2:11] + "-" + pin[11:]
}

// Normalise puts a worksheet into canonical form, or refuses it. It refuses
// only what is malformed — a code of the wrong shape, a PIN with letters, a
// code typed twice — and lets incomplete data through, because a draft is
// allowed to be unfinished. The assessment says what is missing.
func (d *ClaimData) Normalise() error {
	for _, p := range []*string{&d.PatientLast, &d.PatientFirst, &d.PatientMiddle, &d.MemberName, &d.PBEFRef, &d.Accreditation, &d.PhysicianPAN, &d.Notes} {
		*p = strings.TrimSpace(*p)
	}
	for _, pin := range []*string{&d.PatientPIN, &d.MemberPIN} {
		raw := strings.TrimSpace(*pin)
		if strings.IndexFunc(raw, func(r rune) bool { return !(r >= '0' && r <= '9' || r == '-' || r == ' ') }) >= 0 {
			return fmt.Errorf("a PhilHealth number holds only digits, dashes and spaces")
		}
		*pin = digitsOnly(raw)
	}
	d.PatientSex = strings.ToUpper(strings.TrimSpace(d.PatientSex))
	if d.PatientSex != "" && d.PatientSex != "F" && d.PatientSex != "M" {
		return fmt.Errorf("sex is F or M")
	}
	if d.Relationship == "" {
		d.Relationship = "member"
	}
	if !slices.Contains(relationships, d.Relationship) {
		return fmt.Errorf("%q is not a relationship to the member", d.Relationship)
	}
	if _, ok := Categories[d.Category]; !ok {
		return fmt.Errorf("%q is not a member category", d.Category)
	}
	if d.PBEFResult != "" && d.PBEFResult != "eligible" && d.PBEFResult != "not-eligible" {
		return fmt.Errorf("the PBEF result is eligible or not-eligible")
	}
	if d.Level != "" && !slices.Contains(FacilityLevels, d.Level) {
		return fmt.Errorf("%q is not a facility level", d.Level)
	}
	if d.PatientType == "" {
		d.PatientType = "inpatient"
	}
	if !slices.Contains(patientTypes, d.PatientType) {
		return fmt.Errorf("%q is not inpatient or outpatient", d.PatientType)
	}
	if !slices.Contains(dispositions, d.Disposition) {
		return fmt.Errorf("%q is not a disposition", d.Disposition)
	}
	for _, p := range []*Date{&d.PatientBirth, &d.PBEFOn, &d.SPRFor, &d.Admitted, &d.Discharged} {
		n, err := ParseDate(string(*p))
		if err != nil {
			return err
		}
		*p = n
	}
	var err error
	if d.Diagnoses, err = normaliseList(ICD10, d.Diagnoses); err != nil {
		return fmt.Errorf("diagnoses: %w", err)
	}
	if d.Procedures, err = normaliseList(RVS, d.Procedures); err != nil {
		return fmt.Errorf("procedures: %w", err)
	}
	for _, ref := range []**CaseRef{&d.First, &d.Second} {
		if *ref == nil || strings.TrimSpace((*ref).Code) == "" {
			*ref = nil
			continue
		}
		t, err := ParseCodeType(string((*ref).Type))
		if err != nil {
			return err
		}
		c, err := NormaliseCode(t, (*ref).Code)
		if err != nil {
			return fmt.Errorf("case rate: %w", err)
		}
		*ref = &CaseRef{Type: t, Code: c}
	}
	if d.First == nil && d.Second != nil {
		return fmt.Errorf("a second case rate needs a first one")
	}
	if d.First != nil && d.Second != nil && *d.First == *d.Second {
		return fmt.Errorf("%s is claimed as both the first and the second case rate", d.First.Code)
	}
	if err := d.checkSPR(); err != nil {
		return err
	}
	if d.SOATotal != nil && *d.SOATotal < 0 {
		return fmt.Errorf("the SOA total cannot be negative")
	}
	docs := map[string]bool{}
	for k, v := range d.Docs {
		if !slices.Contains(DocumentKeys, k) {
			return fmt.Errorf("%q is not a document this tool tracks", k)
		}
		if v {
			docs[k] = true
		}
	}
	d.Docs = docs
	return nil
}

func (d *ClaimData) checkSPR() error {
	if d.SPRPaid == nil && d.SPRRetroLate == nil {
		d.SPRFor = ""
		return nil
	}
	if d.SPRPaid == nil {
		return fmt.Errorf("enter the months paid before the retroactive ones")
	}
	if d.SPRRetroLate == nil {
		zero := 0
		d.SPRRetroLate = &zero
	}
	if *d.SPRPaid < 0 || *d.SPRPaid > 60 {
		return fmt.Errorf("%d months paid is not possible in the window", *d.SPRPaid)
	}
	if *d.SPRRetroLate < 0 || *d.SPRRetroLate > *d.SPRPaid {
		return fmt.Errorf("the late retroactive months (%d) cannot exceed the months paid (%d)", *d.SPRRetroLate, *d.SPRPaid)
	}
	if d.SPRFor.Zero() {
		d.SPRFor = d.Admitted
	}
	return nil
}

// normaliseList canonicalises a list of codes and refuses one typed twice,
// naming both spellings, rather than quietly keeping one.
func normaliseList(t CodeType, raw []string) ([]string, error) {
	out := []string{}
	seen := map[string]string{}
	for _, r := range raw {
		if strings.TrimSpace(r) == "" {
			continue
		}
		c, err := NormaliseCode(t, r)
		if err != nil {
			return nil, err
		}
		if first, dup := seen[c]; dup {
			return nil, fmt.Errorf("%q and %q are the same code, %s: keep one", first, r, c)
		}
		seen[c] = r
		out = append(out, c)
	}
	return out, nil
}
