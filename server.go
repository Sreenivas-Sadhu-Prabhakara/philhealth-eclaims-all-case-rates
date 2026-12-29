package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/philhealth-eclaims-all-case-rates/internal/eclaims"
)

const maxBodyBytes = 1 << 20

// Server wires the embedded interface and the JSON API over one Store. It is
// same-origin and makes no outbound request.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/claim", s.handleGetClaim)
	s.mux.HandleFunc("GET /api/export", s.handleExport)
	s.mux.HandleFunc("POST /api/claim", s.handleCreateClaim)
	s.mux.HandleFunc("PUT /api/claim", s.handleUpdateClaim)
	s.mux.HandleFunc("DELETE /api/claim", s.handleDiscard)
	s.mux.HandleFunc("POST /api/event", s.handleEvent)
	s.mux.HandleFunc("POST /api/rate", s.handleAddRate)
	s.mux.HandleFunc("POST /api/rate/confirm", s.handleConfirmRate)
	s.mux.HandleFunc("POST /api/rate/withdraw", s.handleWithdrawRate)
	s.mux.HandleFunc("PUT /api/rate/indications", s.handleIndications)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// Another site open in the same browser cannot send JSON here without
		// a preflight, and a cross-origin Origin header is refused outright.
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send JSON"))
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			writeError(w, http.StatusForbidden, errors.New("requests from another site are refused"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type claimSummary struct {
	ID        string           `json:"id"`
	Patient   string           `json:"patient"`
	Admitted  eclaims.Date     `json:"admitted"`
	Discharge eclaims.Date     `json:"discharged"`
	CaseRate  string           `json:"caseRate"`
	Status    eclaims.Status   `json:"status"`
	Error     string           `json:"error,omitempty"`
	Total     eclaims.Centavos `json:"total"`
	Known     bool             `json:"totalKnown"`
	Draft     bool             `json:"draft"`
	Blocking  int              `json:"blocking"`
	FilingDue eclaims.Date     `json:"filingDue,omitempty"`
	DaysLeft  *int             `json:"filingDaysLeft,omitempty"`
}

type stateResponse struct {
	Today        eclaims.Date          `json:"today"`
	DataFile     string                `json:"dataFile"`
	Facility     eclaims.Facility      `json:"facility"`
	Params       eclaims.Params        `json:"params"`
	Defaults     eclaims.Params        `json:"defaults"`
	Rates        []eclaims.RateRow     `json:"rates"`
	Requirements []eclaims.Requirement `json:"requirements"`
	Claims       []claimSummary        `json:"claims"`
	Levels       []string              `json:"levels"`
	Classes      map[string]string     `json:"classes"`
	Categories   map[string]string     `json:"categories"`
	Docs         []string              `json:"docs"`
	Notice       string                `json:"notice"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := eclaims.Today()
	out := stateResponse{Today: today, DataFile: s.store.Path(), Defaults: eclaims.DefaultParams(),
		Requirements: eclaims.Requirements, Levels: eclaims.FacilityLevels, Classes: eclaims.PackageClasses,
		Categories: eclaims.Categories, Docs: eclaims.DocumentKeys, Notice: eclaims.ExportNotice, Claims: []claimSummary{}}
	s.store.Read(func(reg *eclaims.Register) {
		out.Facility, out.Params = reg.Facility, reg.Params
		out.Rates = append([]eclaims.RateRow{}, reg.Rates...)
		for i := range reg.Claims {
			c := &reg.Claims[i]
			sum := claimSummary{ID: c.ID, Patient: strings.TrimSpace(c.Data.PatientLast + ", " + c.Data.PatientFirst), Admitted: c.Data.Admitted, Discharge: c.Data.Discharged}
			if c.Data.First != nil {
				sum.CaseRate = c.Data.First.Code
			}
			st, err := reg.Status(c, today)
			if err != nil {
				sum.Error = err.Error()
			}
			sum.Status = st
			a := reg.Assess(c, today)
			if !st.Editable && st.Expected != 0 {
				sum.Total, sum.Known = st.Expected, true
			} else {
				sum.Total, sum.Known, sum.Draft, sum.Blocking = a.Total, a.TotalKnown, a.Draft, a.Blocking
			}
			if st.State == "draft" {
				sum.FilingDue, sum.DaysLeft = a.FilingDue, a.FilingDaysLeft
			}
			out.Claims = append(out.Claims, sum)
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type claimView struct {
	Claim      eclaims.Claim      `json:"claim"`
	Assessment eclaims.Assessment `json:"assessment"`
	Status     eclaims.Status     `json:"status"`
	StatusErr  string             `json:"statusError,omitempty"`
	PIN        string             `json:"pinFormatted"`
	MemberPIN  string             `json:"memberPinFormatted"`
	SOA        string             `json:"soaTotal"`
}

func view(reg *eclaims.Register, c *eclaims.Claim, today eclaims.Date) claimView {
	v := claimView{Claim: *c, Assessment: reg.Assess(c, today), PIN: eclaims.FormatPIN(c.Data.PatientPIN), MemberPIN: eclaims.FormatPIN(c.Data.MemberPIN)}
	if c.Data.SOATotal != nil {
		v.SOA = c.Data.SOATotal.String()
	}
	st, err := reg.Status(c, today)
	v.Status = st
	if err != nil {
		v.StatusErr = err.Error()
	}
	return v
}

func (s *Server) handleGetClaim(w http.ResponseWriter, r *http.Request) {
	id, today := r.URL.Query().Get("id"), eclaims.Today()
	var out claimView
	var err error
	s.store.Read(func(reg *eclaims.Register) {
		var c *eclaims.Claim
		if c, err = reg.Find(id); err == nil {
			out = view(reg, c, today)
		}
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	id, today := r.URL.Query().Get("id"), eclaims.Today()
	var pkg eclaims.ExportPackage
	var name string
	var err error
	s.store.Read(func(reg *eclaims.Register) {
		var c *eclaims.Claim
		if c, err = reg.Find(id); err == nil {
			pkg, err = reg.Export(c, today)
			name = eclaims.ExportName(c, today)
		}
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	writeJSON(w, http.StatusOK, pkg)
}

// ---------- writes ----------

// claimRequest carries the worksheet with its one amount as typed, so the
// server reads it with the same strict parser everywhere.
type claimRequest struct {
	Data eclaims.ClaimData `json:"data"`
	SOA  string            `json:"soaTotal"`
}

func (in claimRequest) data() (eclaims.ClaimData, error) {
	d := in.Data
	d.SOATotal = nil
	if strings.TrimSpace(in.SOA) != "" {
		c, err := eclaims.ParsePesos(in.SOA)
		if err != nil {
			return d, fmt.Errorf("SOA total: %w", err)
		}
		d.SOATotal = &c
	}
	return d, nil
}

func (s *Server) writeClaim(w http.ResponseWriter, fn func(reg *eclaims.Register, today eclaims.Date) (*eclaims.Claim, error)) {
	today := eclaims.Today()
	var out claimView
	if err := s.store.Write(func(reg *eclaims.Register) error {
		c, err := fn(reg, today)
		if err != nil {
			return err
		}
		out = view(reg, c, today)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateClaim(w http.ResponseWriter, r *http.Request) {
	var in claimRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	d, err := in.data()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeClaim(w, func(reg *eclaims.Register, _ eclaims.Date) (*eclaims.Claim, error) { return reg.NewClaim(d) })
}

func (s *Server) handleUpdateClaim(w http.ResponseWriter, r *http.Request) {
	var in claimRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	d, err := in.data()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := r.URL.Query().Get("id")
	s.writeClaim(w, func(reg *eclaims.Register, today eclaims.Date) (*eclaims.Claim, error) {
		return reg.UpdateClaim(id, d, today)
	})
}

func (s *Server) handleDiscard(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(reg *eclaims.Register) error { return reg.DiscardDraft(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"discarded": id})
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	var in eclaims.NewEvent
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := r.URL.Query().Get("id")
	s.writeClaim(w, func(reg *eclaims.Register, today eclaims.Date) (*eclaims.Claim, error) {
		return reg.Record(id, in, today)
	})
}

type rateRequest struct {
	eclaims.RateRow
	AmountText  string `json:"amountText"`
	Indications string `json:"indicationsText"`
}

func (s *Server) handleAddRate(w http.ResponseWriter, r *http.Request) {
	var in rateRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	amount, err := eclaims.ParsePesos(in.AmountText)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("case rate: %w", err))
		return
	}
	row := in.RateRow
	row.Amount, row.Indications = amount, splitList(in.Indications)
	var saved eclaims.RateRow
	if err := s.store.Write(func(reg *eclaims.Register) error {
		var err error
		saved, err = reg.AddRate(row)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type confirmRequest struct {
	ID     string `json:"id"`
	By     string `json:"by"`
	From   string `json:"from"`
	Amount string `json:"amount"`
}

func (s *Server) handleConfirmRate(w http.ResponseWriter, r *http.Request) {
	var in confirmRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	amount, err := eclaims.ParsePesos(in.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	from, err := eclaims.ParseDate(in.From)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved eclaims.RateRow
	if err := s.store.Write(func(reg *eclaims.Register) error {
		var err error
		saved, err = reg.ConfirmRate(in.ID, in.By, from, amount, eclaims.Today())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type withdrawResponse struct {
	Row      eclaims.RateRow `json:"row"`
	Affected []string        `json:"affected"`
}

func (s *Server) handleWithdrawRate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := withdrawResponse{Affected: []string{}}
	if err := s.store.Write(func(reg *eclaims.Register) error {
		row, affected, err := reg.WithdrawRate(in.ID, in.Reason, eclaims.Today())
		out.Row = row
		out.Affected = append(out.Affected, affected...)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleIndications(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID   string `json:"id"`
		List string `json:"list"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved eclaims.RateRow
	if err := s.store.Write(func(reg *eclaims.Register) error {
		var err error
		saved, err = reg.SetIndications(in.ID, splitList(in.List))
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Facility *eclaims.Facility `json:"facility"`
		Params   *eclaims.Params   `json:"params"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *eclaims.Register) error {
		if in.Facility != nil {
			f := *in.Facility
			f.Name, f.Accreditation = strings.TrimSpace(f.Name), strings.TrimSpace(f.Accreditation)
			if f.Level != "" && !contains(eclaims.FacilityLevels, f.Level) {
				return fmt.Errorf("%q is not a facility level", f.Level)
			}
			reg.Facility = f
		}
		if in.Params != nil {
			if err := in.Params.Validate(); err != nil {
				return err
			}
			reg.Params = *in.Params
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// splitList reads codes separated by commas, spaces or new lines.
func splitList(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t' })
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
