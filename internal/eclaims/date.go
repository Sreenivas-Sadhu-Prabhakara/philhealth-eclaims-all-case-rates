package eclaims

import (
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day written YYYY-MM-DD. The empty Date means "not given".
// Claims are about days, not instants: an admission on 3 March is the same day
// wherever the server clock sits, so no time zone is carried.
type Date string

const dateLayout = "2006-01-02"

// ParseDate reads a YYYY-MM-DD day. An empty string is the empty Date, not an
// error; anything else that is not a real calendar day is refused with what was typed.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse(dateLayout, raw)
	if err != nil {
		return "", fmt.Errorf("%q is not a date: write it as YYYY-MM-DD", raw)
	}
	return Date(t.Format(dateLayout)), nil
}

// MustDate is for constants and tests.
func MustDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil || d == "" {
		panic(fmt.Sprintf("bad date constant %q", raw))
	}
	return d
}

// Today is the server's calendar day at the moment of the call. It is taken
// fresh every time so that a page left open overnight does not carry yesterday.
func Today() Date { return Date(time.Now().Format(dateLayout)) }

// Zero reports a missing date.
func (d Date) Zero() bool { return d == "" }

func (d Date) time() time.Time {
	t, _ := time.Parse(dateLayout, string(d))
	return t
}

// Before and After compare days; ISO dates compare correctly as strings.
func (d Date) Before(o Date) bool { return d < o }
func (d Date) After(o Date) bool  { return d > o }

// AddDays counts calendar days forward (or back for a negative n).
func (d Date) AddDays(n int) Date {
	return Date(d.time().AddDate(0, 0, n).Format(dateLayout))
}

// DaysUntil is the number of calendar days from d to o (negative if o is earlier).
func (d Date) DaysUntil(o Date) int {
	return int(o.time().Sub(d.time()).Hours() / 24)
}

// Within reports whether d falls in [from, to]; an empty bound is open.
func (d Date) Within(from, to Date) bool {
	if !from.Zero() && d.Before(from) {
		return false
	}
	if !to.Zero() && d.After(to) {
		return false
	}
	return true
}
