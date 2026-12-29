package eclaims

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Line is one amount in the case-rate computation, or the reason there is none.
type Line struct {
	Kind        string   `json:"kind"` // "first", "second" or "tapat"
	Label       string   `json:"label"`
	CodeType    CodeType `json:"codeType,omitempty"`
	Code        string   `json:"code,omitempty"`
	RowID       string   `json:"rowId,omitempty"`
	Description string   `json:"description,omitempty"`
	Source      string   `json:"source,omitempty"`
	URL         string   `json:"url,omitempty"`
	Base        Centavos `json:"base"`
	Amount      Centavos `json:"amount"`
	HasAmount   bool     `json:"hasAmount"`
	Basis       string   `json:"basis"`
	Unconfirmed bool     `json:"unconfirmed,omitempty"`
}

// Tapat is the TAPAT top-up verdict. "undetermined" is never shown as "no".
type Tapat struct {
	State  string `json:"state"` // "applies", "not-applicable", "undetermined"
	Why    string `json:"why"`
	Source string `json:"source"`
}

// Finding is one requirement a claim fails, or could not be checked against.
type Finding struct {
	Req      string `json:"req"`
	Severity string `json:"severity"` // "block" or "warn"
	Title    string `json:"title"`
	Text     string `json:"text"`
	Source   string `json:"source"` // empty: not sourced, this tool's own assumption
	URL      string `json:"url,omitempty"`
}

// Candidate is a rate row that could be claimed for this confinement.
type Candidate struct {
	CodeType    CodeType `json:"codeType"`
	Code        string   `json:"code"`
	RowID       string   `json:"rowId"`
	Description string   `json:"description"`
	Amount      Centavos `json:"amount"`
	Confirmed   bool     `json:"confirmed"`
	Class       string   `json:"class"`
}

// Assessment is what the claim builder shows: the computed case rate, every
// finding with the rule it came from, and whether the claim may be recorded as filed.
type Assessment struct {
	FilingOn       Date        `json:"filingOn"`
	Lines          []Line      `json:"lines"`
	Tapat          Tapat       `json:"tapat"`
	Total          Centavos    `json:"total"`
	TotalKnown     bool        `json:"totalKnown"`
	TotalNote      string      `json:"totalNote"`
	Findings       []Finding   `json:"findings"`
	Blocking       int         `json:"blocking"`
	Warnings       int         `json:"warnings"`
	Draft          bool        `json:"draft"`
	CanFile        bool        `json:"canFile"`
	FilingDue      Date        `json:"filingDue,omitempty"`
	FilingDaysLeft *int        `json:"filingDaysLeft,omitempty"`
	Candidates     []Candidate `json:"candidates"`
	Params         Params      `json:"params"`
}

type assessor struct {
	d     ClaimData
	rates []RateRow
	p     Params
	today Date
	a     Assessment
}

func (x *assessor) find(id, severity, text string) {
	r := requirement(id)
	if severity == "" {
		severity = r.Severity
	}
	x.a.Findings = append(x.a.Findings, Finding{Req: id, Severity: severity, Title: r.Title, Text: text, Source: r.Source, URL: r.URL})
}

// Assess checks one worksheet. filingOn is the day the claim is (or would be)
// filed: today for a draft, the filing date for a filed claim. Nothing here
// reads a clock; the caller passes both days, so the result can be tested.
func Assess(d ClaimData, rates []RateRow, p Params, today, filingOn Date) Assessment {
	x := &assessor{d: d, rates: rates, p: p, today: today}
	x.a = Assessment{FilingOn: filingOn, Lines: []Line{}, Findings: []Finding{}, Candidates: []Candidate{}, Params: p}
	x.member()
	x.confinement(filingOn)
	first := x.caseRate("first", d.First)
	if d.Second != nil {
		x.caseRate("second", d.Second)
	}
	x.tapat(first)
	x.documents(filingOn, first)
	x.candidates()
	x.finish()
	return x.a
}

func (x *assessor) member() {
	d := x.d
	if len(d.PatientPIN) != 12 {
		x.find("pin", "", pinProblem(d.PatientPIN, "the patient's"))
	}
	if d.PatientLast == "" || d.PatientFirst == "" {
		x.find("names", "", "the last name or the first name is empty")
	}
	if d.PatientBirth.Zero() || d.PatientSex == "" {
		x.find("birth-sex", "", "the birth date or the sex is not recorded")
	} else if !d.Admitted.Zero() && d.PatientBirth.After(d.Admitted) {
		x.find("birth-sex", "", fmt.Sprintf("the birth date %s is after the admission on %s", d.PatientBirth, d.Admitted))
	}
	if d.Relationship != "member" && (len(d.MemberPIN) != 12 || d.MemberName == "") {
		x.find("dependent", "", "the patient is the member's "+d.Relationship+": record the member's name and "+pinProblem(d.MemberPIN, "the member's"))
	}
	switch {
	case d.PBEFOn.Zero() || d.PBEFResult == "":
		x.find("pbef", "", "no PBEF check is recorded: record the day you ran it and its result")
	case d.PBEFResult == "not-eligible":
		x.find("pbef-negative", "", fmt.Sprintf("the PBEF run on %s reported the patient not eligible", d.PBEFOn))
	}
}

// pinProblem describes a PIN without ever repeating it.
func pinProblem(pin, whose string) string {
	if pin == "" {
		return whose + " PhilHealth number is not recorded"
	}
	return fmt.Sprintf("%s PhilHealth number as recorded holds %d digits, not 12", whose, len(pin))
}

func (x *assessor) confinement(filingOn Date) {
	d := x.d
	if d.Level == "" || d.Accreditation == "" {
		x.find("facility", "", "the facility level or the facility's PhilHealth accreditation number is not recorded")
	}
	if d.PhysicianPAN == "" {
		x.find("physician", "", "no accreditation number is recorded for the attending physician")
	}
	switch {
	case d.Admitted.Zero():
		x.find("dates", "", "the admission date is not recorded")
	case d.Admitted.After(x.today):
		x.find("dates", "", fmt.Sprintf("the admission date %s is in the future", d.Admitted))
	}
	switch {
	case d.Discharged.Zero():
		x.find("dates", "", "the discharge date is not recorded: a confinement is claimed after discharge")
	case d.Discharged.After(x.today):
		x.find("dates", "", fmt.Sprintf("the discharge date %s is in the future", d.Discharged))
	case !d.Admitted.Zero() && d.Discharged.Before(d.Admitted):
		x.find("dates", "", fmt.Sprintf("discharge on %s is before admission on %s", d.Discharged, d.Admitted))
	}
	if len(d.Diagnoses) == 0 {
		x.find("diagnosis", "", "no ICD-10 diagnosis is entered")
	}
	if !d.Discharged.Zero() {
		due := d.Discharged.AddDays(x.p.FilingDays)
		left := filingOn.DaysUntil(due)
		x.a.FilingDue, x.a.FilingDaysLeft = due, &left
		if left < 0 {
			x.find("filing-window", "", fmt.Sprintf("the %d-day period from discharge on %s ended on %s, %d days before %s: PhilHealth's late-filing rules apply", x.p.FilingDays, d.Discharged, due, -left, filingOn))
		}
	}
}

// lookup finds the one row that prices a code for this facility and admission.
func (x *assessor) lookup(ref *CaseRef) (RateRow, string) {
	d := x.d
	if d.Level == "" || d.Admitted.Zero() {
		return RateRow{}, "no amount until the facility level and the admission date are recorded: a case rate depends on both"
	}
	var hits, other []RateRow
	for _, r := range x.rates {
		if r.AppliesTo(ref.Type, ref.Code, d.Level, d.Admitted) {
			hits = append(hits, r)
		} else if r.Active() && r.CodeType == ref.Type && r.Code == ref.Code {
			other = append(other, r)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], ""
	case 0:
		msg := fmt.Sprintf("%s %s is not in this tool's rate table for a %s facility admitted on %s, so no peso amount is shown", ref.Type, ref.Code, d.Level, d.Admitted)
		for _, o := range other {
			msg += fmt.Sprintf("; row %s covers %s from %s%s", o.ID, levelsText(o.Levels), o.From, toText(o.To))
		}
		return RateRow{}, msg + ". Add the row from the circular that sets this rate, on the Case rates tab."
	}
	ids := []string{}
	for _, h := range hits {
		ids = append(ids, h.ID)
	}
	return RateRow{}, fmt.Sprintf("rows %s all price %s %s for this facility and day, so this tool cannot tell which applies: withdraw the wrong one", strings.Join(ids, ", "), ref.Type, ref.Code)
}

func levelsText(l []string) string {
	if len(l) == 0 {
		return "every facility level"
	}
	return strings.Join(l, ", ")
}

func toText(to Date) string {
	if to.Zero() {
		return ""
	}
	return " to " + string(to)
}

func (x *assessor) caseRate(kind string, ref *CaseRef) *RateRow {
	d := x.d
	label := map[string]string{"first": "First case rate", "second": "Second case rate"}[kind]
	if ref == nil {
		x.find("rate-in-data", "", "no first case rate is chosen: pick the diagnosis, procedure or package this confinement is claimed under")
		return nil
	}
	line := Line{Kind: kind, Label: label, CodeType: ref.Type, Code: ref.Code}
	switch ref.Type {
	case ICD10:
		if !slices.Contains(d.Diagnoses, ref.Code) {
			x.find("code-on-claim", "", fmt.Sprintf("the %s case rate is for diagnosis %s, which is not among this claim's diagnoses", kind, ref.Code))
		}
	case RVS:
		if !slices.Contains(d.Procedures, ref.Code) {
			x.find("code-on-claim", "", fmt.Sprintf("the %s case rate is for procedure %s, which is not among this claim's procedures", kind, ref.Code))
		}
	}
	row, why := x.lookup(ref)
	if why != "" {
		line.Basis = why
		x.find("rate-in-data", "", why)
		x.a.Lines = append(x.a.Lines, line)
		return nil
	}
	line.RowID, line.Description, line.Source, line.URL, line.Base = row.ID, row.Description, row.Source(), row.SourceURL, row.Amount
	if !row.IsConfirmed() {
		line.Unconfirmed = true
		x.a.Draft = true
		x.find("rate-confirmed", "", fmt.Sprintf("row %s (%s %s, PHP %s) has not been confirmed by you: confirm it on the Case rates tab before filing", row.ID, row.CodeType, row.Code, row.Amount))
	}
	x.pairing(row, kind)
	switch kind {
	case "first":
		line.Amount, line.HasAmount, line.Basis = row.Amount, true, "the full case rate"
		if row.HAMAPaysSOA && (d.Disposition == "hama" || d.Disposition == "absconded") {
			if d.SOATotal == nil {
				line.HasAmount, line.Amount = false, 0
				line.Basis = "discharged " + d.Disposition + ": PhilHealth pays the SOA amount, not more than the rate — enter the SOA total"
				x.find("hama-soa", "", "the disposition is "+d.Disposition+" and no SOA total is entered")
			} else {
				line.Amount = min(*d.SOATotal, row.Amount)
				line.Basis = fmt.Sprintf("discharged %s: the SOA total PHP %s, not more than the rate PHP %s", d.Disposition, *d.SOATotal, row.Amount)
			}
		}
	case "second":
		switch row.SecondCaseRate {
		case "no":
			line.Basis = "this rate may not be claimed as a second case rate"
			x.find("second-allowed", "", fmt.Sprintf("row %s (%s %s) may not be claimed as a second case rate", row.ID, row.CodeType, row.Code))
		case "":
			line.Basis = "no amount: the row does not say whether a second case rate is paid at 50% or in full"
			x.find("second-share", "", fmt.Sprintf("row %s does not record the second case rate share: set it from the circular", row.ID))
		case "50":
			line.Amount, line.HasAmount, line.Basis = row.Amount.Percent(50), true, fmt.Sprintf("50%% of PHP %s, rounded half up to the centavo", row.Amount)
		case "100":
			line.Amount, line.HasAmount, line.Basis = row.Amount, true, "the full case rate, as the row records"
		}
	}
	x.a.Lines = append(x.a.Lines, line)
	return &row
}

// pairing checks the diagnosis against what the procedure needs. Where this
// tool's data holds no rule for the pair, it says "not checked" — never "matched".
func (x *assessor) pairing(row RateRow, kind string) {
	d := x.d
	if row.CodeType != RVS && row.CodeType != Package {
		return
	}
	if row.RequiresIndication && len(d.Diagnoses) == 0 {
		x.find("cs-indication", "", fmt.Sprintf("%s %s needs the ICD-10 code of its indication and this claim has no diagnosis", row.CodeType, row.Code))
		return
	}
	if len(row.Indications) == 0 {
		if row.RequiresIndication {
			x.find("indication-list", "warn", fmt.Sprintf("pairing NOT checked: this tool's data lists no ICD-10 indications for %s %s, so whether %s is an accepted indication is unknown. Add the codes your PhilHealth office accepts to row %s.", row.CodeType, row.Code, strings.Join(d.Diagnoses, ", "), row.ID))
		}
		return
	}
	for _, dx := range d.Diagnoses {
		for _, e := range row.Indications {
			if MatchesIndication(dx, e) {
				return
			}
		}
	}
	x.find("indication-list", "", fmt.Sprintf("none of the diagnoses (%s) is in your indication list for %s %s (%s)", strings.Join(d.Diagnoses, ", "), row.CodeType, row.Code, strings.Join(row.Indications, ", ")))
}

func (x *assessor) tapat(first *RateRow) {
	d, p := x.d, x.p
	t := &x.a.Tapat
	t.Source = "PhilHealth Circular No. 2026-0023"
	no := func(why string) { t.State, t.Why = "not-applicable", why }
	unknown := func(why string) {
		t.State, t.Why = "undetermined", why
		x.find("tapat", "", "the TAPAT top-up could not be worked out: "+why)
	}
	switch {
	case first == nil:
		t.State, t.Why = "undetermined", "there is no priced first case rate to take 20% of"
		return
	case d.Admitted.Zero():
		t.State, t.Why = "undetermined", "no admission date"
		return
	case !d.Admitted.Within(p.TapatFrom, p.TapatTo):
		no(fmt.Sprintf("admitted on %s, outside the TAPAT period %s to %s (sections X and VII)", d.Admitted, p.TapatFrom, p.TapatTo))
		return
	case d.PatientType != "inpatient":
		no("the top-up is for inpatient cases only (section V.A.2)")
		return
	case first.Class == "":
		unknown(fmt.Sprintf("row %s does not record its package class, and Rationalized Case Rates, Z Benefits, outpatient and multi-session packages are excluded (section V.A.3, Annex A)", first.ID))
		return
	case first.Class != "standard":
		no(fmt.Sprintf("the first case rate is a %s, excluded from the top-up (section V.A.3, Annex A)", PackageClasses[first.Class]))
		return
	case d.Category == "":
		unknown("the member's category is not recorded: only Direct Contributors and their qualified dependents qualify (sections III.B, V.B)")
		return
	case d.Category == "indirect":
		no("Indirect Contributors do not qualify; only contributions as a Direct Contributor count (sections V.B.2, V.B.6)")
		return
	case d.Category == "lifetime":
		no("Lifetime Members are not eligible unless they resume contributing (section V.B.4)")
		return
	case d.Category == "direct-share-waived":
		no("an employed PWD or solo parent whose employee share is not collected is not eligible (section V.B.5)")
		return
	case d.SPRPaid == nil:
		unknown(fmt.Sprintf("the contribution counts for the %d months before admission are not entered", p.SPRWindow))
		return
	case d.SPRFor != d.Admitted:
		unknown(fmt.Sprintf("the contribution counts were entered for an admission on %s; the admission is now %s — re-enter them for the new window", d.SPRFor, d.Admitted))
		return
	case *d.SPRPaid > p.SPRWindow:
		unknown(fmt.Sprintf("%d months paid were entered, more than the %d months the window holds: re-read the contribution record for the %d months before admission", *d.SPRPaid, p.SPRWindow, p.SPRWindow))
		return
	}
	counted := *d.SPRPaid - *d.SPRRetroLate
	if counted < p.SPRMonths {
		no(fmt.Sprintf("%d monthly contributions count (%d paid, %d retroactive ones paid less than %d months before admission do not count); at least %d of the %d months before admission are needed (section IV.H)", counted, *d.SPRPaid, *d.SPRRetroLate, p.RetroMinMonths, p.SPRMonths, p.SPRWindow))
		return
	}
	if d.PBEFResult == "not-eligible" {
		no("the PBEF reported the patient not eligible; eligibility is confirmed through the PBEF (section V.B.7)")
		return
	}
	amount := first.Amount.Percent(p.TapatPercent)
	t.State = "applies"
	t.Why = fmt.Sprintf("%d of %d months count; %d%% of the first case rate PHP %s, rounded half up to the centavo (the circular states no rounding rule)", counted, p.SPRWindow, p.TapatPercent, first.Amount)
	x.a.Lines = append(x.a.Lines, Line{Kind: "tapat", Label: "TAPAT top-up", RowID: first.ID, Source: "PhilHealth Circular No. 2026-0023, V.A.2 and V.F.6.b", URL: srcPC0023, Base: first.Amount, Amount: amount, HasAmount: true, Basis: t.Why, Unconfirmed: !first.IsConfirmed()})
}

func (x *assessor) documents(filingOn Date, first *RateRow) {
	d := x.d
	has := func(k string) bool { return d.Docs[k] }
	if !has("CF2") {
		x.find("cf2", "", "Claim Form 2 is not marked ready")
	}
	if !has("CF1") {
		x.find("cf1", "", "Claim Form 1 is not marked ready")
	}
	if !has("CSF") {
		x.find("csf", "", "the Claim Signature Form is not marked ready")
	}
	if d.PatientType == "inpatient" {
		detail := false
		for _, l := range x.a.Lines {
			for _, r := range x.rates {
				if r.ID == l.RowID && r.RequiresCF4Detail {
					detail = true
				}
			}
		}
		if !has("CF4") {
			if detail {
				x.find("cf4-detail", "", "this package needs a detailed CF4 and CF4 is not marked ready")
			} else {
				x.find("cf4", "", "Claim Form 4 is not marked ready")
			}
		}
		if !filingOn.Before(x.p.ESOAXMLFrom) && !has("ESOA_XML") {
			x.find("esoa-xml", "", fmt.Sprintf("the XML electronic Statement of Account is not marked ready; from %s a PDF statement is returned", x.p.ESOAXMLFrom))
		}
		if (d.Discharged.Zero() || !d.Discharged.Before(x.p.CF5From)) && !has("CF5") {
			x.find("cf5", "", fmt.Sprintf("Claim Form 5 is not marked ready; it is compulsory for inpatient discharges from %s", x.p.CF5From))
		}
	}
	if x.a.Tapat.State == "applies" {
		if !has("SOOF") {
			x.find("soof", "", "the TAPAT top-up is claimed and the Summary of Other Funding Sources Form is not marked ready")
		}
		if !has("PBEF") || d.PBEFResult != "eligible" {
			x.find("soof", "", "the TAPAT top-up is claimed: it must be supported by the TAPAT PBEF showing the member eligible")
		}
	}
}

func (x *assessor) candidates() {
	d := x.d
	if d.Level == "" || d.Admitted.Zero() {
		return
	}
	for _, r := range x.rates {
		on := (r.CodeType == ICD10 && slices.Contains(d.Diagnoses, r.Code)) ||
			(r.CodeType == RVS && slices.Contains(d.Procedures, r.Code)) || r.CodeType == Package
		if on && r.AppliesTo(r.CodeType, r.Code, d.Level, d.Admitted) {
			x.a.Candidates = append(x.a.Candidates, Candidate{r.CodeType, r.Code, r.ID, r.Description, r.Amount, r.IsConfirmed(), r.Class})
		}
	}
	sort.SliceStable(x.a.Candidates, func(i, j int) bool { return x.a.Candidates[i].Amount > x.a.Candidates[j].Amount })
}

func (x *assessor) finish() {
	order := map[string]int{}
	for i, r := range Requirements {
		order[r.ID] = i
	}
	sort.SliceStable(x.a.Findings, func(i, j int) bool {
		fi, fj := x.a.Findings[i], x.a.Findings[j]
		if (fi.Severity == "block") != (fj.Severity == "block") {
			return fi.Severity == "block"
		}
		return order[fi.Req] < order[fj.Req]
	})
	for _, f := range x.a.Findings {
		if f.Severity == "block" {
			x.a.Blocking++
		} else {
			x.a.Warnings++
		}
	}
	known := len(x.a.Lines) > 0
	var notes []string
	for _, l := range x.a.Lines {
		if l.HasAmount {
			x.a.Total += l.Amount
		} else {
			known = false
			notes = append(notes, l.Label+" has no amount")
		}
	}
	if x.a.Tapat.State == "undetermined" {
		notes = append(notes, "the TAPAT top-up could not be worked out and is not included")
	}
	x.a.TotalKnown = known
	x.a.TotalNote = strings.Join(notes, "; ")
	x.a.CanFile = x.a.Blocking == 0 && !x.a.Draft && known
}
