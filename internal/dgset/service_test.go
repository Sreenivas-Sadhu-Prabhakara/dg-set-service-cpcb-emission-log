package dgset

import (
	"testing"
	"time"
)

// MISLEADING WAY #3: a service falls due on hours OR months, whichever first.
// Watching one clock while the other has run out is the dangerous miss.
func TestServiceTakesTheWorseClock(t *testing.T) {
	r := New() // defaults: 500 hours, 12 months, 50-hour notice
	asOf := NewDate(2026, time.December, 1)
	a := Asset{ID: "dg-1"}

	// Hours overdue, calendar fine: serviced last month, but it has clocked
	// past its hours interval since.
	u := Usage{HasReadings: true, CurrentHours: 1600, HasService: true,
		LastServiceHour: 1000, LastServiceOn: NewDate(2026, 11, 1)}
	sd := r.ServiceDueOf(a, u, asOf)
	if sd.Level != LevelOverdue || sd.Basis != "hours" {
		t.Fatalf("hours overdue gave level %q basis %q, want overdue/hours", sd.Level, sd.Basis)
	}

	// Calendar overdue, hours fine: serviced two years ago, barely run since.
	u = Usage{HasReadings: true, CurrentHours: 1100, HasService: true,
		LastServiceHour: 1000, LastServiceOn: NewDate(2024, 6, 1)}
	sd = r.ServiceDueOf(a, u, asOf)
	if sd.Level != LevelOverdue || sd.Basis != "date" {
		t.Fatalf("calendar overdue gave level %q basis %q, want overdue/date", sd.Level, sd.Basis)
	}
}

func TestServiceUnknownWhenNoServiceOrReading(t *testing.T) {
	r := New()
	asOf := NewDate(2026, time.December, 1)

	// Readings exist but no service was ever logged, and no commissioning date:
	// neither clock can be judged — amber unknown, never "ok".
	u := Usage{HasReadings: true, CurrentHours: 2000}
	sd := r.ServiceDueOf(Asset{ID: "dg-1"}, u, asOf)
	if sd.Level != LevelUnknown {
		t.Fatalf("no service, no commissioning gave level %q, want unknown", sd.Level)
	}
	if sd.Level == LevelOK {
		t.Fatal("a genset with no service record must not read as serviced")
	}

	// No hour reading at all: the hours clock is unknown even if the calendar
	// is fine.
	u = Usage{HasReadings: false}
	a := Asset{ID: "dg-1", CommissionedOn: NewDate(2026, 11, 1)}
	sd = r.ServiceDueOf(a, u, asOf)
	if sd.Hours.Level != LevelUnknown {
		t.Fatalf("no readings gave hours level %q, want unknown", sd.Hours.Level)
	}
}

func TestServiceMeterUnreliableBlocksHours(t *testing.T) {
	r := New()
	asOf := NewDate(2026, time.December, 1)
	u := Usage{HasReadings: true, CurrentHours: 800, HasService: true,
		LastServiceHour: 1000, LastServiceOn: NewDate(2026, 11, 1),
		MeterWentBack: true, MeterNote: "entry #3 reads 800, below the 1000 before it"}
	sd := r.ServiceDueOf(Asset{ID: "dg-1"}, u, asOf)
	if sd.Hours.Level != LevelUnknown {
		t.Fatalf("an unreliable meter gave hours level %q, want unknown", sd.Hours.Level)
	}
}
