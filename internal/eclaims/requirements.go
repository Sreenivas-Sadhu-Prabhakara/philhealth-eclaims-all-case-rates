package eclaims

// Requirement is one thing a claim is checked for. Source names the issuance
// it comes from; an empty Source means this tool could not source it and the
// requirement is this tool's own working assumption — the interface says so
// on every finding it produces. This is the one list of requirements; the
// checks in assess.go refer to it by ID.
type Requirement struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Severity string `json:"severity"` // "block" stops filing; "warn" does not
	Source   string `json:"source"`
	URL      string `json:"url,omitempty"`
}

const (
	srcPC0005 = "https://www.philhealth.gov.ph/circulars/2026/PC2026-0005.pdf"
	srcPC0023 = "https://www.philhealth.gov.ph/circulars/2026/PC2026_0023.pdf"
	srcPA0027 = "https://www.philhealth.gov.ph/advisories/2026/PA2026-0027.pdf"
	srcPA0036 = "https://www.philhealth.gov.ph/advisories/2026/PA2026-0036.pdf"
	srcPA0063 = "https://www.philhealth.gov.ph/advisories/2026/PA2026-0063.pdf"
)

// Requirements is every check this tool makes, in the order findings are shown.
var Requirements = []Requirement{
	// --- the case rate itself
	{"rate-in-data", "Each case rate claimed has exactly one confirmed row in this tool's rate table for the code, the facility level and the admission date", "block", "", ""},
	{"rate-confirmed", "Every rate figure used has been confirmed by you against the circular", "block", "", ""},
	{"code-on-claim", "A case rate is claimed for a diagnosis or procedure that is on this claim", "block", "", ""},
	{"second-allowed", "Maternal and gynecologic rates (other than ANCEH) are not claimed as a second case rate", "block", "PhilHealth Circular No. 2026-0005, V.Q.4", srcPC0005},
	{"second-share", "The second case rate's share (50% or full) is known for that row", "block", "PhilHealth Circular No. 2026-0023, V.A.2.a (second case rates are paid at 50% or in full under existing rules)", srcPC0023},
	{"cs-indication", "A cesarean claim carries the ICD-10 code of its indication", "block", "PhilHealth Circular No. 2026-0005, V.Q.14", srcPC0005},
	{"indication-list", "The diagnosis is one of the indications you listed for that procedure", "block", "", ""},
	{"hama-soa", "HAMA or absconded: the SOA total is entered, since PhilHealth pays that amount, not more than the rate", "block", "PhilHealth Circular No. 2026-0005, V.R.5", srcPC0005},
	// --- the documents
	{"esoa-xml", "The electronic Statement of Account is ready in XML (a PDF is returned)", "block", "PhilHealth Advisories No. 2026-0022 and 2026-0027 (eClaims 3.0 only, from 1 July 2026)", srcPA0027},
	{"cf5", "Claim Form 5 is ready (inpatient discharges from 1 August 2026)", "block", "PhilHealth Advisory No. 2026-0036; Circular No. 2026-0012", srcPA0036},
	{"cf4-detail", "A detailed CF4 is ready: clinical history, physical examination, course in the ward, and the labor and delivery or operative record", "block", "PhilHealth Circular No. 2026-0005, V.Q.12 and V.Q.13", srcPC0005},
	{"cf2", "Claim Form 2 is ready", "block", "", ""},
	{"cf4", "Claim Form 4 is ready for an inpatient claim", "warn", "", ""},
	{"cf1", "Claim Form 1 is ready (member data)", "warn", "", ""},
	{"csf", "The Claim Signature Form is ready", "warn", "", ""},
	{"soof", "With the TAPAT top-up: the Summary of Other Funding Sources Form (PDF for now) supports the eSOA", "block", "PhilHealth Circular No. 2026-0023, V.F.3.b and V.F.7.c–d", srcPC0023},
	// --- the member and eligibility
	{"pin", "The patient's PhilHealth Identification Number has 12 digits", "block", "", ""},
	{"names", "The patient's last and first name are recorded", "block", "", ""},
	{"birth-sex", "The patient's birth date and sex are recorded", "block", "", ""},
	{"dependent", "A dependent's claim names the member and the member's PIN", "block", "", ""},
	{"pbef", "Eligibility was checked through the PhilHealth Benefit Eligibility Form, and its result recorded", "warn", "PhilHealth Circular No. 2026-0023, V.B.7 (for the TAPAT top-up); for the claim in general, not sourced", srcPC0023},
	{"pbef-negative", "The PBEF did not report the patient ineligible", "block", "", ""},
	{"tapat", "The TAPAT top-up could be worked out for an admission inside its window: member category, contribution counts for this admission date, and the package class of the first case rate", "warn", "PhilHealth Circular No. 2026-0023", srcPC0023},
	// --- the confinement
	{"facility", "The facility level and PhilHealth accreditation number are recorded", "block", "", ""},
	{"physician", "The attending physician's PhilHealth accreditation number is recorded", "warn", "", ""},
	{"dates", "Admission and discharge are recorded, discharge is not before admission, and neither is in the future", "block", "", ""},
	{"diagnosis", "At least one final diagnosis is coded in ICD-10", "block", "PhilHealth Circular No. 2026-0005, V.Q.1 (correct ICD-10 coding of the primary diagnosis)", srcPC0005},
	{"filing-window", "The claim is filed within 60 calendar days (counted by this tool from the day of discharge)", "warn", "PhilHealth Circular No. 2026-0005, V.Q.8; late-filing rules apply after it (V.Q.9)", srcPC0005},
	// A warning, not a block: a re-filing that happened late is still recorded, marked LATE, so the trail stays true.
	{"refile-window", "A returned claim is re-filed within 60 days of receiving the return notice, or it is denied", "warn", "PhilHealth Advisory No. 2026-0063 (Circular No. 35 s. 2013)", srcPA0063},
}

// requirement looks one up; a missing ID is a programming error.
func requirement(id string) Requirement {
	for _, r := range Requirements {
		if r.ID == id {
			return r
		}
	}
	panic("no requirement " + id)
}
