package dgset

import (
	"fmt"
	"strings"
)

// A StatePollution-Control-Board retrofit direction, held per state. There is
// deliberately no single national rule: the directions differ by state in the
// size band they cover, the vintage they reach and the time they give, and
// several were issued or revised in late 2026. Each rule carries the source it
// came from and the date of the order, and starts life unconfirmed — the owner
// ticks it once they have checked it against the current direction of their own
// board, and until then every verdict it produces is stamped unconfirmed.
type StateRule struct {
	Code  string `json:"code"`
	State string `json:"state"`

	MinKW int `json:"minKW"`
	MaxKW int `json:"maxKW"`

	// AgeYearsTrigger: the duty falls on a set more than this many years old
	// (0 means age is not a gate in this rule).
	AgeYearsTrigger int `json:"ageYearsTrigger"`
	// MadeBeforeDate: the duty falls only on a set made before this date (zero
	// means manufacture date is not a gate in this rule).
	MadeBeforeDate Date `json:"madeBeforeDate"`

	UsefulLifeYears   int `json:"usefulLifeYears"`
	UsefulLifeHours   int `json:"usefulLifeHours"`
	MinCapturePercent int `json:"minCapturePercent"`

	// ComplyWithinDays from OrderDate (0 means no dated deadline is known).
	ComplyWithinDays int  `json:"complyWithinDays"`
	OrderDate        Date `json:"orderDate"`

	Source    string `json:"source"`
	Note      string `json:"note"`
	Confirmed bool   `json:"confirmed"`
}

func (s *StateRule) canonicalise() {
	s.Code = strings.ToUpper(strings.TrimSpace(s.Code))
	s.State = clip(s.State)
	s.Source = clip(s.Source)
	s.Note = clip(s.Note)
	if s.State == "" {
		s.State = StateName(s.Code)
	}
}

func (s *StateRule) clamp() {
	s.MinKW = clampInt(s.MinKW, 0, MaxCapacityKW)
	s.MaxKW = clampInt(s.MaxKW, 0, MaxCapacityKW)
	s.AgeYearsTrigger = clampInt(s.AgeYearsTrigger, 0, 200)
	s.UsefulLifeYears = clampInt(s.UsefulLifeYears, 0, 200)
	s.UsefulLifeHours = clampInt(s.UsefulLifeHours, 0, MaxHourMeter)
	s.MinCapturePercent = clampInt(s.MinCapturePercent, 0, 100)
	s.ComplyWithinDays = clampInt(s.ComplyWithinDays, 0, 36500)
	if !s.OrderDate.Zero() && boundYear(s.OrderDate, "order date") != nil {
		s.OrderDate = Date{}
	}
	if !s.MadeBeforeDate.Zero() && boundYear(s.MadeBeforeDate, "made-before date") != nil {
		s.MadeBeforeDate = Date{}
	}
}

// Validate refuses a bad rule from a form.
func (s StateRule) Validate() error {
	if !knownState(strings.ToUpper(strings.TrimSpace(s.Code))) {
		return fmt.Errorf("%q is not a state code this tool knows", s.Code)
	}
	if s.MinKW < 0 || s.MaxKW < 0 || s.MinKW > MaxCapacityKW || s.MaxKW > MaxCapacityKW {
		return fmt.Errorf("the size band is out of range")
	}
	if s.MaxKW > 0 && s.MinKW > s.MaxKW {
		return fmt.Errorf("the size band's lower limit %d kW is above its upper limit %d kW", s.MinKW, s.MaxKW)
	}
	if s.MinCapturePercent < 0 || s.MinCapturePercent > 100 {
		return fmt.Errorf("the minimum capture must be a percentage")
	}
	if err := boundYear(s.OrderDate, "order date"); err != nil {
		return err
	}
	if err := boundYear(s.MadeBeforeDate, "made-before date"); err != nil {
		return err
	}
	return nil
}

// FindRule returns the loaded rule for a state code, if any.
func (r *Register) FindRule(code string) (StateRule, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, rule := range r.StateRules {
		if rule.Code == code {
			return rule, true
		}
	}
	return StateRule{}, false
}

// PutRule saves a state rule, replacing the one for the same state.
func (r *Register) PutRule(in StateRule) (StateRule, error) {
	in.canonicalise()
	if err := in.Validate(); err != nil {
		return StateRule{}, err
	}
	for i, existing := range r.StateRules {
		if existing.Code == in.Code {
			r.StateRules[i] = in
			return in, nil
		}
	}
	r.StateRules = append(r.StateRules, in)
	return in, nil
}

// RemoveRule drops the rule for a state.
func (r *Register) RemoveRule(code string) bool {
	code = strings.ToUpper(strings.TrimSpace(code))
	for i, rule := range r.StateRules {
		if rule.Code == code {
			r.StateRules = append(r.StateRules[:i], r.StateRules[i+1:]...)
			return true
		}
	}
	return false
}

// AddSeedRule puts one shipped rule on the register, leaving any rule already
// there alone.
func (r *Register) AddSeedRule(code string) (StateRule, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if existing, ok := r.FindRule(code); ok {
		return existing, nil
	}
	for _, seed := range SeedStateRules() {
		if seed.Code == code {
			return r.PutRule(seed)
		}
	}
	return StateRule{}, fmt.Errorf("the tool ships no rule for %q; add it as your own", code)
}

// Retrofit verdict statuses.
const (
	RetrofitRequired   = "required"
	RetrofitSatisfied  = "satisfied"
	RetrofitNotYet     = "not-yet"      // in band but not yet old enough
	RetrofitOutOfScope = "out-of-scope" // size/vintage/useful-life puts it outside this rule
	RetrofitUnknown    = "unknown"      // a fact is missing: no state, no rule, no capacity, no date
)

// RetrofitVerdict is the retrofit standing of one set against one state rule.
// It always carries the rule it was judged against and the inputs it used, and
// is never a bare yes/no.
type RetrofitVerdict struct {
	Status   string `json:"status"`
	Headline string `json:"headline"`
	Reason   string `json:"reason"`
	Colour   string `json:"colour"`

	RuleLoaded bool `json:"ruleLoaded"`
	Confirmed  bool `json:"confirmed"`
	Unverified bool `json:"unverified"`

	CapacityKW       int  `json:"capacityKW"`
	ManufactureDate  Date `json:"manufactureDate"`
	CurrentHours     int  `json:"currentHours"`
	HoursTracked     bool `json:"hoursTracked"`
	AgeYears         int  `json:"ageYears"`
	WithinUsefulLife bool `json:"withinUsefulLife"`

	Deadline       Date   `json:"deadline"`
	DeadlineStatus Status `json:"deadlineStatus"`

	RuleCode          string `json:"ruleCode"`
	RuleState         string `json:"ruleState"`
	RuleSource        string `json:"ruleSource"`
	RuleNote          string `json:"ruleNote"`
	RuleOrderDate     Date   `json:"ruleOrderDate"`
	MinCapturePercent int    `json:"minCapturePercent"`
}

// RetrofitOf judges one set. It reports "unknown — check your board" wherever a
// fact needed to decide is missing, and never a reassuring "not required" in
// place of a missing rule.
func (r *Register) RetrofitOf(a Asset, u Usage, asOf Date) RetrofitVerdict {
	v := RetrofitVerdict{
		Status: RetrofitUnknown, Colour: "amber",
		CapacityKW: a.CapacityKW, ManufactureDate: a.ManufactureDate,
		CurrentHours: u.CurrentHours, HoursTracked: u.HasReadings,
	}

	if a.StateCode == "" {
		v.Headline = "state not set"
		v.Reason = "No state is set for this genset, so no retrofit rule can apply. Set its state."
		return v
	}
	rule, ok := r.FindRule(a.StateCode)
	if !ok {
		v.Headline = "no rule loaded"
		v.Reason = fmt.Sprintf("No retrofit rule is loaded for %s. This is NOT a finding that no duty exists — check your State Pollution Control Board and add the rule.", StateName(a.StateCode))
		return v
	}

	v.RuleLoaded = true
	v.Confirmed = rule.Confirmed
	v.Unverified = !rule.Confirmed
	v.RuleCode, v.RuleState = rule.Code, rule.State
	v.RuleSource, v.RuleNote, v.RuleOrderDate = rule.Source, rule.Note, rule.OrderDate
	v.MinCapturePercent = rule.MinCapturePercent

	if a.CapacityKW <= 0 {
		v.Headline = "capacity not recorded"
		v.Reason = "The genset's rated capacity in kW is not recorded, and the rule's size band cannot be checked without it."
		return v
	}
	if a.ManufactureDate.Zero() {
		v.Headline = "manufacture date not recorded"
		v.Reason = "The genset's manufacture date is not recorded, and its age cannot be checked without it."
		return v
	}

	v.AgeYears = completedYears(a.ManufactureDate, asOf)

	// Size band.
	if a.CapacityKW < rule.MinKW || (rule.MaxKW > 0 && a.CapacityKW > rule.MaxKW) {
		v.Status, v.Colour = RetrofitOutOfScope, "grey"
		v.Headline = "outside this rule's size band"
		v.Reason = fmt.Sprintf("This rule covers %d to %d kW; this set is %d kW. Sets above 800 kW follow separate rules, and new sets up to 800 kW are bound at manufacture by CPCB IV+. Confirm which rule applies.",
			rule.MinKW, rule.MaxKW, a.CapacityKW)
		return v
	}

	// Vintage gate: made-before date.
	if !rule.MadeBeforeDate.Zero() && !a.ManufactureDate.Before(rule.MadeBeforeDate) {
		v.Status, v.Colour = RetrofitOutOfScope, "grey"
		v.Headline = "newer than this rule reaches"
		v.Reason = fmt.Sprintf("This rule reaches sets made before %s; this set was made on %s. A newer set is bound as a new set by CPCB IV+ rather than by a retrofit direction.",
			rule.MadeBeforeDate, a.ManufactureDate)
		return v
	}

	// Useful life. Beyond it, the retrofit directions do not apply — the set is
	// to be replaced or phased out, which is not an all-clear.
	beyondByYears := rule.UsefulLifeYears > 0 && !asOf.Before(AddMonths(a.ManufactureDate, rule.UsefulLifeYears*12))
	beyondByHours := rule.UsefulLifeHours > 0 && u.HasReadings && u.CurrentHours >= rule.UsefulLifeHours
	v.WithinUsefulLife = !(beyondByYears || beyondByHours)
	if beyondByYears || beyondByHours {
		v.Status, v.Colour = RetrofitOutOfScope, "amber"
		v.Headline = "past useful life"
		why := fmt.Sprintf("older than %d years", rule.UsefulLifeYears)
		if beyondByHours {
			why = fmt.Sprintf("over %d running hours", rule.UsefulLifeHours)
		}
		v.Reason = fmt.Sprintf("This set is %s, past the useful life these directions target. A set past useful life is to be replaced or phased out, not retrofitted — confirm the position with your board. This is not a clearance.", why)
		return v
	}

	// Age gate: more than N years old.
	if rule.AgeYearsTrigger > 0 {
		anniversary := AddMonths(a.ManufactureDate, rule.AgeYearsTrigger*12)
		if !asOf.After(anniversary) {
			v.Status, v.Colour = RetrofitNotYet, "green"
			v.Headline = "not yet in scope"
			v.Reason = fmt.Sprintf("This rule applies to sets more than %d years old. This set is %d years old and comes into scope after %s. Re-check it then.",
				rule.AgeYearsTrigger, v.AgeYears, anniversary)
			return v
		}
	}

	// In scope. Has the duty been met?
	switch a.RECDStatus {
	case RECDFitted, RECDConverted, RECDReplaced, RECDExempt:
		v.Status, v.Colour = RetrofitSatisfied, "green"
		v.Headline = recdMetHeadline(a.RECDStatus)
		v.Reason = "The set is recorded as meeting the duty. Keep the proof with the set's papers."
		if a.RECDStatus == RECDFitted && a.RECDCapturePercent > 0 && a.RECDCapturePercent < rule.MinCapturePercent {
			v.Colour = "amber"
			v.Reason = fmt.Sprintf("Recorded RECD capture is %d%%, below the %d%% a certified device must achieve. Confirm the device is certified.",
				a.RECDCapturePercent, rule.MinCapturePercent)
		}
		return v
	default:
		v.Status, v.Colour = RetrofitRequired, "red"
		v.Headline = "retrofit required"
		if !rule.OrderDate.Zero() && rule.ComplyWithinDays > 0 {
			v.Deadline = AddDays(rule.OrderDate, rule.ComplyWithinDays)
			v.DeadlineStatus = StatusOf(v.Deadline, asOf, r.Tiers)
			v.Reason = fmt.Sprintf("In scope and no RECD, conversion or replacement is recorded. Fit a certified RECD (min %d%% capture) by %s.",
				rule.MinCapturePercent, v.Deadline)
		} else {
			v.Reason = fmt.Sprintf("In scope and no RECD, conversion or replacement is recorded. Fit a certified RECD (min %d%% capture). No compliance deadline is loaded — check the window in your board's order.",
				rule.MinCapturePercent)
		}
		return v
	}
}

func recdMetHeadline(status string) string {
	switch status {
	case RECDFitted:
		return "RECD fitted"
	case RECDConverted:
		return "converted to gas / dual fuel"
	case RECDReplaced:
		return "set replaced with a compliant one"
	case RECDExempt:
		return "documented exemption held"
	default:
		return "duty met"
	}
}

// completedYears counts whole years from a to b.
func completedYears(a, b Date) int {
	if a.Zero() || b.Zero() || b.Before(a) {
		return 0
	}
	y := b.Year - a.Year
	if int(b.Month) < int(a.Month) || (b.Month == a.Month && b.Day < a.Day) {
		y--
	}
	if y < 0 {
		y = 0
	}
	return y
}
