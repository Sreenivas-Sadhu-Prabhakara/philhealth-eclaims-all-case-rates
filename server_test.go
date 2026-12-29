package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/philhealth-eclaims-all-case-rates/internal/eclaims"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	srv := httptest.NewServer(NewServer(store, ui))
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

const claimJSON = `{"data":{"patientLast":"Santos","patientFirst":"Ana","patientBirth":"1996-05-02","patientSex":"F","patientPin":"01-234567890-1",
 "relationship":"member","category":"direct","pbefOn":"2026-10-01","pbefResult":"eligible","level":"L2","accreditation":"H12345","physicianPan":"1234",
 "patientType":"inpatient","admitted":"2026-10-01","discharged":"2026-10-03","disposition":"improved","diagnoses":["o80.0"],"procedures":[],
 "first":{"type":"PACKAGE","code":"nsd01"},"docs":{"CF1":true,"CF2":true,"CF4":true,"CF5":true,"CSF":true,"ESOA_XML":true,"PBEF":true}},"soaTotal":"%s"}`

func TestClaimFlowThroughTheAPI(t *testing.T) {
	srv := testServer(t)
	var errOut map[string]string
	if code := call(t, srv, "POST", "/api/claim", strings.Replace(claimJSON, "%s", "29,00", 1), &errOut); code != 400 || !strings.Contains(errOut["error"], "29,00") {
		t.Fatalf("SOA 29,00 was accepted (%d %v)", code, errOut)
	}
	var v claimView
	if code := call(t, srv, "POST", "/api/claim", strings.Replace(claimJSON, "%s", "31,250.00", 1), &v); code != 200 {
		t.Fatalf("create: %d", code)
	}
	if v.SOA != "31,250.00" || v.PIN != "01-234567890-1" || !v.Assessment.Draft || v.Assessment.Total != 2900000 {
		t.Fatalf("view: soa %q pin %q draft %v total %s", v.SOA, v.PIN, v.Assessment.Draft, v.Assessment.Total)
	}
	// The pre-filled SOA reads back through the same parser.
	if code := call(t, srv, "PUT", "/api/claim?id="+v.Claim.ID, strings.Replace(claimJSON, "%s", v.SOA, 1), &v); code != 200 {
		t.Fatalf("re-saving the tool's own SOA text failed: %d", code)
	}
	if code := call(t, srv, "POST", "/api/event?id="+v.Claim.ID, `{"kind":"filed","on":"2026-10-10"}`, &errOut); code != 400 {
		t.Fatal("an unconfirmed claim was filed")
	}
	if code := call(t, srv, "POST", "/api/rate/confirm", `{"id":"R001","by":"Records","from":"2026-04-28","amount":"29,000.00"}`, nil); code != 200 {
		t.Fatalf("confirm: %d", code)
	}
	if code := call(t, srv, "POST", "/api/event?id="+v.Claim.ID, `{"kind":"filed","on":"2026-10-10","ref":"T-1"}`, &v); code != 200 || v.Status.State != "filed" {
		t.Fatalf("file: %d %+v", code, v.Status)
	}
	res, err := http.Get(srv.URL + "/api/export?id=" + v.Claim.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	cd := res.Header.Get("Content-Disposition")
	var pkg eclaims.ExportPackage
	_ = json.NewDecoder(res.Body).Decode(&pkg)
	if !strings.Contains(cd, "claim-C0001-") || strings.Contains(cd, "Santos") || strings.Contains(cd, "0123") {
		t.Fatalf("export name %q", cd)
	}
	if pkg.Format != eclaims.ExportFormat || !strings.Contains(pkg.Notice, "NOT an eClaims submission") || len(pkg.Events) != 1 {
		t.Fatalf("export %+v", pkg.Format)
	}
	var st stateResponse
	call(t, srv, "GET", "/api/state", "", &st)
	if len(st.Claims) != 1 || st.Claims[0].Status.State != "filed" || st.Claims[0].Total != 2900000 {
		t.Fatalf("state %+v", st.Claims)
	}
}

func TestWritesFromAnotherSiteOrNotJSONAreRefused(t *testing.T) {
	srv := testServer(t)
	req, _ := http.NewRequest("POST", srv.URL+"/api/claim", strings.NewReader(`{"data":{}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	res, _ := http.DefaultClient.Do(req)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin write: %d", res.StatusCode)
	}
	res, _ = http.Post(srv.URL+"/api/claim", "text/plain", strings.NewReader(`{"data":{}}`))
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain write: %d", res.StatusCode)
	}
}

func TestRateTableEdits(t *testing.T) {
	srv := testServer(t)
	var row eclaims.RateRow
	body := `{"codeType":"ICD10","code":"j18.9","description":"Pneumonia, moderate","amountText":"29,250","levels":["L1","L2","L3"],"from":"2024-01-01","circular":"My copy of the ACR list","class":"standard","secondCaseRate":"50","indicationsText":""}`
	if code := call(t, srv, "POST", "/api/rate", body, &row); code != 200 || row.Code != "J18.9" || row.Amount != 2925000 || row.IsConfirmed() {
		t.Fatalf("add: %d %+v", code, row)
	}
	if code := call(t, srv, "PUT", "/api/rate/indications", `{"id":"R002","list":"O82, o32.1"}`, &row); code != 200 || strings.Join(row.Indications, " ") != "O82 O32.1" {
		t.Fatalf("indications: %d %+v", code, row.Indications)
	}
	var w withdrawResponse
	if code := call(t, srv, "POST", "/api/rate/withdraw", `{"id":"R009","reason":"typed wrong"}`, &w); code != 200 || w.Row.Withdrawn == nil {
		t.Fatalf("withdraw: %d", code)
	}
	var st stateResponse
	if code := call(t, srv, "PUT", "/api/settings", `{"params":{"filingDays":60,"refileDays":60,"esoaXmlFrom":"2026-07-01","cf5From":"2026-08-01","tapatPercent":0.2,"tapatFrom":"2027-01-01","tapatTo":"2027-12-31","sprMonths":15,"sprWindow":18,"retroMinMonths":3}}`, &st); code != 400 {
		t.Fatalf("a TAPAT rate typed as 0.2 was saved: %d", code)
	}
}
