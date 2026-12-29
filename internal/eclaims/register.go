package eclaims

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Register is everything in the data file: the facility's defaults, the rate
// table, the rule figures and the claims.
type Register struct {
	Version  int       `json:"version"`
	Facility Facility  `json:"facility"`
	Params   Params    `json:"params"`
	Rates    []RateRow `json:"rates"`
	Claims   []Claim   `json:"claims"`
	NextRate int       `json:"nextRate"`
	NextID   int       `json:"nextClaim"`
}

// Facility holds defaults copied into each new claim.
type Facility struct {
	Name          string `json:"name"`
	Level         string `json:"level"`
	Accreditation string `json:"accreditation"`
}

// Claim is one confinement: the worksheet plus its append-only trail.
type Claim struct {
	ID        string    `json:"id"`
	CreatedAt string    `json:"createdAt"`
	Data      ClaimData `json:"data"`
	Events    []Event   `json:"events"`
}

// Clock is the time source; tests replace it.
var Clock = time.Now

func stamp() string { return Clock().Format(time.RFC3339) }

// New starts an empty register with the seed rate rows, all unconfirmed.
func New() *Register {
	r := &Register{Version: 1, Params: DefaultParams(), Claims: []Claim{}}
	r.Rates = SeedRates(stamp())
	r.NextRate = len(r.Rates) + 1
	r.NextID = 1
	return r
}

// Normalise repairs what an older or hand-edited file may lack.
func (r *Register) Normalise() {
	if r.Claims == nil {
		r.Claims = []Claim{}
	}
	if r.Rates == nil {
		r.Rates = []RateRow{}
	}
	for i := range r.Claims {
		if r.Claims[i].Events == nil {
			r.Claims[i].Events = []Event{}
		}
	}
	if r.NextRate <= len(r.Rates) {
		r.NextRate = len(r.Rates) + 1
	}
	if r.NextID <= len(r.Claims) {
		r.NextID = len(r.Claims) + 1
	}
}

// Find returns a claim by ID.
func (r *Register) Find(id string) (*Claim, error) {
	for i := range r.Claims {
		if r.Claims[i].ID == id {
			return &r.Claims[i], nil
		}
	}
	return nil, fmt.Errorf("there is no claim %s", id)
}

// Status replays one claim's trail.
func (r *Register) Status(c *Claim, today Date) (Status, error) {
	return Replay(c.Events, r.Params, today)
}

// Assess checks a claim as it stands today.
func (r *Register) Assess(c *Claim, today Date) Assessment {
	return Assess(c.Data, r.Rates, r.Params, today, today)
}

// Shown is the check a claim displays and exports. A locked claim (filed,
// re-filed, paid or denied) shows the computation frozen at its last filing:
// re-checking it today would call an on-time filing late, or drop an amount
// whose rate row was withdrawn after it was filed.
func (r *Register) Shown(c *Claim, today Date) Assessment {
	if s, err := r.Status(c, today); err == nil && !s.Editable {
		var last *Snapshot
		for _, e := range active(c.Events) {
			if e.Snapshot != nil {
				last = e.Snapshot
			}
		}
		if last != nil {
			return last.Assessment
		}
	}
	return r.Assess(c, today)
}

// NewClaim starts a draft from the facility defaults.
func (r *Register) NewClaim(d ClaimData) (*Claim, error) {
	if d.Level == "" {
		d.Level = r.Facility.Level
	}
	if d.Accreditation == "" {
		d.Accreditation = r.Facility.Accreditation
	}
	if err := d.Normalise(); err != nil {
		return nil, err
	}
	c := Claim{ID: fmt.Sprintf("C%04d", r.NextID), CreatedAt: stamp(), Data: d, Events: []Event{}}
	r.NextID++
	r.Claims = append(r.Claims, c)
	return &r.Claims[len(r.Claims)-1], nil
}

// UpdateClaim replaces a worksheet. Only a draft or a returned claim may change:
// what was filed is in the trail and stays as it was.
func (r *Register) UpdateClaim(id string, d ClaimData, today Date) (*Claim, error) {
	c, err := r.Find(id)
	if err != nil {
		return nil, err
	}
	s, err := r.Status(c, today)
	if err != nil {
		return nil, err
	}
	if !s.Editable {
		return nil, fmt.Errorf("claim %s is %s and locked: only a draft or a returned claim can be corrected", id, s.State)
	}
	if err := d.Normalise(); err != nil {
		return nil, err
	}
	c.Data = d
	return c, nil
}

// DiscardDraft removes a claim that was never filed. Anything with an entry
// in its trail cannot be removed.
func (r *Register) DiscardDraft(id string) error {
	for i, c := range r.Claims {
		if c.ID == id {
			if len(c.Events) > 0 {
				return fmt.Errorf("claim %s has a trail of %d entries and cannot be removed; record a correction instead", id, len(c.Events))
			}
			r.Claims = slices.Delete(r.Claims, i, i+1)
			return nil
		}
	}
	return fmt.Errorf("there is no claim %s", id)
}

// Record appends an entry to a claim's trail, after checking it on its own
// and in sequence. A filing is refused unless the claim passes every blocking
// check with every figure confirmed, and it carries a frozen copy of the claim.
func (r *Register) Record(id string, in NewEvent, today Date) (*Claim, error) {
	c, err := r.Find(id)
	if err != nil {
		return nil, err
	}
	on, err := ParseDate(in.On)
	if err != nil {
		return nil, err
	}
	e := Event{Seq: len(c.Events) + 1, Kind: in.Kind, On: on, RecordedAt: stamp(), Ref: in.Ref, Reason: in.Reason, Voids: in.Voids}
	if in.Kind == EvPaid {
		if e.Amount, err = ParsePesos(in.Amount); err != nil {
			return nil, err
		}
	}
	if err := checkEvent(&e, today, c.Data.Discharged); err != nil {
		return nil, err
	}
	before, err := r.Status(c, today)
	if err != nil {
		return nil, err
	}
	switch e.Kind {
	case EvFiled, EvRefiled:
		a := Assess(c.Data, r.Rates, r.Params, today, e.On)
		if !a.CanFile {
			return nil, fmt.Errorf("claim %s cannot be recorded as filed: %s", id, whyNot(a))
		}
		if e.Kind == EvRefiled && before.State == "returned" {
			e.Late = e.On.After(before.ReturnedOn.AddDays(r.Params.RefileDays))
		}
		e.Snapshot = &Snapshot{Data: c.Data, Assessment: a, Rows: rowsUsed(a, r.Rates)}
	case EvCorrection:
		target := slices.IndexFunc(c.Events, func(x Event) bool { return x.Seq == e.Voids })
		if target < 0 {
			return nil, fmt.Errorf("there is no entry %d to void", e.Voids)
		}
		if c.Events[target].Kind == EvCorrection {
			return nil, fmt.Errorf("entry %d is itself a correction and cannot be voided", e.Voids)
		}
		for _, x := range c.Events {
			if x.Kind == EvCorrection && x.Voids == e.Voids {
				return nil, fmt.Errorf("entry %d is already voided", e.Voids)
			}
		}
	}
	trail := append(slices.Clone(c.Events), e)
	if _, err := Replay(trail, r.Params, today); err != nil {
		return nil, fmt.Errorf("that entry does not fit this claim's trail: %w", err)
	}
	c.Events = trail
	return c, nil
}

func whyNot(a Assessment) string {
	var parts []string
	if a.Draft {
		parts = append(parts, "a rate figure is not confirmed")
	}
	if !a.TotalKnown {
		parts = append(parts, "the case rate has no amount")
	}
	if a.Blocking > 0 {
		parts = append(parts, fmt.Sprintf("%d blocking finding(s) are open", a.Blocking))
	}
	return strings.Join(parts, "; ")
}

func rowsUsed(a Assessment, rates []RateRow) []RateRow {
	out := []RateRow{}
	for _, l := range a.Lines {
		for _, row := range rates {
			if row.ID == l.RowID && !slices.ContainsFunc(out, func(x RateRow) bool { return x.ID == row.ID }) {
				out = append(out, row)
			}
		}
	}
	return out
}

// AddRate adds a row the operator typed from a circular. It starts unconfirmed.
func (r *Register) AddRate(row RateRow) (RateRow, error) {
	row.ID, row.AddedAt, row.Seeded, row.Confirmed, row.Withdrawn = fmt.Sprintf("R%03d", r.NextRate), stamp(), false, nil, nil
	if err := row.Validate(); err != nil {
		return row, err
	}
	r.NextRate++
	r.Rates = append(r.Rates, row)
	return row, nil
}

func (r *Register) rate(id string) (*RateRow, error) {
	for i := range r.Rates {
		if r.Rates[i].ID == id {
			return &r.Rates[i], nil
		}
	}
	return nil, fmt.Errorf("there is no rate row %s", id)
}

// ConfirmRate records that the operator checked a row's amount and start date.
// The amount is re-typed, not ticked: confirming means having read the figure.
func (r *Register) ConfirmRate(id, by string, from Date, amount Centavos, today Date) (RateRow, error) {
	row, err := r.rate(id)
	if err != nil {
		return RateRow{}, err
	}
	if !row.Active() {
		return *row, fmt.Errorf("row %s is withdrawn", id)
	}
	by = strings.TrimSpace(by)
	if by == "" {
		return *row, fmt.Errorf("say who checked the figure")
	}
	if amount != row.Amount {
		return *row, fmt.Errorf("you typed PHP %s but row %s holds PHP %s: if the circular says %s, withdraw this row and add a new one", amount, id, row.Amount, amount)
	}
	if from.Zero() {
		return *row, fmt.Errorf("give the first admission date the rate applies to, as you checked it")
	}
	if !row.To.Zero() && row.To.Before(from) {
		return *row, fmt.Errorf("the start date %s is after the row's end %s", from, row.To)
	}
	row.From = from
	row.Confirmed = &Confirmation{On: today, By: by, From: from, Amount: amount}
	return *row, nil
}

// WithdrawRate takes a row out of use and names the open claims that relied
// on it, so no total silently changes. Filed claims keep their frozen copy.
func (r *Register) WithdrawRate(id, reason string, today Date) (RateRow, []string, error) {
	row, err := r.rate(id)
	if err != nil {
		return RateRow{}, nil, err
	}
	if !row.Active() {
		return *row, nil, fmt.Errorf("row %s is already withdrawn", id)
	}
	if strings.TrimSpace(reason) == "" {
		return *row, nil, fmt.Errorf("say why the row is withdrawn")
	}
	var affected []string
	for i := range r.Claims {
		c := &r.Claims[i]
		if s, err := r.Status(c, today); err != nil || !s.Editable {
			continue
		}
		for _, l := range r.Assess(c, today).Lines {
			if l.RowID == id && !slices.Contains(affected, c.ID) {
				affected = append(affected, c.ID)
			}
		}
	}
	row.Withdrawn = &Withdrawal{At: stamp(), Reason: strings.TrimSpace(reason)}
	return *row, affected, nil
}

// SetIndications replaces the ICD-10 indication list of a row. It is the one
// field that may change on a row, because it is the operator's own pairing
// rule and not a figure from the circular; the change is stamped in the note.
func (r *Register) SetIndications(id string, list []string) (RateRow, error) {
	row, err := r.rate(id)
	if err != nil {
		return RateRow{}, err
	}
	next := *row
	next.Indications = list
	if err := next.Validate(); err != nil {
		return *row, err
	}
	row.Indications = next.Indications
	return *row, nil
}
