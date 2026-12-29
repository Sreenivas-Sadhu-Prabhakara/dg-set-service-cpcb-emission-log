package dgset

import (
	"testing"
	"time"
)

// MISLEADING WAY #2: the 2026 "valid until cancelled" change must not turn a
// lapsed fixed-date consent into a clean one, nor false-alarm the new regime.
func TestConsentRegimes(t *testing.T) {
	r := New()
	asOf := NewDate(2026, time.December, 1)

	// No consent recorded at all — amber unknown, never a green all-clear.
	none := r.ConsentStatusOf(Asset{ID: "a"}, asOf)
	if none.Regime != ConsentNone || none.Level != LevelUnknown {
		t.Fatalf("no consent gave regime %q level %q, want none/unknown", none.Regime, none.Level)
	}

	// An older consent printing a fixed date that has passed is overdue.
	lapsed := Asset{ID: "a", Consent: Consent{Number: "C1", GrantedOn: NewDate(2021, 1, 1),
		PrintedValidUntil: NewDate(2026, 6, 30)}}
	st := r.ConsentStatusOf(lapsed, asOf)
	if st.Regime != ConsentPrinted || st.Level != LevelOverdue {
		t.Fatalf("lapsed printed consent gave regime %q level %q, want printed/overdue", st.Regime, st.Level)
	}

	// A fixed-date consent still in date is ok (far future).
	live := lapsed
	live.Consent.PrintedValidUntil = NewDate(2028, 6, 30)
	if st := r.ConsentStatusOf(live, asOf); st.Level != LevelOK {
		t.Fatalf("in-date printed consent gave level %q, want ok", st.Level)
	}

	// The 2026 regime: valid until cancelled, with a one-time-fee period end.
	feePast := Asset{ID: "a", Consent: Consent{Number: "C2", GrantedOn: NewDate(2026, 2, 1),
		FeePaidUntil: NewDate(2026, 10, 1)}}
	if st := r.ConsentStatusOf(feePast, asOf); st.Regime != ConsentFeePeriod || st.Level != LevelOverdue {
		t.Fatalf("elapsed fee period gave regime %q level %q, want fee-period/overdue", st.Regime, st.Level)
	}

	// Granted, valid until cancelled, no date tracked — not green, not red:
	// explicitly "no renewal date tracked" so a blank cannot read as all-clear.
	untracked := Asset{ID: "a", Consent: Consent{Number: "C3", GrantedOn: NewDate(2026, 2, 1)}}
	st = r.ConsentStatusOf(untracked, asOf)
	if st.Regime != ConsentUntilCancelled || st.Level != LevelNone {
		t.Fatalf("until-cancelled gave regime %q level %q, want until-cancelled/none", st.Regime, st.Level)
	}
	if st.Colour == "green" {
		t.Fatal("an untracked consent must not read as a green all-clear")
	}

	// Both dates present: the sooner one is watched.
	both := Asset{ID: "a", Consent: Consent{GrantedOn: NewDate(2024, 1, 1),
		PrintedValidUntil: NewDate(2028, 1, 1), FeePaidUntil: NewDate(2027, 1, 1)}}
	if st := r.ConsentStatusOf(both, asOf); !st.TrackedDate.Equal(NewDate(2027, 1, 1)) {
		t.Fatalf("with both dates, watched %s, want the sooner 2027-01-01", st.TrackedDate)
	}
}
