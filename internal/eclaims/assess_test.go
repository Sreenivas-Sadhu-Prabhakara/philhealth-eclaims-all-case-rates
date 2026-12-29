package eclaims

import (
	"strings"
	"testing"
)

var (
	today = MustDate("2026-12-29")
	ptr   = func(n int) *int { return &n }
	peso  = func(p int64) *Centavos { c := Centavos(p * 100); return &c }
)

// confirmedSeed returns the seed rows with every one confirmed, as an operator would after checking them.
func confirmedSeed() []RateRow {
	rows := SeedRates("2026-12-29T00:00:00Z")
	for i := range rows {
		rows[i].Confirmed = &Confirmation{On: today, By: "test", From: rows[i].From, Amount: rows[i].Amount}
	}
	return rows
}

// pneumonia is a made-up standard row priced at the illustrative figure in PC 2026-0023 V.C.
func pneumonia(class string) RateRow {
	r := RateRow{ID: "R900", CodeType: ICD10, Code: "J18.9", Description: "Pneumonia, moderate (test row)", Amount: 2925000,
		Levels: []string{"L1", "L2", "L3"}, From: MustDate("2024-01-01"), Circular: "test", Class: class, SecondCaseRate: "50"}
	r.Confirmed = &Confirmation{On: today, By: "test", From: r.From, Amount: r.Amount}
	return r
}

// nsd is a complete normal-delivery claim: every check passes once the rows are confirmed.
func nsd() ClaimData {
	d := ClaimData{
		PatientLast: "Santos", PatientFirst: "Ana", PatientBirth: "1996-05-02", PatientSex: "F", PatientPIN: "01-234567890-1",
		Relationship: "member", Category: "direct", PBEFOn: "2026-10-01", PBEFResult: "eligible",
		Level: "L2", Accreditation: "H12345", PhysicianPAN: "1234-5678901-2", PatientType: "inpatient",
		Admitted: "2026-10-01", Discharged: "2026-10-03", Disposition: "improved",
		Diagnoses: []string{"O80.0"}, First: &CaseRef{Type: Package, Code: "NSD01"},
		Docs: map[string]bool{"CF1": true, "CF2": true, "CF4": true, "CF5": true, "CSF": true, "ESOA_XML": true, "PBEF": true},
	}
	if err := d.Normalise(); err != nil {
		panic(err)
	}
	return d
}

func has(a Assessment, req, severity string) *Finding {
	for i, f := range a.Findings {
		if f.Req == req && (severity == "" || f.Severity == severity) {
			return &a.Findings[i]
		}
	}
	return nil
}

func TestCompleteNormalDeliveryIsPricedFromTheCircular(t *testing.T) {
	a := Assess(nsd(), confirmedSeed(), DefaultParams(), today, today)
	if !a.CanFile || a.Blocking != 0 {
		t.Fatalf("a complete claim cannot be filed: %+v", a.Findings)
	}
	if a.Total != 2900000 || !a.TotalKnown || a.Lines[0].Source != "PhilHealth Circular No. 2026-0005, V.P Table 1" {
		t.Fatalf("NSD01 priced %s from %q", a.Total, a.Lines[0].Source)
	}
	if a.Tapat.State != "not-applicable" {
		t.Fatalf("TAPAT before 2027 reads %q", a.Tapat.State)
	}
}

func TestUnconfirmedRateIsDraftAndCannotBeFiled(t *testing.T) {
	a := Assess(nsd(), SeedRates("x"), DefaultParams(), today, today)
	if a.CanFile || !a.Draft || has(a, "rate-confirmed", "block") == nil {
		t.Fatalf("an unconfirmed seed figure did not block filing: %+v", a)
	}
	if !a.Lines[0].Unconfirmed || a.Lines[0].Amount != 2900000 {
		t.Fatal("the unconfirmed line should show its figure, marked unconfirmed")
	}
}

func TestNoPesoAmountForACodeLevelOrDateTheTableDoesNotCover(t *testing.T) {
	for name, edit := range map[string]func(*ClaimData){
		"birthing home":       func(d *ClaimData) { d.Level = "birthing-home" },
		"before the circular": func(d *ClaimData) { d.Admitted, d.Discharged = "2026-04-01", "2026-04-02" },
		"code not in table":   func(d *ClaimData) { d.First = &CaseRef{Type: ICD10, Code: "J18.9"}; d.Diagnoses = []string{"J18.9"} },
		"no facility level":   func(d *ClaimData) { d.Level = "" },
	} {
		d := nsd()
		edit(&d)
		a := Assess(d, confirmedSeed(), DefaultParams(), today, today)
		if a.Lines[0].HasAmount || a.Lines[0].Amount != 0 || a.TotalKnown || a.CanFile {
			t.Errorf("%s: a peso amount was shown: %+v", name, a.Lines[0])
		}
		if has(a, "rate-in-data", "block") == nil {
			t.Errorf("%s: no blocking finding", name)
		}
	}
	d := nsd()
	d.Level = "infirmary"
	f := has(Assess(d, confirmedSeed(), DefaultParams(), today, today), "rate-in-data", "")
	if f == nil || !strings.Contains(f.Text, "covers L1, L2, L3") {
		t.Fatalf("the miss does not say which levels the row covers: %+v", f)
	}
}

func TestTwoRowsForTheSameCaseAreRefusedNotGuessed(t *testing.T) {
	rows := confirmedSeed()
	dup := rows[0]
	dup.ID, dup.Amount = "R099", 3100000
	dup.Confirmed = &Confirmation{Amount: dup.Amount, From: dup.From}
	a := Assess(nsd(), append(rows, dup), DefaultParams(), today, today)
	if a.Lines[0].HasAmount || !strings.Contains(has(a, "rate-in-data", "").Text, "R001, R099") {
		t.Fatalf("overlapping rows were not refused: %+v", a.Lines[0])
	}
}

func TestMaternalRateCannotBeASecondCaseRate(t *testing.T) {
	d := nsd()
	d.Procedures = []string{"58120"}
	d.Second = &CaseRef{Type: RVS, Code: "58120"}
	a := Assess(d, confirmedSeed(), DefaultParams(), today, today)
	if has(a, "second-allowed", "block") == nil || a.Lines[1].HasAmount || a.CanFile {
		t.Fatalf("D&C as a second case rate was not refused: %+v", a.Lines)
	}
}

func TestSecondCaseRateShare(t *testing.T) {
	rows := append(confirmedSeed(), pneumonia("standard"))
	d := nsd()
	d.Diagnoses = []string{"O80.0", "J18.9"}
	d.Second = &CaseRef{Type: ICD10, Code: "J18.9"}
	a := Assess(d, rows, DefaultParams(), today, today)
	if a.Lines[1].Amount != 1462500 || a.Total != 2900000+1462500 {
		t.Fatalf("a 50%% second case rate came to %s, total %s", a.Lines[1].Amount, a.Total)
	}
	rows[len(rows)-1].SecondCaseRate = ""
	a = Assess(d, rows, DefaultParams(), today, today)
	if a.Lines[1].HasAmount || has(a, "second-share", "block") == nil || a.TotalKnown {
		t.Fatal("a second case rate of unknown share was priced")
	}
}

func cs(diagnosis string) ClaimData {
	d := nsd()
	d.Diagnoses = []string{diagnosis}
	d.Procedures = []string{"59513"}
	d.First = &CaseRef{Type: RVS, Code: "59513"}
	return d
}

func TestPairingIsNeverReportedAsCheckedWhenThereIsNoRule(t *testing.T) {
	a := Assess(cs("O82.0"), confirmedSeed(), DefaultParams(), today, today)
	f := has(a, "indication-list", "warn")
	if f == nil || !strings.Contains(f.Text, "NOT checked") {
		t.Fatalf("a cesarean with no indication list read as paired: %+v", a.Findings)
	}
	rows := confirmedSeed()
	rows[1].Indications = []string{"O82", "O32.1"}
	if a := Assess(cs("o820"), rows, DefaultParams(), today, today); has(a, "indication-list", "") != nil {
		t.Fatalf("O82.0 under listed O82 was flagged: %+v", has(a, "indication-list", ""))
	}
	if a := Assess(cs("O80.0"), rows, DefaultParams(), today, today); has(a, "indication-list", "block") == nil || a.CanFile {
		t.Fatal("O80.0 for a cesarean passed an indication list without it")
	}
	d := cs("O82.0")
	d.Diagnoses = nil
	if a := Assess(d, rows, DefaultParams(), today, today); has(a, "cs-indication", "block") == nil {
		t.Fatal("a cesarean with no diagnosis was not refused")
	}
}

func TestCaseRateMustBeForACodeOnTheClaim(t *testing.T) {
	d := cs("O82.0")
	d.Procedures = []string{"58120"}
	if a := Assess(d, confirmedSeed(), DefaultParams(), today, today); has(a, "code-on-claim", "block") == nil {
		t.Fatal("59513 was priced though the claim's procedure is 58120")
	}
}

func TestHAMAPaysTheSOANotMoreThanTheRate(t *testing.T) {
	for _, k := range []struct {
		soa  *Centavos
		want Centavos
		ok   bool
	}{{peso(20000), 2000000, true}, {peso(40000), 2900000, true}, {nil, 0, false}} {
		d := nsd()
		d.Disposition, d.SOATotal = "hama", k.soa
		a := Assess(d, confirmedSeed(), DefaultParams(), today, today)
		if a.Lines[0].HasAmount != k.ok || a.Lines[0].Amount != k.want {
			t.Errorf("HAMA with SOA %v paid %s (has %v)", k.soa, a.Lines[0].Amount, a.Lines[0].HasAmount)
		}
	}
}

func tapatClaim() (ClaimData, []RateRow) {
	d := nsd()
	d.Admitted, d.Discharged = "2027-01-05", "2027-01-08"
	d.Diagnoses = []string{"J18.9"}
	d.First = &CaseRef{Type: ICD10, Code: "J18.9"}
	d.SPRPaid, d.SPRRetroLate, d.SPRFor = ptr(15), ptr(0), "2027-01-05"
	d.Docs["SOOF"] = true
	return d, append(confirmedSeed(), pneumonia("standard"))
}

var in2027 = MustDate("2027-01-20")

func TestTapatMatchesTheCircularsIllustration(t *testing.T) {
	d, rows := tapatClaim()
	a := Assess(d, rows, DefaultParams(), in2027, in2027)
	if a.Tapat.State != "applies" || a.Lines[1].Amount != 585000 || a.Total != 3510000 {
		t.Fatalf("PHP 29,250 + 20%% gave %s (TAPAT %s: %s)", a.Total, a.Tapat.State, a.Tapat.Why)
	}
	if !a.CanFile {
		t.Fatalf("complete TAPAT claim blocked: %+v", a.Findings)
	}
	delete(d.Docs, "SOOF")
	if a := Assess(d, rows, DefaultParams(), in2027, in2027); has(a, "soof", "block") == nil {
		t.Fatal("TAPAT without the SOOF was not blocked")
	}
}

func TestTapatOnlyWhereTheCircularAllowsIt(t *testing.T) {
	cases := map[string]struct {
		edit  func(*ClaimData, []RateRow)
		state string
	}{
		"admitted 31 Dec 2026":         {func(d *ClaimData, _ []RateRow) { d.Admitted, d.SPRFor = "2026-12-31", "2026-12-31" }, "not-applicable"},
		"rationalized first rate":      {func(_ *ClaimData, r []RateRow) { r[len(r)-1].Class = "rationalized" }, "not-applicable"},
		"package class not set":        {func(_ *ClaimData, r []RateRow) { r[len(r)-1].Class = "" }, "undetermined"},
		"indirect contributor":         {func(d *ClaimData, _ []RateRow) { d.Category = "indirect" }, "not-applicable"},
		"lifetime member":              {func(d *ClaimData, _ []RateRow) { d.Category = "lifetime" }, "not-applicable"},
		"category not recorded":        {func(d *ClaimData, _ []RateRow) { d.Category = "" }, "undetermined"},
		"14 months after late retro":   {func(d *ClaimData, _ []RateRow) { d.SPRPaid, d.SPRRetroLate = ptr(15), ptr(1) }, "not-applicable"},
		"counts not entered":           {func(d *ClaimData, _ []RateRow) { d.SPRPaid, d.SPRRetroLate = nil, nil }, "undetermined"},
		"counts for another admission": {func(d *ClaimData, _ []RateRow) { d.SPRFor = "2026-11-01" }, "undetermined"},
		"PBEF says not eligible":       {func(d *ClaimData, _ []RateRow) { d.PBEFResult = "not-eligible" }, "not-applicable"},
		"outpatient":                   {func(d *ClaimData, _ []RateRow) { d.PatientType = "outpatient" }, "not-applicable"},
		"more months than the window":  {func(d *ClaimData, _ []RateRow) { d.SPRPaid = ptr(19) }, "undetermined"},
	}
	for name, k := range cases {
		d, rows := tapatClaim()
		k.edit(&d, rows)
		a := Assess(d, rows, DefaultParams(), in2027, in2027)
		if a.Tapat.State != k.state {
			t.Errorf("%s: TAPAT %q (%s), want %q", name, a.Tapat.State, a.Tapat.Why, k.state)
		}
		for _, l := range a.Lines {
			if l.Kind == "tapat" {
				t.Errorf("%s: a TAPAT line was added", name)
			}
		}
		if k.state == "undetermined" && (has(a, "tapat", "warn") == nil || !strings.Contains(a.TotalNote, "TAPAT")) {
			t.Errorf("%s: an undetermined top-up was not flagged", name)
		}
	}
}

func TestTapatNeverOnTheSecondCaseRate(t *testing.T) {
	d, rows := tapatClaim()
	d.Procedures = []string{"58120"}
	other := pneumonia("standard")
	other.ID, other.Code, other.CodeType, other.Amount = "R901", "11111", RVS, 1000000
	other.Confirmed.Amount = other.Amount
	d.Procedures = []string{"11111"}
	d.Second = &CaseRef{Type: RVS, Code: "11111"}
	a := Assess(d, append(rows, other), DefaultParams(), in2027, in2027)
	var tapat Line
	for _, l := range a.Lines {
		if l.Kind == "tapat" {
			tapat = l
		}
	}
	if tapat.Amount != 585000 || a.Total != 2925000+500000+585000 {
		t.Fatalf("top-up %s, total %s: the second case rate was topped up", tapat.Amount, a.Total)
	}
}

func TestEClaims3DocumentsByDate(t *testing.T) {
	d := nsd()
	delete(d.Docs, "CF5")
	delete(d.Docs, "ESOA_XML")
	a := Assess(d, confirmedSeed(), DefaultParams(), today, today)
	if has(a, "cf5", "block") == nil || has(a, "esoa-xml", "block") == nil {
		t.Fatal("missing CF5 or XML eSOA did not block a 2026 inpatient claim")
	}
	d.Admitted, d.Discharged = "2026-07-29", "2026-07-31"
	a = Assess(d, confirmedSeed(), DefaultParams(), MustDate("2026-07-31"), MustDate("2026-07-31"))
	if has(a, "cf5", "") != nil {
		t.Fatal("CF5 demanded for a discharge before 1 August 2026")
	}
	d.Admitted, d.Discharged = "2026-06-28", "2026-06-29"
	a = Assess(d, confirmedSeed(), DefaultParams(), MustDate("2026-06-30"), MustDate("2026-06-30"))
	if has(a, "esoa-xml", "") != nil {
		t.Fatal("XML eSOA demanded for a filing before 1 July 2026")
	}
	d = nsd()
	delete(d.Docs, "CF4")
	if has(Assess(d, confirmedSeed(), DefaultParams(), today, today), "cf4-detail", "block") == nil {
		t.Fatal("NSD without a CF4 was not blocked")
	}
}

func TestFilingWindowCountsSixtyDaysFromDischarge(t *testing.T) {
	d := nsd() // discharged 2026-10-03
	a := Assess(d, confirmedSeed(), DefaultParams(), today, MustDate("2026-12-02"))
	if a.FilingDue != "2026-12-02" || *a.FilingDaysLeft != 0 || has(a, "filing-window", "") != nil {
		t.Fatalf("on the 60th day: due %s, left %d", a.FilingDue, *a.FilingDaysLeft)
	}
	a = Assess(d, confirmedSeed(), DefaultParams(), today, MustDate("2026-12-03"))
	if *a.FilingDaysLeft != -1 || has(a, "filing-window", "warn") == nil {
		t.Fatal("the 61st day was not flagged late")
	}
}

func TestImpossibleDatesBlock(t *testing.T) {
	for name, edit := range map[string]func(*ClaimData){
		"discharge before admission": func(d *ClaimData) { d.Discharged = "2026-09-30" },
		"discharge in the future":    func(d *ClaimData) { d.Discharged = "2027-01-02" },
		"not yet discharged":         func(d *ClaimData) { d.Discharged = "" },
		"born after admission":       func(d *ClaimData) { d.PatientBirth = "2026-11-01" },
	} {
		d := nsd()
		edit(&d)
		if a := Assess(d, confirmedSeed(), DefaultParams(), today, today); a.CanFile {
			t.Errorf("%s: could be filed", name)
		}
	}
}

func TestFindingsNeverRepeatThePIN(t *testing.T) {
	d := nsd()
	d.PatientPIN = "0123456789"
	d.Relationship, d.MemberPIN = "child", "98765"
	for _, f := range Assess(d, confirmedSeed(), DefaultParams(), today, today).Findings {
		if strings.Contains(f.Text, "0123456789") || strings.Contains(f.Text, "98765") {
			t.Fatalf("a finding repeats a PhilHealth number: %s", f.Text)
		}
	}
}

func TestEveryFindingCarriesItsRuleAndUnsourcedOnesSaySo(t *testing.T) {
	a := Assess(ClaimData{}, SeedRates("x"), DefaultParams(), today, today)
	if len(a.Findings) < 8 {
		t.Fatalf("an empty claim produced only %d findings", len(a.Findings))
	}
	for _, f := range a.Findings {
		if f.Title == "" {
			t.Errorf("finding %s has no rule", f.Req)
		}
	}
	sourced := 0
	for _, r := range Requirements {
		if r.Source != "" {
			sourced++
			if r.URL == "" {
				t.Errorf("%s names a source with no link", r.ID)
			}
		}
	}
	if sourced == 0 || sourced == len(Requirements) {
		t.Fatalf("%d of %d requirements sourced: the listing would mislead", sourced, len(Requirements))
	}
}
