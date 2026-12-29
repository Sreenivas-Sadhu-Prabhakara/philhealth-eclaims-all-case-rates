package eclaims

import "fmt"

// Params are the dated rule figures the checks use. Every default is from a
// PhilHealth issuance read for this tool (README, "The named rules"); the
// operator can change them when PhilHealth does, and the change applies to
// claims assessed from then on. A filed claim keeps the figures it was filed
// under, inside its own record.
type Params struct {
	FilingDays     int   `json:"filingDays"`     // PC 2026-0005 V.Q.8: claims filed within 60 calendar days
	RefileDays     int   `json:"refileDays"`     // PA 2026-0063 restating Circular 35 s. 2013: re-file a returned claim within 60 days of receiving the notice
	ESOAXMLFrom    Date  `json:"esoaXmlFrom"`    // PA 2026-0027: only eClaims 3.0 from 1 July 2026; SOA sent as XML
	CF5From        Date  `json:"cf5From"`        // PA 2026-0036: Claim Form 5 compulsory for inpatient discharges from 1 August 2026
	TapatPercent   int64 `json:"tapatPercent"`   // PC 2026-0023 V.A.2: 20% of the first case rate
	TapatFrom      Date  `json:"tapatFrom"`      // PC 2026-0023 X: takes effect 1 January 2027
	TapatTo        Date  `json:"tapatTo"`        // PC 2026-0023 VII: initial period of one year — this tool reads it as admissions to 31 December 2027
	SPRMonths      int   `json:"sprMonths"`      // PC 2026-0023 IV.H: at least 15 monthly contributions...
	SPRWindow      int   `json:"sprWindow"`      // ...in the 18 months before admission
	RetroMinMonths int   `json:"retroMinMonths"` // ...retroactive payments count only if paid at least 3 months before admission
}

// DefaultParams are the figures as read on 29 December 2026.
func DefaultParams() Params {
	return Params{
		FilingDays:     60,
		RefileDays:     60,
		ESOAXMLFrom:    MustDate("2026-07-01"),
		CF5From:        MustDate("2026-08-01"),
		TapatPercent:   20,
		TapatFrom:      MustDate("2027-01-01"),
		TapatTo:        MustDate("2027-12-31"),
		SPRMonths:      15,
		SPRWindow:      18,
		RetroMinMonths: 3,
	}
}

// Validate refuses figures that cannot be meant, such as a percentage typed as 0.2.
func (p Params) Validate() error {
	for _, d := range []Date{p.ESOAXMLFrom, p.CF5From, p.TapatFrom, p.TapatTo} {
		if n, err := ParseDate(string(d)); err != nil || n != d {
			return fmt.Errorf("%q is not a date: write it as YYYY-MM-DD", d)
		}
	}
	switch {
	case p.FilingDays < 1 || p.FilingDays > 365:
		return fmt.Errorf("filing period %d days is outside 1 to 365", p.FilingDays)
	case p.RefileDays < 1 || p.RefileDays > 365:
		return fmt.Errorf("re-filing period %d days is outside 1 to 365", p.RefileDays)
	case p.TapatPercent < 1 || p.TapatPercent > 100:
		return fmt.Errorf("TAPAT top-up %d%% is outside 1 to 100 (write 20 for twenty per cent)", p.TapatPercent)
	case p.SPRWindow < 1 || p.SPRWindow > 60:
		return fmt.Errorf("contribution window %d months is outside 1 to 60", p.SPRWindow)
	case p.SPRMonths < 1 || p.SPRMonths > p.SPRWindow:
		return fmt.Errorf("%d required months cannot exceed the %d-month window", p.SPRMonths, p.SPRWindow)
	case p.RetroMinMonths < 0 || p.RetroMinMonths > 24:
		return fmt.Errorf("retroactive-payment lead %d months is outside 0 to 24", p.RetroMinMonths)
	case p.ESOAXMLFrom.Zero() || p.CF5From.Zero() || p.TapatFrom.Zero():
		return fmt.Errorf("every start date needs a value")
	case !p.TapatTo.Zero() && p.TapatTo.Before(p.TapatFrom):
		return fmt.Errorf("the TAPAT window ends before it starts")
	}
	return nil
}
