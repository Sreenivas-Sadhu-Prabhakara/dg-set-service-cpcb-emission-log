package dgset

import (
	"encoding/json"
	"testing"
	"time"
)

func regWithAsset(id string) *Register {
	r := New()
	r.Assets = []Asset{{ID: id}}
	return r
}

const stamp = "2026-12-01T10:00:00Z"

func mustAppend(t *testing.T, r *Register, e LogEntry) LogEntry {
	t.Helper()
	saved, err := r.AppendEntry(e, stamp)
	if err != nil {
		t.Fatalf("AppendEntry(%+v): %v", e, err)
	}
	return saved
}

// MISLEADING WAY #4: current hours come from replaying the log, so an entry
// typed out of order, and a correction entered late, must give the same answer
// as if everything were in order.
func TestReplayOrderIndependence(t *testing.T) {
	r := regWithAsset("dg-1")
	// Append in a jumbled event-date order.
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 3, 1), HourMeter: 300})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 100})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 2, 1), HourMeter: 200})
	u := r.UsageOf("dg-1")
	if u.CurrentHours != 300 {
		t.Fatalf("current hours %d, want 300 (the latest event date), not append order", u.CurrentHours)
	}
	if !u.LastReadingOn.Equal(NewDate(2026, 3, 1)) {
		t.Fatalf("last reading on %s, want 2026-03-01", u.LastReadingOn)
	}
}

func TestCorrectionSupersedes(t *testing.T) {
	r := regWithAsset("dg-1")
	first := mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1000})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 2, 1), HourMeter: 1100})
	// The first reading was a typo; correct it (it should have read 1050). The
	// correction carries the first entry's own event date.
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1050, Supersedes: first.Seq})

	u := r.UsageOf("dg-1")
	if u.CurrentHours != 1100 {
		t.Fatalf("current hours %d, want 1100", u.CurrentHours)
	}
	eff := r.effectiveEntries("dg-1")
	if len(eff) != 2 {
		t.Fatalf("effective entries %d, want 2 (the superseded one dropped)", len(eff))
	}
	if eff[0].HourMeter != 1050 {
		t.Fatalf("earliest effective reading %d, want the corrected 1050", eff[0].HourMeter)
	}

	// Correcting an already-corrected entry is refused.
	if _, err := r.AppendEntry(LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1060, Supersedes: first.Seq}, stamp); err == nil {
		t.Fatal("correcting an already-superseded entry should be refused")
	}
}

// A correction recorded out of order must give the same totals as one recorded
// in order (MSME-332's bug).
func TestCorrectionLateGivesSameResult(t *testing.T) {
	inOrder := regWithAsset("dg-1")
	e1 := mustAppend(t, inOrder, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1000})
	mustAppend(t, inOrder, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1050, Supersedes: e1.Seq})
	mustAppend(t, inOrder, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 2, 1), HourMeter: 1100})

	late := regWithAsset("dg-1")
	l1 := mustAppend(t, late, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1000})
	mustAppend(t, late, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 2, 1), HourMeter: 1100})
	mustAppend(t, late, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1050, Supersedes: l1.Seq})

	a, b := inOrder.UsageOf("dg-1"), late.UsageOf("dg-1")
	if a.CurrentHours != b.CurrentHours || a.TotalFuelCentiL != b.TotalFuelCentiL {
		t.Fatalf("order changed the result: in-order %+v, late %+v", a, b)
	}
}

func TestMeterWentBackFlagged(t *testing.T) {
	r := regWithAsset("dg-1")
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1000})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 2, 1), HourMeter: 800})
	u := r.UsageOf("dg-1")
	if !u.MeterWentBack {
		t.Fatal("a later reading below an earlier one must be flagged, not averaged away")
	}
}

func TestServiceEntryDrivesLastService(t *testing.T) {
	r := regWithAsset("dg-1")
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 400})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryService, EventDate: NewDate(2026, 2, 1), HourMeter: 500, ServiceType: "oil change"})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 3, 1), HourMeter: 650})
	u := r.UsageOf("dg-1")
	if !u.HasService || u.LastServiceHour != 500 || !u.LastServiceOn.Equal(NewDate(2026, 2, 1)) {
		t.Fatalf("last service not read correctly: %+v", u)
	}
	if u.CurrentHours != 650 {
		t.Fatalf("current hours %d, want 650", u.CurrentHours)
	}
}

func TestAppendRejectsBadEntries(t *testing.T) {
	r := regWithAsset("dg-1")
	bad := []LogEntry{
		{AssetID: "nope", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1},  // unknown asset
		{AssetID: "dg-1", Type: "nonsense", EventDate: NewDate(2026, 1, 1), HourMeter: 1},    // bad type
		{AssetID: "dg-1", Type: EntryReading, HourMeter: 1},                                  // no event date
		{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: -5}, // negative
	}
	for i, e := range bad {
		if _, err := r.AppendEntry(e, stamp); err == nil {
			t.Errorf("bad entry %d was accepted", i)
		}
	}
}

// TRAP 5 / 13: the hash chain is tamper-evident, proven by mutating a
// serialised entry and verifying the chain names the broken index.
func TestHashChainDetectsTampering(t *testing.T) {
	r := regWithAsset("dg-1")
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1000})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryService, EventDate: NewDate(2026, 2, 1), HourMeter: 1200})
	mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 3, 1), HourMeter: 1400})

	if ok, _, _ := r.VerifyChain(); !ok {
		t.Fatal("a freshly built chain must verify")
	}

	// Round-trip through JSON, as a hand-edited data file would, then alter the
	// middle entry's hour meter — the regulator-reconciled figure.
	raw, _ := json.Marshal(r)
	var tampered Register
	if err := json.Unmarshal(raw, &tampered); err != nil {
		t.Fatal(err)
	}
	target := tampered.Log[1].Seq
	tampered.Log[1].HourMeter = 9999

	ok, broken, reason := tampered.VerifyChain()
	if ok {
		t.Fatal("a tampered entry must break the chain")
	}
	if broken != target {
		t.Fatalf("chain broke at #%d, want the tampered #%d (reason: %s)", broken, target, reason)
	}
}

func TestChainTimestampDistinctFromEventDate(t *testing.T) {
	r := regWithAsset("dg-1")
	e := mustAppend(t, r, LogEntry{AssetID: "dg-1", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 1000})
	if e.RecordedAt != stamp {
		t.Fatalf("recordedAt %q, want the tool clock %q", e.RecordedAt, stamp)
	}
	if e.EventDate.Equal(Date{}) {
		t.Fatal("event date lost")
	}
	_ = time.Now
}
