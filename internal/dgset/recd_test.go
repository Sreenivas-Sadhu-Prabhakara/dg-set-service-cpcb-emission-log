package dgset

import (
	"testing"
	"time"
)

func mhReg(confirmed bool) *Register {
	r := New()
	rule := StateRule{
		Code: "MH", State: "Maharashtra", MinKW: 61, MaxKW: 800, AgeYearsTrigger: 5,
		UsefulLifeYears: 15, UsefulLifeHours: 50000, MinCapturePercent: 70,
		ComplyWithinDays: 90, OrderDate: NewDate(2026, time.October, 21), Confirmed: confirmed,
	}
	r.StateRules = []StateRule{rule}
	return r
}

func asOf2026() Date { return NewDate(2026, time.December, 1) }

// MISLEADING WAY #1: a missing rule must never read as "no duty".
func TestRetrofitNoRuleIsNotNotRequired(t *testing.T) {
	r := New() // no rules loaded
	a := Asset{ID: "dg-1", StateCode: "MH", CapacityKW: 400, ManufactureDate: NewDate(2015, 1, 1), RECDStatus: RECDNotFitted}
	v := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 9000}, asOf2026())
	if v.Status != RetrofitUnknown {
		t.Fatalf("no rule loaded gave status %q, want %q", v.Status, RetrofitUnknown)
	}
	if v.RuleLoaded {
		t.Fatal("no rule loaded but RuleLoaded is true")
	}

	a.StateCode = ""
	v = r.RetrofitOf(a, Usage{}, asOf2026())
	if v.Status != RetrofitUnknown {
		t.Fatalf("no state set gave status %q, want unknown", v.Status)
	}
}

func TestRetrofitRequiredAndDeadline(t *testing.T) {
	r := mhReg(true)
	a := Asset{ID: "dg-1", StateCode: "MH", CapacityKW: 400, ManufactureDate: NewDate(2015, 1, 1), RECDStatus: RECDNotFitted}
	v := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 9000}, asOf2026())
	if v.Status != RetrofitRequired {
		t.Fatalf("in-scope unfitted set gave %q, want required", v.Status)
	}
	wantDeadline := AddDays(NewDate(2026, time.October, 21), 90)
	if !v.Deadline.Equal(wantDeadline) {
		t.Fatalf("deadline %s, want %s", v.Deadline, wantDeadline)
	}
	if v.Unverified {
		t.Fatal("rule confirmed, verdict should not be marked unverified")
	}
}

func TestRetrofitUnverifiedUntilConfirmed(t *testing.T) {
	r := mhReg(false)
	a := Asset{ID: "dg-1", StateCode: "MH", CapacityKW: 400, ManufactureDate: NewDate(2015, 1, 1), RECDStatus: RECDNotFitted}
	v := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 9000}, asOf2026())
	if !v.Unverified {
		t.Fatal("unconfirmed rule must produce an unverified verdict")
	}
}

// MISLEADING WAY #5: the size, age and useful-life boundaries must flip the
// verdict at exactly the right point.
func TestRetrofitSizeBand(t *testing.T) {
	r := mhReg(true)
	base := Asset{ID: "dg-1", StateCode: "MH", ManufactureDate: NewDate(2015, 1, 1), RECDStatus: RECDNotFitted}
	u := Usage{HasReadings: true, CurrentHours: 9000}
	cases := []struct {
		kw   int
		want string
	}{
		{60, RetrofitOutOfScope}, // just below 61
		{61, RetrofitRequired},   // lower boundary, inclusive
		{800, RetrofitRequired},  // upper boundary, inclusive
		{801, RetrofitOutOfScope},
	}
	for _, c := range cases {
		a := base
		a.CapacityKW = c.kw
		if got := r.RetrofitOf(a, u, asOf2026()).Status; got != c.want {
			t.Errorf("%d kW gave %q, want %q", c.kw, got, c.want)
		}
	}
}

func TestRetrofitAgeTrigger(t *testing.T) {
	r := mhReg(true)
	asOf := NewDate(2026, time.December, 1)
	u := Usage{HasReadings: true, CurrentHours: 9000}
	base := Asset{ID: "dg-1", StateCode: "MH", CapacityKW: 400, RECDStatus: RECDNotFitted}
	cases := []struct {
		made Date
		want string
		why  string
	}{
		{NewDate(2021, 12, 1), RetrofitNotYet, "exactly 5 years old is not 'more than 5'"},
		{NewDate(2021, 11, 30), RetrofitRequired, "5 years and a day is more than 5"},
		{NewDate(2023, 1, 1), RetrofitNotYet, "under 5 years old"},
	}
	for _, c := range cases {
		a := base
		a.ManufactureDate = c.made
		if got := r.RetrofitOf(a, u, asOf).Status; got != c.want {
			t.Errorf("made %s: got %q, want %q (%s)", c.made, got, c.want, c.why)
		}
	}
}

func TestRetrofitUsefulLife(t *testing.T) {
	r := mhReg(true)
	asOf := NewDate(2026, time.December, 1)
	base := Asset{ID: "dg-1", StateCode: "MH", CapacityKW: 400, RECDStatus: RECDNotFitted}

	// By years: exactly 15 years old is past useful life.
	a := base
	a.ManufactureDate = NewDate(2011, 12, 1) // exactly 15 years
	if got := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 9000}, asOf).Status; got != RetrofitOutOfScope {
		t.Errorf("exactly 15 years: got %q, want out-of-scope (past useful life)", got)
	}
	a.ManufactureDate = NewDate(2012, 1, 1) // ~14.9 years
	if got := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 9000}, asOf).Status; got != RetrofitRequired {
		t.Errorf("under 15 years: got %q, want required", got)
	}

	// By hours: exactly 50,000 is past useful life; 49,999 is within.
	a = base
	a.ManufactureDate = NewDate(2015, 1, 1)
	if got := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 50000}, asOf).Status; got != RetrofitOutOfScope {
		t.Errorf("exactly 50,000 hours: got %q, want out-of-scope", got)
	}
	if got := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 49999}, asOf).Status; got != RetrofitRequired {
		t.Errorf("49,999 hours: got %q, want required", got)
	}
}

func TestRetrofitMadeBeforeGate(t *testing.T) {
	r := New()
	r.StateRules = []StateRule{{
		Code: "UT", State: "Uttarakhand", MinKW: 19, MaxKW: 800,
		MadeBeforeDate: NewDate(2023, time.July, 1), UsefulLifeYears: 15, UsefulLifeHours: 50000,
		MinCapturePercent: 70, ComplyWithinDays: 180, OrderDate: NewDate(2026, time.November, 17), Confirmed: true,
	}}
	asOf := NewDate(2026, time.December, 1)
	base := Asset{ID: "dg-1", StateCode: "UT", CapacityKW: 100, RECDStatus: RECDNotFitted}

	a := base
	a.ManufactureDate = NewDate(2023, 6, 30) // before the cut-off
	if got := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 1000}, asOf).Status; got != RetrofitRequired {
		t.Errorf("made before cut-off: got %q, want required", got)
	}
	a.ManufactureDate = NewDate(2023, 7, 1) // on the cut-off — NOT before
	if got := r.RetrofitOf(a, Usage{HasReadings: true, CurrentHours: 1000}, asOf).Status; got != RetrofitOutOfScope {
		t.Errorf("made on the cut-off: got %q, want out-of-scope", got)
	}
}

func TestRetrofitSatisfiedAndCaptureWarning(t *testing.T) {
	r := mhReg(true)
	asOf := NewDate(2026, time.December, 1)
	u := Usage{HasReadings: true, CurrentHours: 9000}
	base := Asset{ID: "dg-1", StateCode: "MH", CapacityKW: 400, ManufactureDate: NewDate(2015, 1, 1)}

	for _, status := range []string{RECDFitted, RECDConverted, RECDReplaced, RECDExempt} {
		a := base
		a.RECDStatus = status
		if got := r.RetrofitOf(a, u, asOf).Status; got != RetrofitSatisfied {
			t.Errorf("status %q gave %q, want satisfied", status, got)
		}
	}

	// Fitted but recorded capture below the rule's minimum: still satisfied,
	// but flagged amber so the under-spec device is not read as clean.
	a := base
	a.RECDStatus = RECDFitted
	a.RECDCapturePercent = 50
	v := r.RetrofitOf(a, u, asOf)
	if v.Status != RetrofitSatisfied || v.Colour != "amber" {
		t.Errorf("under-spec capture gave status %q colour %q, want satisfied/amber", v.Status, v.Colour)
	}
}

func TestRetrofitMissingFacts(t *testing.T) {
	r := mhReg(true)
	asOf := NewDate(2026, time.December, 1)

	noCap := Asset{ID: "dg-1", StateCode: "MH", ManufactureDate: NewDate(2015, 1, 1), RECDStatus: RECDNotFitted}
	if got := r.RetrofitOf(noCap, Usage{}, asOf).Status; got != RetrofitUnknown {
		t.Errorf("no capacity: got %q, want unknown", got)
	}
	noDate := Asset{ID: "dg-1", StateCode: "MH", CapacityKW: 400, RECDStatus: RECDNotFitted}
	if got := r.RetrofitOf(noDate, Usage{}, asOf).Status; got != RetrofitUnknown {
		t.Errorf("no manufacture date: got %q, want unknown", got)
	}
}
