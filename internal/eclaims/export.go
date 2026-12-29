package eclaims

// ExportFormat names this tool's own working file. It is the one place the
// layout of the export is defined.
const ExportFormat = "openmsme-philhealth-acr-working-file-v1"

// ExportNotice travels inside every export, so the file says what it is even
// when it is separated from this tool.
const ExportNotice = "This is the Open MSME claim builder's own working file. It is NOT an eClaims submission, NOT an eClaims 3.0 transmittal, NOT an XML electronic Statement of Account and NOT a PhilHealth form, and PhilHealth does not accept it. File the claim through a PhilHealth-certified eClaims 3.0 provider. Rate figures are those in this tool's rate table; check each against the circular named beside it."

// ExportPackage is the export of one claim.
type ExportPackage struct {
	Format     string     `json:"format"`
	Notice     string     `json:"notice"`
	ExportedAt string     `json:"exportedAt"`
	ClaimID    string     `json:"claimId"`
	Status     Status     `json:"status"`
	Data       ClaimData  `json:"data"`
	Assessment Assessment `json:"assessment"`
	Rows       []RateRow  `json:"rows"`
	Events     []Event    `json:"events"`
}

// Export builds the package for one claim as it stands today.
func (r *Register) Export(c *Claim, today Date) (ExportPackage, error) {
	s, err := r.Status(c, today)
	if err != nil {
		return ExportPackage{}, err
	}
	a := r.Assess(c, today)
	return ExportPackage{Format: ExportFormat, Notice: ExportNotice, ExportedAt: stamp(), ClaimID: c.ID, Status: s, Data: c.Data, Assessment: a, Rows: rowsUsed(a, r.Rates), Events: c.Events}, nil
}

// ExportName is the download file name: the claim reference and the day,
// never the patient's name or number.
func ExportName(c *Claim, today Date) string {
	return "claim-" + c.ID + "-" + string(today) + ".json"
}
