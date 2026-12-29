package eclaims

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Centavos is an amount of Philippine pesos in whole centavos. Every amount in
// this tool — case rates, the TAPAT top-up, the statement of account, what
// PhilHealth paid — is one of these. There is no binary float anywhere in the
// money path: PHP 29,000 is 2900000 and adding twenty of them gives exactly
// twenty times that.
type Centavos int64

// String writes pesos with international thousands separators and two
// decimals, e.g. "29,000.00". ParsePesos reads every string this produces.
func (c Centavos) String() string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole, cents := int64(c)/100, int64(c)%100
	digits := strconv.FormatInt(whole, 10)
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := fmt.Sprintf("%s.%02d", b.String(), cents)
	if neg {
		return "-" + out
	}
	return out
}

var (
	plainNumber   = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)
	intlGrouped   = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d{1,2})?$`)
	indianGrouped = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}(\.\d{1,2})?$`)
)

// maxPesos bounds a typed amount. No single claim line comes near it; a figure
// past it is a typing slip, not a case rate.
const maxPesos = 100_000_000

// ParsePesos reads a peso amount typed by a person. It accepts a plain number
// ("29000", "29000.5"), international grouping ("29,000.00", "1,234,567") and
// Indian grouping ("1,00,000"). A comma anywhere else — "29,00", "1,5", a
// decimal comma "80,50" — is refused with what was typed, never stripped:
// stripping turned "1,5" into 15 in an earlier tool. A leading peso sign or
// "PHP" is allowed. Negative amounts and more than two decimals are refused.
func ParsePesos(raw string) (Centavos, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₱")
	s = strings.TrimPrefix(strings.TrimPrefix(s, "PHP"), "Php")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative: amounts here are never below zero", raw)
	}
	if strings.Contains(s, ",") {
		if !intlGrouped.MatchString(s) && !indianGrouped.MatchString(s) {
			return 0, fmt.Errorf("%q has a comma that is not a thousands separator: write 29,000.00 or 29000.00 (a comma is never a decimal point here)", raw)
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%q is not an amount in pesos: use digits, at most two decimals", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(whole) > 12 {
		return 0, fmt.Errorf("%q is far too large to be a claim amount", raw)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount in pesos", raw)
	}
	if w > maxPesos {
		return 0, fmt.Errorf("%q is far too large to be a claim amount", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	return Centavos(w*100 + f), nil
}

// Percent returns pct per cent of c, rounded half up to the centavo. The
// circulars this tool implements state percentages but no rounding rule, so
// the rounding is this tool's own and the interface says so.
func (c Centavos) Percent(pct int64) Centavos {
	if c < 0 || pct < 0 {
		panic("Percent is only for non-negative amounts")
	}
	return Centavos((int64(c)*pct + 50) / 100)
}
