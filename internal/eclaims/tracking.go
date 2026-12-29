package eclaims

import (
	"fmt"
	"sort"
	"strings"
)

// Event kinds in a claim's trail.
const (
	EvFiled      = "filed"
	EvReturned   = "returned" // a return-to-hospital (RTH) notice was received
	EvRefiled    = "refiled"
	EvPaid       = "paid"
	EvDenied     = "denied"
	EvCorrection = "correction" // voids an earlier entry, which stays visible
)

// Snapshot freezes what was filed: the worksheet, the computation and the
// rule figures it was computed under. A rate withdrawn or a parameter changed
// later cannot change what this claim says it was filed for.
type Snapshot struct {
	Data       ClaimData  `json:"data"`
	Assessment Assessment `json:"assessment"`
	Rows       []RateRow  `json:"rows"`
}

// Event is one entry in a claim's trail. Entries are only ever appended.
// On is the day the event happened, as the operator states it; RecordedAt is
// this tool's clock when the entry was made, and no caller can set it.
type Event struct {
	Seq        int       `json:"seq"`
	Kind       string    `json:"kind"`
	On         Date      `json:"on"`
	RecordedAt string    `json:"recordedAt"`
	Ref        string    `json:"ref,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Amount     Centavos  `json:"amount,omitempty"`
	Voids      int       `json:"voids,omitempty"`
	Late       bool      `json:"late,omitempty"`
	Snapshot   *Snapshot `json:"snapshot,omitempty"`
}

// Status is a claim's state, derived by replaying its trail. It is never
// stored: nothing can make it disagree with the entries behind it.
type Status struct {
	State        string   `json:"state"` // draft, filed, returned, refiled, paid, denied
	Since        Date     `json:"since,omitempty"`
	FiledOn      Date     `json:"filedOn,omitempty"`
	ReturnedOn   Date     `json:"returnedOn,omitempty"`
	ReturnReason string   `json:"returnReason,omitempty"`
	RefileDue    Date     `json:"refileDue,omitempty"`
	RefileLeft   *int     `json:"refileLeft,omitempty"`
	RefileLapsed bool     `json:"refileLapsed,omitempty"`
	Expected     Centavos `json:"expected"`
	Paid         Centavos `json:"paid"`
	Shortfall    Centavos `json:"shortfall"`
	Returns      int      `json:"returns"`
	Message      string   `json:"message"`
	Editable     bool     `json:"editable"`
}

// active returns the entries no correction has voided, in the order they
// happened: by the stated day, and by recording order within a day. A late
// entry for an earlier day therefore lands where it belongs.
func active(events []Event) []Event {
	voided := map[int]bool{}
	for _, e := range events {
		if e.Kind == EvCorrection {
			voided[e.Voids] = true
		}
	}
	out := []Event{}
	for _, e := range events {
		if e.Kind != EvCorrection && !voided[e.Seq] {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].On != out[j].On {
			return out[i].On < out[j].On
		}
		return out[i].Seq < out[j].Seq
	})
	return out
}

// Replay derives the status from a trail, or says why the trail does not
// make sense. today drives the re-filing clock.
func Replay(events []Event, p Params, today Date) (Status, error) {
	s := Status{State: "draft", Editable: true}
	for _, e := range active(events) {
		bad := func() error {
			return fmt.Errorf("entry %d (%s on %s) cannot follow a claim that is %s", e.Seq, e.Kind, e.On, s.State)
		}
		switch e.Kind {
		case EvFiled:
			if s.State != "draft" {
				return s, bad()
			}
			if e.Snapshot == nil {
				return s, lostSnapshot(e)
			}
			s.FiledOn = e.On
			s.Expected = e.Snapshot.Assessment.Total
		case EvReturned:
			if s.State != "filed" && s.State != "refiled" {
				return s, bad()
			}
			s.ReturnedOn, s.ReturnReason = e.On, e.Reason
			s.Returns++
		case EvRefiled:
			if s.State != "returned" {
				return s, bad()
			}
			if e.Snapshot == nil {
				return s, lostSnapshot(e)
			}
			s.Expected = e.Snapshot.Assessment.Total
		case EvPaid:
			if s.State != "filed" && s.State != "refiled" {
				return s, bad()
			}
			s.Paid = e.Amount
		case EvDenied:
			if s.State == "draft" || s.State == "paid" || s.State == "denied" {
				return s, bad()
			}
		default:
			return s, fmt.Errorf("entry %d has an unknown kind %q", e.Seq, e.Kind)
		}
		s.State, s.Since = e.Kind, e.On
	}
	s.Editable = s.State == "draft" || s.State == "returned"
	switch s.State {
	case "draft":
		s.Message = "not filed yet"
	case "filed", "refiled":
		s.Message = fmt.Sprintf("%s on %s; waiting for PhilHealth", s.State, s.Since)
	case "returned":
		s.RefileDue = s.ReturnedOn.AddDays(p.RefileDays)
		left := today.DaysUntil(s.RefileDue)
		s.RefileLeft = &left
		if left < 0 {
			s.RefileLapsed = true
			s.Message = fmt.Sprintf("RETURNED, AND THE RE-FILING PERIOD HAS LAPSED: the notice was received on %s and the %d days ran out on %s. PhilHealth denies a claim not re-filed in time (Advisory 2026-0063).", s.ReturnedOn, p.RefileDays, s.RefileDue)
		} else {
			s.Message = fmt.Sprintf("returned to the hospital (notice received %s): correct and re-file by %s — %d days left", s.ReturnedOn, s.RefileDue, left)
		}
	case "paid":
		s.Shortfall = s.Expected - s.Paid
		switch {
		case s.Shortfall > 0:
			s.Message = fmt.Sprintf("paid PHP %s on %s — PHP %s LESS than the PHP %s this tool computed when it was filed", s.Paid, s.Since, s.Shortfall, s.Expected)
		case s.Shortfall < 0:
			s.Message = fmt.Sprintf("paid PHP %s on %s — PHP %s more than the PHP %s this tool computed", s.Paid, s.Since, -s.Shortfall, s.Expected)
		default:
			s.Message = fmt.Sprintf("paid PHP %s on %s, the amount computed when it was filed", s.Paid, s.Since)
		}
	case "denied":
		s.Message = "denied on " + string(s.Since)
	}
	return s, nil
}

// lostSnapshot reports a filing whose frozen copy is missing: only a damaged
// or hand-edited data file can hold one, since Record always stores it.
func lostSnapshot(e Event) error {
	return fmt.Errorf("entry %d (%s on %s) has lost its frozen copy of what was filed: the data file is damaged — put your backup copy in its place", e.Seq, e.Kind, e.On)
}

// NewEvent is what the operator asks to record. The register fills in Seq,
// RecordedAt and, for a filing, the Snapshot.
type NewEvent struct {
	Kind   string `json:"kind"`
	On     string `json:"on"`
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
	Amount string `json:"amount"` // pesos as typed, read with ParsePesos
	Voids  int    `json:"voids"`
}

// checkEvent validates an entry on its own; Replay then checks it in sequence.
func checkEvent(e *Event, today Date, discharged Date) error {
	e.Ref, e.Reason = strings.TrimSpace(e.Ref), strings.TrimSpace(e.Reason)
	if e.On.Zero() {
		return fmt.Errorf("give the day this happened")
	}
	if e.On.After(today) {
		return fmt.Errorf("%s is in the future: record an event on or after the day it happens", e.On)
	}
	switch e.Kind {
	case EvFiled, EvRefiled:
		if !discharged.Zero() && e.On.Before(discharged) {
			return fmt.Errorf("a claim cannot be filed on %s, before the discharge on %s", e.On, discharged)
		}
	case EvReturned:
		if e.Reason == "" {
			return fmt.Errorf("write the return reason as the notice states it")
		}
	case EvPaid:
		if e.Amount <= 0 {
			return fmt.Errorf("enter the amount PhilHealth paid; a claim paid nothing is denied, not paid")
		}
	case EvDenied:
		if e.Reason == "" {
			return fmt.Errorf("write the denial reason as the notice states it")
		}
	case EvCorrection:
		if e.Reason == "" {
			return fmt.Errorf("say why the entry is being voided")
		}
	default:
		return fmt.Errorf("%q is not an event this tool records", e.Kind)
	}
	return nil
}
