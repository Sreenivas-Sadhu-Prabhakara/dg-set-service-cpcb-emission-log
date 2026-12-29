package dgset

import (
	"testing"
	"time"
)

func TestPutAssetValidation(t *testing.T) {
	r := New()
	if _, err := r.PutAsset(Asset{ID: ""}); err == nil {
		t.Error("an asset with no id should be refused")
	}
	if _, err := r.PutAsset(Asset{ID: "DG 1"}); err == nil {
		t.Error("an id with a space should be refused")
	}
	if _, err := r.PutAsset(Asset{ID: "dg-1", StateCode: "ZZ"}); err == nil {
		t.Error("an unknown state code should be refused")
	}
	if _, err := r.PutAsset(Asset{ID: "dg-1", ManufactureDate: NewDate(2026, 6, 1), CommissionedOn: NewDate(2026, 1, 1)}); err == nil {
		t.Error("commissioned before manufactured should be refused")
	}
	saved, err := r.PutAsset(Asset{ID: "DG-1", CapacityKW: 400, StateCode: "mh"})
	if err != nil {
		t.Fatalf("a good asset was refused: %v", err)
	}
	if saved.ID != "dg-1" || saved.StateCode != "MH" {
		t.Fatalf("id/state not canonicalised: %+v", saved)
	}
	if saved.RECDStatus != RECDUnknown {
		t.Fatalf("RECD status defaulted to %q, want unknown", saved.RECDStatus)
	}
}

func TestRemoveAssetWithHistoryRefused(t *testing.T) {
	r := New()
	if _, err := r.PutAsset(Asset{ID: "dg-1"}); err != nil {
		t.Fatal(err)
	}
	// No history yet: removable.
	if err := r.RemoveAsset("dg-1"); err != nil {
		t.Fatalf("a set with no log should be removable: %v", err)
	}

	if _, err := r.PutAsset(Asset{ID: "dg-2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AppendEntry(LogEntry{AssetID: "dg-2", Type: EntryReading, EventDate: NewDate(2026, 1, 1), HourMeter: 100}, stamp); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveAsset("dg-2"); err == nil {
		t.Fatal("a set with running-hour history must not be removable")
	}
}

func TestNormaliseDropsDuplicatesAndClamps(t *testing.T) {
	r := New()
	r.Assets = []Asset{
		{ID: "dg-1", CapacityKW: 999999999},
		{ID: "dg-1", CapacityKW: 100}, // duplicate id
		{ID: ""},                      // no id
	}
	r.Normalise()
	if len(r.Assets) != 1 {
		t.Fatalf("after normalise %d assets, want 1", len(r.Assets))
	}
	if r.Assets[0].CapacityKW != MaxCapacityKW {
		t.Fatalf("capacity not clamped: %d", r.Assets[0].CapacityKW)
	}
}

func TestEffectiveServiceFallsBackToDefaults(t *testing.T) {
	r := New()
	r.ServiceDefaults = ServiceConfig{IntervalHours: 500, IntervalMonths: 12, NoticeHours: 50}
	// A set that overrides only the hours interval keeps the default months.
	got := r.EffectiveService(Asset{ID: "dg-1", Service: ServiceConfig{IntervalHours: 250}})
	if got.IntervalHours != 250 || got.IntervalMonths != 12 || got.NoticeHours != 50 {
		t.Fatalf("effective service %+v, want hours 250, months 12, notice 50", got)
	}
}

func TestSeedRulesAreSourcedAndUnconfirmed(t *testing.T) {
	for _, rule := range SeedStateRules() {
		if rule.Source == "" {
			t.Errorf("seed rule %s ships without a source", rule.Code)
		}
		if rule.Confirmed {
			t.Errorf("seed rule %s ships marked confirmed; it must start unconfirmed", rule.Code)
		}
		if !knownState(rule.Code) {
			t.Errorf("seed rule %s is for an unknown state code", rule.Code)
		}
	}
	// AddSeedRule is idempotent and only ships what it has.
	r := New()
	if _, err := r.AddSeedRule("MH"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddSeedRule("MH"); err != nil {
		t.Fatal("adding the same seed twice should be a no-op, not an error")
	}
	if len(r.StateRules) != 1 {
		t.Fatalf("seed added twice gave %d rules, want 1", len(r.StateRules))
	}
	if _, err := r.AddSeedRule("TN"); err == nil {
		t.Fatal("a state with no shipped seed should report that, not invent one")
	}
}

func TestAddMonthsUsedByService(t *testing.T) {
	// Guard the leap/clamp behaviour the service-by-date clock leans on.
	if got := AddMonths(NewDate(2027, time.January, 31), 1); !got.Equal(NewDate(2027, time.February, 28)) {
		t.Fatalf("31 Jan + 1 month = %s, want 28 Feb 2027", got)
	}
	if got := AddMonths(NewDate(2028, time.January, 31), 1); !got.Equal(NewDate(2028, time.February, 29)) {
		t.Fatalf("31 Jan 2028 + 1 month = %s, want 29 Feb (leap year)", got)
	}
}
