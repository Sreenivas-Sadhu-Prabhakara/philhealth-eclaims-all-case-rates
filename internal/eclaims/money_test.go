package eclaims

import "testing"

func TestParsePesosAcceptsWellFormedGrouping(t *testing.T) {
	for raw, want := range map[string]Centavos{
		"29000": 2900000, "29000.5": 2900050, "29,000.00": 2900000, "1,234,567.89": 123456789,
		"1,00,000": 10000000, "12,34,567": 123456700, "₱ 36,500": 3650000, "PHP21,450.00": 2145000, "0.01": 1,
	} {
		got, err := ParsePesos(raw)
		if err != nil || got != want {
			t.Errorf("ParsePesos(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}
}

func TestParsePesosRefusesMisplacedCommas(t *testing.T) {
	// Each of these was once read as a different, plausible number by a tool that stripped commas.
	for _, raw := range []string{"1,5", "29,00", "80,50", "1,00,00", "2,9000", ",500", "500,", "1.234,56", "12.345", "-5", "abc", "", "1e5"} {
		if got, err := ParsePesos(raw); err == nil {
			t.Errorf("ParsePesos(%q) accepted as %d", raw, got)
		}
	}
}

func TestEveryAmountTheToolWritesReadsBack(t *testing.T) {
	for _, c := range []Centavos{0, 1, 99, 100, 2145000, 2900000, 123456789, 10000000000} {
		back, err := ParsePesos(c.String())
		if err != nil || back != c {
			t.Errorf("%d wrote %q and read back %d, %v", c, c.String(), back, err)
		}
	}
}

func TestPercentRoundsHalfUpToTheCentavo(t *testing.T) {
	cases := []struct {
		c    Centavos
		pct  int64
		want Centavos
	}{
		{2925000, 20, 585000},  // PC 2026-0023 V.C: PHP 29,250 -> PHP 5,850
		{1234567, 20, 246913},  // 2,469.134 -> 2,469.13
		{13, 20, 3},            // 2.6 centavos -> 3
		{12, 20, 2},            // 2.4 centavos -> 2
		{5, 50, 3},             // 2.5 centavos -> 3 (half up)
		{5800000, 50, 2900000}, // a 50% second case rate
	}
	for _, k := range cases {
		if got := k.c.Percent(k.pct); got != k.want {
			t.Errorf("%d%% of %d = %d, want %d", k.pct, k.c, got, k.want)
		}
	}
}
