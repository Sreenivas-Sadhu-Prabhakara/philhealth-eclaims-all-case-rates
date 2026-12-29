package eclaims

import (
	"strings"
	"testing"
)

func TestOneCodeTypedManyWaysIsOneCode(t *testing.T) {
	for _, raw := range []string{"O80.0", "o80.0", "O800", " O80 0 ", "O80-0"} {
		if got, err := NormaliseCode(ICD10, raw); err != nil || got != "O80.0" {
			t.Errorf("%q -> %q, %v", raw, got, err)
		}
	}
	if got, _ := NormaliseCode(ICD10, "o82"); got != "O82" {
		t.Errorf("three-character code became %q", got)
	}
	if got, err := NormaliseCode(RVS, "59 513"); err != nil || got != "59513" {
		t.Errorf("RVS with a space -> %q, %v", got, err)
	}
}

func TestZeroForTheLetterOIsRefusedWithAHint(t *testing.T) {
	_, err := NormaliseCode(ICD10, "080.0")
	if err == nil || !strings.Contains(err.Error(), "letter O") {
		t.Fatalf("080.0 was not refused with the letter-O hint: %v", err)
	}
}

func TestMalformedCodesAreRefused(t *testing.T) {
	for _, k := range []struct {
		t   CodeType
		raw string
	}{{ICD10, "59513"}, {ICD10, "O8"}, {RVS, "5951"}, {RVS, "O80"}, {Package, "12345"}, {ICD10, ""}} {
		if got, err := NormaliseCode(k.t, k.raw); err == nil {
			t.Errorf("%s %q accepted as %q", k.t, k.raw, got)
		}
	}
}

func TestIndicationMatching(t *testing.T) {
	if !MatchesIndication("O82.0", "O82") || !MatchesIndication("O820", "o82.0") {
		t.Error("a subcode did not match its category or itself")
	}
	if MatchesIndication("O80.0", "O82") || MatchesIndication("O82.1", "O82.0") || MatchesIndication("O82", "") {
		t.Error("a different code matched")
	}
}
