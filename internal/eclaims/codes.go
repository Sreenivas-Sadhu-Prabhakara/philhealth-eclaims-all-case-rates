package eclaims

import (
	"fmt"
	"regexp"
	"strings"
)

// CodeType says which classification a code belongs to.
type CodeType string

const (
	ICD10   CodeType = "ICD10"   // a diagnosis, ICD-10
	RVS     CodeType = "RVS"     // a procedure, PhilHealth Relative Value Scale
	Package CodeType = "PACKAGE" // a PhilHealth package code such as NSD01
)

var (
	icdShape     = regexp.MustCompile(`^[A-Z][0-9][0-9A-Z](\.[0-9A-Z]{1,4})?$`)
	rvsShape     = regexp.MustCompile(`^[0-9]{5}$`)
	packageShape = regexp.MustCompile(`^[A-Z]{2,6}[0-9]{0,3}$`)
)

// fold removes everything but letters and digits and upper-cases the rest, so
// "o80.0", "O80 0", "O800" and " O80.0 " are one code. Typing the same thing
// two ways must never make it two things.
func fold(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NormaliseCode reads a code of the given type and returns its one canonical
// spelling: ICD-10 as "O80.0" (dot after the third character), RVS as five
// digits, a package code upper-cased. A code of the wrong shape is refused
// with what was typed. A diagnosis typed with a zero where the letter O
// belongs ("080" for "O80") is refused with that hint: it is the commonest
// slip with obstetric codes and the two must not be silently confused.
func NormaliseCode(t CodeType, raw string) (string, error) {
	f := fold(raw)
	if f == "" {
		return "", fmt.Errorf("no %s code was typed", t)
	}
	switch t {
	case ICD10:
		if f[0] == '0' && len(f) >= 3 {
			return "", fmt.Errorf("%q starts with the digit zero: ICD-10 codes start with a letter — did you mean the letter O (%s)?", raw, "O"+f[1:])
		}
		c := f
		if len(f) > 3 {
			c = f[:3] + "." + f[3:]
		}
		if !icdShape.MatchString(c) {
			return "", fmt.Errorf("%q is not an ICD-10 code: a letter, two characters, then an optional dot and up to four more (O80, O82.0, J18.9)", raw)
		}
		return c, nil
	case RVS:
		if !rvsShape.MatchString(f) {
			return "", fmt.Errorf("%q is not an RVS code: RVS codes are five digits (59513)", raw)
		}
		return f, nil
	case Package:
		if !packageShape.MatchString(f) {
			return "", fmt.Errorf("%q is not a package code: letters then up to three digits (NSD01)", raw)
		}
		return f, nil
	}
	return "", fmt.Errorf("%q is not a code type: use ICD10, RVS or PACKAGE", t)
}

// ParseCodeType reads a code type from a form.
func ParseCodeType(raw string) (CodeType, error) {
	switch CodeType(strings.ToUpper(strings.TrimSpace(raw))) {
	case ICD10:
		return ICD10, nil
	case RVS:
		return RVS, nil
	case Package:
		return Package, nil
	}
	return "", fmt.Errorf("%q is not a code type: use ICD10, RVS or PACKAGE", raw)
}

// MatchesIndication reports whether an ICD-10 diagnosis falls under an
// indication entry. An entry of three characters ("O82") covers every
// subcode under it; a longer entry must match exactly. Both sides are folded
// first so spelling cannot cause a miss.
func MatchesIndication(diagnosis, entry string) bool {
	d, e := fold(diagnosis), fold(entry)
	if e == "" {
		return false
	}
	if len(e) == 3 {
		return strings.HasPrefix(d, e)
	}
	return d == e
}
