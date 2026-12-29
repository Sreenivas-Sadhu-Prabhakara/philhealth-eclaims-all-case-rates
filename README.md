# PhilHealth All Case Rates Claim Builder

A free, single-binary claim builder for **PhilHealth All Case Rates (ACR) confinement claims**. It prices a confinement from a dated rate table in which every row names its circular. It checks the claim and its documents for the usual return-to-hospital (RTH) reasons before you transmit. It works out the TAPAT top-up for 2027 admissions, and it keeps an append-only trail of each claim from filed to paid, with the 60-day re-filing clock after a return.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/): free, open-source tools for micro and small businesses in India and the Philippines.

## Read this before you use it

- **It files nothing.** It is connected to no PhilHealth system. Since 1 July 2026 claims go only through **eClaims 3.0** (Advisory 2026-0027), so file through a PhilHealth-certified eClaims 3.0 provider. The export is **this tool's own working file** (`openmsme-philhealth-acr-working-file-v1`, defined only in `internal/eclaims/export.go`). It is not an eClaims transmittal, not an XML Statement of Account and not a PhilHealth form, and the file says so inside itself.
- **Every peso figure comes from the rate table** (Case rates tab). The table ships with the eight package rates of PhilHealth Circular No. 2026-0005, Table 1, read from the circular itself. **Every row starts unconfirmed.** A claim using an unconfirmed row is stamped **DRAFT** and cannot be recorded as filed until you re-type the row's amount and start date from your own copy of the circular.
- **The rest of the ACR list is not shipped.** PhilHealth raised rates across the board in 2024 and replaced condition after condition with "rationalized" packages in 2023 to 2026. Neither the full current table nor the 2024 increase circular (2024-0037, a scanned file) could be read. A code with no row in your table gets **no amount**, never a guess. Add the rows you use, each with its circular.
- **Most completeness checks are unverified.** The current CF1 to CF4 field rules under eClaims 3.0 could not be checked. Every check in the interface says whether it is *sourced* (naming the issuance) or *unverified* (this tool's own working list). "No blocking finding" means complete against this tool's checks, not accepted by PhilHealth.

## What it does

- **Maps the claim to its case rate.** You enter the final ICD-10 diagnoses, the RVS procedures and the first (and optional second) case rate code. The tool picks the one rate row for that code, the facility level and the admission date.
  - If no row fits, or two do, there is no amount and the finding names the rows that exist.
  - A case rate must be for a code that is on the claim.
  - A cesarean needs the ICD-10 code of its indication.
  - If you have listed the indications your office accepts for a procedure, the diagnosis is checked against them (a three-character entry covers its subcodes). If you have not, the claim says **"pairing NOT checked"**.
- **Second case rates.** The share is per row: 50%, full, not allowed, or *not known*, which gives no amount. PC 2026-0005 rates may not be second case rates.
- **TAPAT top-up** (admissions from 1 Jan 2027): 20% of the first case rate only, shown as its own line. It checks:
  - the member category;
  - the contribution test (15 of the 18 months before admission, with late retroactive months removed);
  - the PBEF result;
  - the package class of the first case rate, against the Annex A exclusions.

  Contribution counts are tied to the admission date they were read for: change the date and they are cleared. A top-up it cannot work out reads **"not worked out"**, never "does not apply".
- **Flags likely RTH reasons:**
  - a missing XML eSOA or Claim Form 5 on an inpatient claim;
  - a missing detailed CF4 for NSD, CS or D&C;
  - a missing SOOF with TAPAT;
  - a HAMA or absconded discharge without the SOA total;
  - impossible dates;
  - a missing or negative PBEF;
  - a PIN that is not 12 digits;
  - a dependent's claim without the member;
  - a late filing.
- **Tracks filed to paid.** Entries are filed, RTH notice received, re-filed, paid or denied, plus corrections. Status is derived by replaying the entries.
  - The re-filing clock runs 60 days from receipt of the notice, and a lapsed clock is shown loudly.
  - A payment below the amount computed at filing reads **"LESS"**.
- **Exports one claim** as its own JSON working file, and prints the check.

## Who it's for

Small hospitals, infirmaries, surgical and maternity clinics accredited by PhilHealth. Dialysis clinics can use it for confinements only: the per-session hemodialysis package is not covered. That means the records or billing staff who code confinements and prepare eClaims, usually without a claims department.

## The named rules it implements

Sources read on 29 December 2026. Rule figures are editable on the Rules & settings tab. A claim already recorded as filed keeps the figures it was filed under.

| Rule | Applies | Source |
| --- | --- | --- |
| Package rates for L1–L3 hospitals: NSD01 PHP 29,000; 59513 PHP 58,000; 59514 PHP 58,000; 59620 PHP 62,000; 58100 PHP 31,500; 58120 PHP 36,500; 59812 PHP 24,000; 59814 PHP 21,450 | admissions on effectivity (signed 28 Apr 2026, effective on publication; **publication date not verified**, so confirm it) | PhilHealth Circular No. 2026-0005, V.P Table 1 and X — <https://www.philhealth.gov.ph/circulars/2026/PC2026-0005.pdf> |
| These rates (except ANCEH) may not be claimed as a second case rate | same | PC 2026-0005, V.Q.4 |
| Detailed CF4 for D&C, NSD and CS | same | PC 2026-0005, V.Q.12, V.Q.13 |
| CS covered only with correct ICD-10 coding of its indication | same | PC 2026-0005, V.Q.14 |
| HAMA or absconded: PhilHealth pays the SOA amount, not more than the rate | same | PC 2026-0005, V.R.5 |
| Claims filed within 60 calendar days. **Counting from discharge is this tool's reading.** Late-filing rules apply after it. | — | PC 2026-0005, V.Q.8–9 |
| Only eClaims 3.0; Statement of Account in XML (PDF returned) | filings from 1 Jul 2026 | PhilHealth Advisories 2026-0022 and 2026-0027 — <https://www.philhealth.gov.ph/advisories/2026/PA2026-0027.pdf>; Circular 2023-0026 |
| Claim Form 5 with every inpatient claim | discharges from 1 Aug 2026 | Advisory 2026-0036 — <https://www.philhealth.gov.ph/advisories/2026/PA2026-0036.pdf>; Circular 2026-0012 |
| Re-file a returned claim within 60 days of receiving the notice, otherwise denied | — | Advisory 2026-0063 (Circular 35 s. 2013) — <https://www.philhealth.gov.ph/advisories/2026/PA2026-0063.pdf> |
| TAPAT: 20% of the first case rate only (never the second); its own line on the eSOA | admissions 1 Jan 2027 to (as this tool reads the "initial period of one year") 31 Dec 2027 | PhilHealth Circular No. 2026-0023, V.A.2, V.F.6.b, VII, X — <https://www.philhealth.gov.ph/circulars/2026/PC2026_0023.pdf> |
| TAPAT eligibility: Direct Contributors and qualified dependents; 15 monthly contributions as a DC within the 18 months before admission; retroactive payments count only if paid at least 3 months before admission; Lifetime Members, and employed PWD or solo parents whose share is not collected, are not eligible; confirmed through the PBEF | same | PC 2026-0023, IV.G–H, V.B.1–7 |
| TAPAT excluded: Z Benefits, Rationalized Case Rates (including PC 2026-0005 and 2026-0008), outpatient and standalone packages, multi-session procedures | same | PC 2026-0023, V.A.3 and Annex A |
| TAPAT claims supported by the PBEF and the SOOF (PDF for now) | same | PC 2026-0023, V.F.3.b, V.F.7.c–d |
| Data Privacy Act: patient health information is sensitive personal information | always | Republic Act No. 10173 |
| CF1, CF2, CF4 and CSF readiness, PIN length, names, birth date and sex, dependent details, facility and physician accreditation numbers | — | **Not sourced**: this tool's working list, marked *unverified* on every finding |

**Rounding.** Neither circular states a rounding rule. The 20% top-up and a 50% second case rate are rounded half up to the centavo, and the interface says so.

**Not implemented, though it was found:** Advisory 2026-0064 (birthing facilities, uncomplicated pregnancies from 6 November 2026) was seen by one agent only and not read for this tool. Birthing-home packages (PC 2026-0006) are not seeded.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
go build -o philhealth-eclaims-all-case-rates .
./philhealth-eclaims-all-case-rates                 # then open http://127.0.0.1:8080/
./philhealth-eclaims-all-case-rates -addr 127.0.0.1:8137 -data ~/claims/register.json
go test ./...
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only. |
| `-data` | `./philhealth-eclaims-all-case-rates-data.json` | The local data file. An empty, cut-off or foreign file is refused at start, never opened as empty. |

## The register is a book, not a spreadsheet

- **Claims.** A claim's worksheet can be edited only while it is a draft or after a return notice. Once it is recorded as filed it is locked.
- **Filings.** Each filing and re-filing stores a frozen copy of the worksheet, its computation and the rate rows used, so a later rate change cannot rewrite it. The builder and the export show a locked claim (filed, re-filed, paid or denied) as it was computed at its last filing, not re-checked against today.
- **The trail is append-only.** Nothing is edited or deleted. A wrong entry is voided by a correction that names it and says why, and the voided entry stays visible. The day an event happened (stated by you, never in the future) and the moment it was recorded (the tool's clock) are separate fields.
- **Status is never stored.** It is derived by replaying the trail in event-date order, so a correction recorded late gives the same status as the right entry recorded in time (there is a test).
- **Rate rows are never edited.** A wrong row is withdrawn and a new one added. Withdrawing names the open claims that relied on it. The one editable field is your own indication list.
- **Money is whole centavos everywhere.** Typed amounts accept `29000`, `29,000.00` or `1,00,000`. A comma that is not a thousands separator (`29,00`, `1,5`, `80,50`) is refused, never stripped.

There is no hash chain, and this tool does not claim the trail is tamper-evident.

## Where your data is stored, and who can read it

In the one JSON file named by `-data`. It holds patients' **PhilHealth numbers, names, birth dates and diagnoses**: sensitive personal information under the **Data Privacy Act of 2012 (RA 10173)**. Exactly who can read it:

1. the operating-system account that runs this tool;
2. administrators or `root` on that machine;
3. anyone holding a copy (a backup, a synced folder, a pen drive).

The file is written owner-only (`0600`, directories `0700`) and atomically, so a failed write leaves the previous file intact. The tool keeps no request log. A PIN never appears in a finding, an error or an export file name (`claim-C0001-2026-12-29.json`). The export itself contains the PIN, because it is your own record of the claim. There are no outbound network calls, no telemetry, no third-party scripts and no fonts from a CDN. Writes from another web origin are refused.

## Scope and accuracy

This is a coding and completeness aid. **It is not legal or medical advice, it does not file or transmit, and it does not make a claim compliant or payable.**

- It knows only the rate rows you confirm and what you type. The PBEF, the member's contribution record, the eSOA and the claim forms stay in your eClaims provider and your files.
- It does not decide which code is the first case rate. It lists the rows that could price the confinement, highest first, and leaves the coding decision to you.
- It ships no list of ICD-10 codes accepted with each procedure. Without your list, pairing is reported as not checked.
- It does not compute co-payment caps, the ANCEH fee schedule, efficiency gains, professional-fee splits, Z Benefits or outpatient packages.
- TAPAT cannot be tried for real until 1 January 2027, because admissions cannot be dated in the future. It is tested against the circular's own illustration.
- The filing clock counts 60 days from discharge, which is this tool's reading of PC 2026-0005 V.Q.8. The TAPAT end date of 31 December 2027 is its reading of "an initial period of one year". Both are editable.

Related Open MSME tool: the [PhilHealth YAKAP (Konsulta) Claim Helper](https://sreenivas-sadhu-prabhakara.github.io/philhealth-konsulta-claim-helper/) for primary-care encounters.

MIT licensed.
