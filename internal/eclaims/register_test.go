package eclaims

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func init() { Clock = func() time.Time { return time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC) } }

func readyRegister(t *testing.T) (*Register, *Claim) {
	t.Helper()
	r := New()
	for _, row := range r.Rates {
		if _, err := r.ConfirmRate(row.ID, "Records officer", row.From, row.Amount, today); err != nil {
			t.Fatal(err)
		}
	}
	c, err := r.NewClaim(nsd())
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

func record(t *testing.T, r *Register, id, kind, on string, extra ...string) {
	t.Helper()
	e := NewEvent{Kind: kind, On: on, Reason: "as the notice states"}
	if len(extra) > 0 {
		e.Amount = extra[0]
	}
	if _, err := r.Record(id, e, today); err != nil {
		t.Fatalf("%s on %s: %v", kind, on, err)
	}
}

func TestSeedRowsAreSourcedAndStartUnconfirmed(t *testing.T) {
	rows := SeedRates("x")
	want := map[string]Centavos{"NSD01": 2900000, "59513": 5800000, "59514": 5800000, "59620": 6200000, "58100": 3150000, "58120": 3650000, "59812": 2400000, "59814": 2145000}
	if len(rows) != len(want) {
		t.Fatalf("%d seed rows", len(rows))
	}
	for _, r := range rows {
		if want[r.Code] != r.Amount || r.IsConfirmed() || r.Circular != "PhilHealth Circular No. 2026-0005" || r.SourceURL == "" || r.Class != "rationalized" || r.SecondCaseRate != "no" {
			t.Errorf("seed row %+v", r)
		}
	}
}

func TestConfirmingARateMeansRetypingItsAmount(t *testing.T) {
	r := New()
	if _, err := r.ConfirmRate("R002", "me", MustDate("2026-05-01"), 580000, today); err == nil {
		t.Fatal("PHP 5,800 confirmed a PHP 58,000 row")
	}
	row, err := r.ConfirmRate("R002", "me", MustDate("2026-05-01"), 5800000, today)
	if err != nil || !row.IsConfirmed() || row.From != "2026-05-01" {
		t.Fatalf("%+v %v", row, err)
	}
	if _, err := r.AddRate(RateRow{CodeType: RVS, Code: "12345", Description: "x", Amount: 100, From: today, Class: "standard"}); err == nil {
		t.Fatal("a rate with no circular was added")
	}
}

func TestFilingIsRefusedUntilEveryFigureIsConfirmed(t *testing.T) {
	r := New()
	c, _ := r.NewClaim(nsd())
	_, err := r.Record(c.ID, NewEvent{Kind: EvFiled, On: "2026-10-10"}, today)
	if err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("an unconfirmed claim was filed: %v", err)
	}
	if len(c.Events) != 0 {
		t.Fatal("a refused filing left an entry")
	}
}

func TestTheFullTrailFromFiledToPaid(t *testing.T) {
	r, c := readyRegister(t)
	record(t, r, c.ID, EvFiled, "2026-10-10")
	if _, err := r.UpdateClaim(c.ID, nsd(), today); err == nil {
		t.Fatal("a filed claim was edited")
	}
	record(t, r, c.ID, EvReturned, "2026-11-02")
	s, _ := r.Status(c, today)
	if s.State != "returned" || s.RefileDue != "2027-01-01" || *s.RefileLeft != 3 || !s.Editable {
		t.Fatalf("60 days from receipt of the notice on 2 Nov: %+v", s)
	}
	if _, err := r.UpdateClaim(c.ID, nsd(), today); err != nil {
		t.Fatalf("a returned claim could not be corrected: %v", err)
	}
	record(t, r, c.ID, EvRefiled, "2026-11-20")
	if c.Events[2].Snapshot == nil || c.Events[2].Late {
		t.Fatal("the re-filing has no frozen copy, or is marked late")
	}
	if _, err := r.Record(c.ID, NewEvent{Kind: EvPaid, On: "2026-12-20", Amount: "28,00"}, today); err == nil {
		t.Fatal("a payment typed 28,00 was accepted")
	}
	record(t, r, c.ID, EvPaid, "2026-12-20", "27,500.00")
	s, _ = r.Status(c, today)
	if s.State != "paid" || s.Shortfall != 150000 || !strings.Contains(s.Message, "LESS") {
		t.Fatalf("a short payment did not read as short: %+v", s)
	}
}

func TestRefilingClockLapses(t *testing.T) {
	r, c := readyRegister(t)
	record(t, r, c.ID, EvFiled, "2026-10-10")
	record(t, r, c.ID, EvReturned, "2026-10-20")
	s, _ := r.Status(c, today)
	if !s.RefileLapsed || !strings.Contains(s.Message, "LAPSED") || s.RefileDue != "2026-12-19" {
		t.Fatalf("a notice from 20 Oct still reads open on 29 Dec: %+v", s)
	}
	record(t, r, c.ID, EvRefiled, "2026-12-28")
	if !c.Events[2].Late {
		t.Fatal("a re-filing after the 60 days is not marked late")
	}
}

func TestEventsCannotBeFutureDatedOrOutOfSequence(t *testing.T) {
	r, c := readyRegister(t)
	if _, err := r.Record(c.ID, NewEvent{Kind: EvFiled, On: "2026-12-30"}, today); err == nil {
		t.Fatal("a filing dated tomorrow was accepted")
	}
	if _, err := r.Record(c.ID, NewEvent{Kind: EvFiled, On: "2026-10-02"}, today); err == nil {
		t.Fatal("a filing before discharge was accepted")
	}
	if _, err := r.Record(c.ID, NewEvent{Kind: EvPaid, On: "2026-10-20", Amount: "100"}, today); err == nil {
		t.Fatal("a draft was paid")
	}
	record(t, r, c.ID, EvFiled, "2026-10-10")
	if _, err := r.Record(c.ID, NewEvent{Kind: EvFiled, On: "2026-10-11"}, today); err == nil {
		t.Fatal("a claim was filed twice")
	}
	if err := r.DiscardDraft(c.ID); err == nil {
		t.Fatal("a filed claim was deleted")
	}
}

// A correction recorded late must give the same answer as the right entry recorded in time.
func TestLateCorrectionGivesTheSameStatusAsRecordingItRight(t *testing.T) {
	right, c1 := readyRegister(t)
	record(t, right, c1.ID, EvFiled, "2026-10-10")
	record(t, right, c1.ID, EvReturned, "2026-11-02")

	wrong, c2 := readyRegister(t)
	record(t, wrong, c2.ID, EvFiled, "2026-10-10")
	record(t, wrong, c2.ID, EvReturned, "2026-10-12") // the notice date typed wrong
	if _, err := wrong.Record(c2.ID, NewEvent{Kind: EvCorrection, Voids: 2, On: "2026-12-29", Reason: "notice was received 2 Nov"}, today); err != nil {
		t.Fatal(err)
	}
	record(t, wrong, c2.ID, EvReturned, "2026-11-02")

	s1, _ := right.Status(c1, today)
	s2, _ := wrong.Status(c2, today)
	if s1.State != s2.State || s1.RefileDue != s2.RefileDue || *s1.RefileLeft != *s2.RefileLeft || s1.Returns != s2.Returns {
		t.Fatalf("in time %+v\nlate     %+v", s1, s2)
	}
	if len(c2.Events) != 4 {
		t.Fatal("the voided entry was removed instead of kept")
	}
	if _, err := wrong.Record(c2.ID, NewEvent{Kind: EvCorrection, Voids: 3, On: "2026-12-29", Reason: "x"}, today); err == nil {
		t.Fatal("a correction was voided")
	}
	if _, err := wrong.Record(c2.ID, NewEvent{Kind: EvCorrection, Voids: 1, On: "2026-12-29", Reason: "x"}, today); err == nil {
		t.Fatal("the filing was voided under a later return, leaving a trail that makes no sense")
	}
}

func TestReplayDoesNotDependOnRecordingOrder(t *testing.T) {
	snap := &Snapshot{Assessment: Assessment{Total: 2900000}}
	a := []Event{
		{Seq: 1, Kind: EvFiled, On: "2026-10-10", Snapshot: snap},
		{Seq: 2, Kind: EvReturned, On: "2026-11-02", Reason: "x"},
		{Seq: 3, Kind: EvRefiled, On: "2026-11-20", Snapshot: snap},
		{Seq: 4, Kind: EvPaid, On: "2026-12-01", Amount: 2900000},
	}
	b := []Event{a[3], a[1], a[0], a[2]}
	b[0].Seq, b[1].Seq, b[2].Seq, b[3].Seq = 1, 2, 3, 4
	s1, err1 := Replay(a, DefaultParams(), today)
	s2, err2 := Replay(b, DefaultParams(), today)
	if err1 != nil || err2 != nil || s1 != s2 {
		t.Fatalf("%+v %v\n%+v %v", s1, err1, s2, err2)
	}
}

func TestAFiledClaimKeepsItsFigureWhenTheRateIsWithdrawn(t *testing.T) {
	r, filed := readyRegister(t)
	record(t, r, filed.ID, EvFiled, "2026-10-10")
	draft, _ := r.NewClaim(nsd())
	_, affected, err := r.WithdrawRate("R001", "replaced by a later circular", today)
	if err != nil || len(affected) != 1 || affected[0] != draft.ID {
		t.Fatalf("withdrawing NSD01 named %v (%v); the open draft %s relies on it", affected, err, draft.ID)
	}
	s, _ := r.Status(filed, today)
	if s.Expected != 2900000 || filed.Events[0].Snapshot.Rows[0].ID != "R001" {
		t.Fatalf("the filed claim's figure changed to %s", s.Expected)
	}
	if a := r.Assess(draft, today); a.Lines[0].HasAmount {
		t.Fatal("the draft still prices a withdrawn row")
	}
}

func TestRegisterRoundTripsThroughJSON(t *testing.T) {
	r, c := readyRegister(t)
	record(t, r, c.ID, EvFiled, "2026-10-10")
	raw, _ := json.Marshal(r)
	back := &Register{}
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()
	again, _ := json.Marshal(back)
	if string(raw) != string(again) {
		t.Fatal("the register does not survive a save and reload unchanged")
	}
	cc, _ := back.Find(c.ID)
	if s, _ := back.Status(cc, today); s.State != "filed" || s.Expected != 2900000 {
		t.Fatalf("after reload: %+v", s)
	}
}

func TestExportSaysWhatItIsAndHidesTheIdentityFromTheName(t *testing.T) {
	r, c := readyRegister(t)
	p, err := r.Export(c, today)
	if err != nil || p.Format != ExportFormat || !strings.Contains(p.Notice, "NOT an eClaims submission") {
		t.Fatalf("%+v %v", p.Format, err)
	}
	if name := ExportName(c, today); name != "claim-C0001-2026-12-29.json" || strings.Contains(name, "Santos") {
		t.Fatalf("export name %q", name)
	}
}

func TestNormaliseRefusesMalformedButKeepsIncomplete(t *testing.T) {
	d := ClaimData{Diagnoses: []string{"O80.0", "o800"}}
	if err := d.Normalise(); err == nil || !strings.Contains(err.Error(), `"o800"`) {
		t.Fatalf("a code typed twice was not refused naming both: %v", err)
	}
	d = ClaimData{PatientPIN: "01-23456789O-1"}
	if err := d.Normalise(); err == nil {
		t.Fatal("a PIN with a letter O was accepted")
	}
	d = ClaimData{PatientPIN: "01-234567890-1", SPRPaid: ptr(10), SPRRetroLate: ptr(11)}
	if err := d.Normalise(); err == nil {
		t.Fatal("more late retroactive months than months paid was accepted")
	}
	d = ClaimData{PatientPIN: " 01 234567890 1 "}
	if err := d.Normalise(); err != nil || d.PatientPIN != "012345678901" || FormatPIN(d.PatientPIN) != "01-234567890-1" {
		t.Fatalf("%q %v", d.PatientPIN, err)
	}
}

// Reviewer: a claim filed on time, opened weeks later, read "N days late" and,
// once its rate row was withdrawn, "No amount" with a blocking finding — on a paid claim.
func TestALockedClaimShowsWhatWasFiledNotTodaysRecheck(t *testing.T) {
	r, c := readyRegister(t) // discharged 3 Oct, so the 60 days ended 2 Dec
	record(t, r, c.ID, EvFiled, "2026-10-10")
	record(t, r, c.ID, EvPaid, "2026-11-15", "29,000")
	if _, _, err := r.WithdrawRate("R001", "replaced", today); err != nil {
		t.Fatal(err)
	}
	a := r.Shown(c, today)
	if a.FilingOn != "2026-10-10" || a.Total != 2900000 || !a.TotalKnown || *a.FilingDaysLeft < 0 || has(a, "filing-window", "") != nil || has(a, "rate-in-data", "") != nil {
		t.Fatalf("a paid claim shows a re-check as of today: filed %s total %s left %v findings %+v", a.FilingOn, a.Total, *a.FilingDaysLeft, a.Findings)
	}
	if p, _ := r.Export(c, today); p.Assessment.Total != 2900000 || p.Assessment.FilingOn != "2026-10-10" {
		t.Fatalf("the export carries today's re-check, not the filing: %+v", p.Assessment.FilingOn)
	}
	if _, err := r.Record(c.ID, NewEvent{Kind: EvCorrection, Voids: 2, On: "2026-12-29", Reason: "voucher was for another claim"}, today); err != nil {
		t.Fatal(err) // void the payment: still filed, still frozen
	}
	if a := r.Shown(c, today); a.FilingOn != "2026-10-10" {
		t.Fatal("a filed claim shows today's re-check")
	}
	draft, _ := r.NewClaim(nsd())
	if a := r.Shown(draft, today); a.FilingOn != today || a.TotalKnown {
		t.Fatal("a draft must be checked as of today, against the current table")
	}
}

// Reviewer: a data file whose filing entry had lost its frozen copy made every page panic.
func TestAFilingWithoutItsFrozenCopyIsReportedNotAPanic(t *testing.T) {
	for _, kind := range []string{EvFiled, EvRefiled} {
		events := []Event{{Seq: 1, Kind: EvFiled, On: "2026-10-10", Snapshot: &Snapshot{}}, {Seq: 2, Kind: EvReturned, On: "2026-10-20", Reason: "x"}, {Seq: 3, Kind: EvRefiled, On: "2026-10-25", Snapshot: &Snapshot{}}}
		for i := range events {
			if events[i].Kind == kind {
				events[i].Snapshot = nil
			}
		}
		if _, err := Replay(events, DefaultParams(), today); err == nil || !strings.Contains(err.Error(), "damaged") {
			t.Errorf("%s without its frozen copy: %v", kind, err)
		}
	}
}

func TestALateRefilingIsRecordedSoItsRuleDoesNotClaimToBlock(t *testing.T) {
	if requirement("refile-window").Severity == "block" {
		t.Fatal("the rules table says a late re-filing blocks, but Record accepts it and marks it LATE (TestRefilingClockLapses)")
	}
}
