package dgset

import (
	"fmt"
	"sort"
)

// Level is how close one dated obligation is to lapsing. The live levels
// escalate: ok, notice, warn, urgent, overdue. Unknown is a date nobody
// recorded — it is never treated as "fine", because a date that was never
// typed in cannot be relied on. None is for an obligation that genuinely does
// not run on a date (a Consent to Operate under the 2026 "until cancelled"
// regime with no fee period recorded).
type Level string

const (
	LevelNone    Level = "none"
	LevelUnknown Level = "unknown"
	LevelOK      Level = "ok"
	LevelNotice  Level = "notice"
	LevelWarn    Level = "warn"
	LevelUrgent  Level = "urgent"
	LevelOverdue Level = "overdue"
)

// Tiers are the escalating reminder thresholds in days before a date. The
// owner sets their own; the defaults are 90, 30 and 7.
type Tiers struct {
	NoticeDays int `json:"noticeDays"`
	WarnDays   int `json:"warnDays"`
	UrgentDays int `json:"urgentDays"`
}

// DefaultTiers is 90, 30 and 7 days.
func DefaultTiers() Tiers {
	return Tiers{NoticeDays: DefaultNoticeDays, WarnDays: DefaultWarnDays, UrgentDays: DefaultUrgentDays}
}

// Validate rejects a tier set that cannot mean anything.
func (t Tiers) Validate() error {
	for _, n := range []struct {
		label string
		days  int
	}{
		{"first reminder", t.NoticeDays},
		{"second reminder", t.WarnDays},
		{"final reminder", t.UrgentDays},
	} {
		if n.days < 0 {
			return fmt.Errorf("the %s cannot be a negative number of days", n.label)
		}
		if n.days > MaxTierDays {
			return fmt.Errorf("the %s at %d days is further ahead than this tool will look (%d days)", n.label, n.days, MaxTierDays)
		}
	}
	return nil
}

// Normalise sorts the three tiers so the earliest reminder is always the
// widest, and clips them into range. An owner who types 7, 30, 90 in reading
// order meant the same thing as 90, 30, 7, and a board that silently never
// fired because of it would be the worst kind of bug.
func (t Tiers) Normalise() Tiers {
	days := []int{t.NoticeDays, t.WarnDays, t.UrgentDays}
	for i := range days {
		if days[i] < 0 {
			days[i] = 0
		}
		if days[i] > MaxTierDays {
			days[i] = MaxTierDays
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	return Tiers{NoticeDays: days[0], WarnDays: days[1], UrgentDays: days[2]}
}

// Days lists the tiers widest-first, for the interface.
func (t Tiers) Days() []int {
	n := t.Normalise()
	return []int{n.NoticeDays, n.WarnDays, n.UrgentDays}
}

// Status is the verdict on one date as of a given day.
type Status struct {
	Level    Level  `json:"level"`
	DaysLeft int    `json:"daysLeft"`
	Label    string `json:"label"`
	Colour   string `json:"colour"`
}

// StatusOf is the whole dated-alert rule, and the only place it is written.
//
// A thing is valid through the whole of its date — a consent "valid until 31
// December" is good on the 31st — so the date itself is nought days left and
// inside the final reminder tier, not overdue. It becomes overdue the next day.
// The tiers are inclusive at their boundary.
func StatusOf(on Date, asOf Date, tiers Tiers) Status {
	if on.Zero() {
		return Status{Level: LevelUnknown, Label: "no date recorded", Colour: "amber"}
	}
	t := tiers.Normalise()
	left := DaysBetween(asOf, on)
	switch {
	case left < 0:
		return Status{Level: LevelOverdue, DaysLeft: left,
			Label: fmt.Sprintf("overdue by %s", plural(-left, "day", "days")), Colour: "red"}
	case left <= t.UrgentDays:
		return Status{Level: LevelUrgent, DaysLeft: left, Label: daysLeftLabel(left), Colour: "red"}
	case left <= t.WarnDays:
		return Status{Level: LevelWarn, DaysLeft: left, Label: daysLeftLabel(left), Colour: "amber"}
	case left <= t.NoticeDays:
		return Status{Level: LevelNotice, DaysLeft: left, Label: daysLeftLabel(left), Colour: "amber"}
	default:
		return Status{Level: LevelOK, DaysLeft: left, Label: daysLeftLabel(left), Colour: "green"}
	}
}

func daysLeftLabel(days int) string {
	if days == 0 {
		return "due today"
	}
	return plural(days, "day", "days") + " left"
}

// rank orders a board worst-first.
func (l Level) rank() int {
	switch l {
	case LevelOverdue:
		return 0
	case LevelUrgent:
		return 1
	case LevelWarn:
		return 2
	case LevelUnknown:
		return 3
	case LevelNotice:
		return 4
	case LevelOK:
		return 5
	case LevelNone:
		return 6
	default:
		return 7
	}
}

// worseOf returns the more serious of two levels.
func worseOf(a, b Level) Level {
	if a.rank() <= b.rank() {
		return a
	}
	return b
}

// NeedsAction reports whether a level is one the operator has to do something
// about.
func (l Level) NeedsAction() bool {
	switch l {
	case LevelNotice, LevelWarn, LevelUrgent, LevelOverdue, LevelUnknown:
		return true
	default:
		return false
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
