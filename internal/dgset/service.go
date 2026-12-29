package dgset

import "fmt"

// A diesel-generator service falls due on two clocks at once: so many running
// hours since the last service, OR so many months, whichever comes first. A
// tool that watched only the calendar would call a set "serviced recently"
// while it quietly ran past its hours interval, and a tool that watched only
// the hours would miss a set that sat idle for a year. This computes both and
// takes the worse — and where an axis cannot be judged (no service on record,
// or no hour reading), it says so rather than reading as "fine".

// HoursStatus is the running-hours side of a service verdict.
type HoursStatus struct {
	Tracked   bool   `json:"tracked"`
	DueAtHour int    `json:"dueAtHour"`
	HoursLeft int    `json:"hoursLeft"`
	Level     Level  `json:"level"`
	Label     string `json:"label"`
	Colour    string `json:"colour"`
}

// ServiceDue is the whole service verdict for one set as of a day.
type ServiceDue struct {
	Config       ServiceConfig `json:"config"`
	CurrentHours int           `json:"currentHours"`
	Hours        HoursStatus   `json:"hours"`
	DueOn        Date          `json:"dueOn"`
	OnDate       Status        `json:"onDate"`

	Level  Level  `json:"level"`
	Label  string `json:"label"`
	Colour string `json:"colour"`
	// Basis names the clock that drives the verdict, so the operator knows
	// whether it is the hours or the calendar that is due.
	Basis string `json:"basis"`
}

// ServiceDueOf works out the service standing of one set.
func (r *Register) ServiceDueOf(a Asset, u Usage, asOf Date) ServiceDue {
	cfg := r.EffectiveService(a)
	out := ServiceDue{Config: cfg, CurrentHours: u.CurrentHours}

	// ---- running-hours axis ----
	switch {
	case !u.HasReadings:
		out.Hours = HoursStatus{Level: LevelUnknown, Label: "no hour reading logged", Colour: "amber"}
	case u.MeterWentBack:
		out.Hours = HoursStatus{Tracked: true, Level: LevelUnknown,
			Label: "hour meter not reliable — " + u.MeterNote, Colour: "amber"}
	case !u.HasService:
		out.Hours = HoursStatus{Tracked: true, Level: LevelUnknown,
			Label: "no service on record to count hours from", Colour: "amber"}
	default:
		dueAt := u.LastServiceHour + cfg.IntervalHours
		left := dueAt - u.CurrentHours
		out.Hours = HoursStatus{Tracked: true, DueAtHour: dueAt, HoursLeft: left}
		switch {
		case left < 0:
			out.Hours.Level, out.Hours.Colour = LevelOverdue, "red"
			out.Hours.Label = fmt.Sprintf("overdue by %s", plural(-left, "running hour", "running hours"))
		case left <= cfg.NoticeHours:
			out.Hours.Level, out.Hours.Colour = LevelWarn, "amber"
			out.Hours.Label = fmt.Sprintf("%s left", plural(left, "running hour", "running hours"))
		default:
			out.Hours.Level, out.Hours.Colour = LevelOK, "green"
			out.Hours.Label = fmt.Sprintf("%s left", plural(left, "running hour", "running hours"))
		}
	}

	// ---- calendar axis ----
	// The by-date clock runs from the last service, or, for a set never yet
	// serviced in the record, from its commissioning date. With neither, the
	// calendar cannot be judged.
	var from Date
	if u.HasService {
		from = u.LastServiceOn
	} else {
		from = a.CommissionedOn
	}
	if from.Zero() {
		out.DueOn = Date{}
		out.OnDate = Status{Level: LevelUnknown, Label: "no service or commissioning date to count from", Colour: "amber"}
	} else {
		out.DueOn = AddMonths(from, cfg.IntervalMonths)
		out.OnDate = StatusOf(out.DueOn, asOf, r.Tiers)
	}

	// ---- take the worse, and name which clock it was ----
	out.Level = worseOf(out.Hours.Level, out.OnDate.Level)
	if out.Level == out.Hours.Level && out.Level != out.OnDate.Level {
		out.Basis = "hours"
		out.Label, out.Colour = out.Hours.Label, out.Hours.Colour
	} else if out.Level == out.OnDate.Level && out.Level != out.Hours.Level {
		out.Basis = "date"
		out.Label, out.Colour = out.OnDate.Label, out.OnDate.Colour
	} else {
		out.Basis = "both"
		// Same level on both clocks: show the calendar label unless only the
		// hours side carries one.
		if out.OnDate.Label != "" {
			out.Label, out.Colour = out.OnDate.Label, out.OnDate.Colour
		} else {
			out.Label, out.Colour = out.Hours.Label, out.Hours.Colour
		}
	}
	return out
}
