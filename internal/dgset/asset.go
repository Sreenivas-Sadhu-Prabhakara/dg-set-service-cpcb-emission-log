package dgset

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Asset is one diesel generator set. The tool tracks, per set, its running
// hours (from the append-only log), its service schedule, its emission-norm
// and RECD retrofit standing, and the State Pollution Control Board Consent to
// Operate the site runs under.
//
// No document is ever uploaded or stored. DocRef and the consent's DocRef hold
// a path or a note in the owner's own words to where the paper is kept; the
// tool neither reads nor copies it.
type Asset struct {
	ID    string `json:"id"` // a short slug, unique across the fleet
	Site  string `json:"site"`
	Make  string `json:"make"`
	Model string `json:"model"`
	// Serial is the engine or set serial number — a business identifier, kept
	// local and never written into a log line or an export filename.
	Serial string `json:"serial"`

	// CapacityKW is the rated electrical output in kilowatts, the figure the
	// CPCB/SPCB size bands are written in. Zero means not yet recorded.
	CapacityKW      int  `json:"capacityKW"`
	ManufactureDate Date `json:"manufactureDate"`
	CommissionedOn  Date `json:"commissionedOn"`

	// StateCode selects which retrofit rule applies. Empty means no state set,
	// which the retrofit verdict reports as "check your board", never as "no
	// duty".
	StateCode    string `json:"stateCode"`
	EmissionNorm string `json:"emissionNorm"`

	RECDStatus         string `json:"recdStatus"`
	RECDFittedOn       Date   `json:"recdFittedOn"`
	RECDCapturePercent int    `json:"recdCapturePercent"`

	Service ServiceConfig `json:"service"`
	Consent Consent       `json:"consent"`

	DocRef string `json:"docRef"`
	Notes  string `json:"notes"`
}

// ServiceConfig is a set's service schedule: service due every so many running
// hours OR every so many months, whichever falls first, with a running-hour
// notice window. An interval of zero on both axes means "use the fleet
// default". These are an operational convention — your engine maker sets the
// real schedule.
type ServiceConfig struct {
	IntervalHours  int `json:"intervalHours"`
	IntervalMonths int `json:"intervalMonths"`
	NoticeHours    int `json:"noticeHours"`
}

// DefaultServiceConfig is the shipped convention, used when a set names no
// schedule of its own.
func DefaultServiceConfig() ServiceConfig {
	return ServiceConfig{
		IntervalHours:  DefaultServiceIntervalHours,
		IntervalMonths: DefaultServiceIntervalMonths,
		NoticeHours:    DefaultServiceNoticeHours,
	}
}

// Consent is the SPCB Consent to Operate the site runs under.
//
// Under the Consent Guidelines as amended by G.S.R. 63(E) of 23 January 2026,
// a Consent to Operate once granted stays valid until it is cancelled, and the
// State may take a one-time fee covering 5 to 25 years, which falls due again
// when that period ends. Consents already issued often still print a fixed
// validity date. The tool therefore keeps three separate dates and never
// assumes which regime a given consent is under.
type Consent struct {
	Number    string `json:"number"`
	Authority string `json:"authority"`
	GrantedOn Date   `json:"grantedOn"`
	// PrintedValidUntil is the fixed validity date printed on an older consent,
	// if it carries one.
	PrintedValidUntil Date `json:"printedValidUntil"`
	// FeePaidUntil is the end of the period the one-time consent fee covers,
	// under the 2026 regime.
	FeePaidUntil Date   `json:"feePaidUntil"`
	DocRef       string `json:"docRef"`
}

// Fleet is who the register belongs to. Shown back to the owner only; nothing
// about it leaves the machine.
type Fleet struct {
	Name     string `json:"name"`
	Locality string `json:"locality"`
	Note     string `json:"note"`
}

// Register is the whole data file.
type Register struct {
	Fleet           Fleet         `json:"fleet"`
	Tiers           Tiers         `json:"tiers"`
	ServiceDefaults ServiceConfig `json:"serviceDefaults"`
	StateRules      []StateRule   `json:"stateRules"`
	Assets          []Asset       `json:"assets"`
	Log             []LogEntry    `json:"log"`
	// NextSeq is the next log sequence number to hand out. It only ever rises,
	// so a sequence number is never reused even after a correction.
	NextSeq int `json:"nextSeq"`
}

// New starts an empty register with the default tiers and service schedule.
// No state rules and no example assets are seeded: the owner adds the rules for
// the states they operate in (the shipped set is offered explicitly), so an
// unsourced figure can never masquerade as the owner's own.
func New() *Register {
	return &Register{
		Tiers:           DefaultTiers(),
		ServiceDefaults: DefaultServiceConfig(),
		StateRules:      []StateRule{},
		Assets:          []Asset{},
		Log:             []LogEntry{},
		NextSeq:         1,
	}
}

// EffectiveService resolves a set's schedule, falling back to the fleet
// default on an axis the set leaves at zero.
func (r *Register) EffectiveService(a Asset) ServiceConfig {
	out := a.Service
	if out.IntervalHours <= 0 {
		out.IntervalHours = r.ServiceDefaults.IntervalHours
	}
	if out.IntervalMonths <= 0 {
		out.IntervalMonths = r.ServiceDefaults.IntervalMonths
	}
	if out.NoticeHours <= 0 {
		out.NoticeHours = r.ServiceDefaults.NoticeHours
	}
	return out
}

// Normalise tidies a register loaded from disk: repairs the tiers and
// defaults, clips text, drops an asset with no id or a duplicate id, and
// clamps every figure into range. A data file edited by hand is still a data
// file and the tool has to cope with one.
func (r *Register) Normalise() {
	r.Tiers = r.Tiers.Normalise()
	r.ServiceDefaults = clampService(r.ServiceDefaults, DefaultServiceConfig())
	r.Fleet.Name = clip(r.Fleet.Name)
	r.Fleet.Locality = clip(r.Fleet.Locality)
	r.Fleet.Note = clip(r.Fleet.Note)

	rules := make([]StateRule, 0, len(r.StateRules))
	seenRule := map[string]bool{}
	for _, rule := range r.StateRules {
		rule.canonicalise()
		rule.clamp()
		if rule.Code == "" || seenRule[rule.Code] {
			continue
		}
		seenRule[rule.Code] = true
		rules = append(rules, rule)
	}
	r.StateRules = rules

	kept := make([]Asset, 0, len(r.Assets))
	seen := map[string]bool{}
	for _, a := range r.Assets {
		a.canonicalise()
		a.clamp()
		if a.ID == "" || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		kept = append(kept, a)
		if len(kept) >= MaxAssets {
			break
		}
	}
	r.Assets = kept
	r.sortAssets()

	// The log is append-only and sequence numbers are its spine. Repair a file
	// whose NextSeq trails the entries it holds, so a hand-edited file cannot
	// hand out a sequence number already in use.
	for _, e := range r.Log {
		if e.Seq >= r.NextSeq {
			r.NextSeq = e.Seq + 1
		}
	}
	if r.NextSeq < 1 {
		r.NextSeq = 1
	}
	sort.SliceStable(r.Log, func(i, j int) bool { return r.Log[i].Seq < r.Log[j].Seq })
	if len(r.Log) > MaxLogEntries {
		r.Log = r.Log[len(r.Log)-MaxLogEntries:]
	}
}

func (a *Asset) canonicalise() {
	a.ID = slugify(a.ID)
	a.Site = clip(a.Site)
	a.Make = clip(a.Make)
	a.Model = clip(a.Model)
	a.Serial = clip(a.Serial)
	a.StateCode = strings.ToUpper(strings.TrimSpace(a.StateCode))
	a.EmissionNorm = strings.TrimSpace(a.EmissionNorm)
	a.RECDStatus = strings.ToLower(strings.TrimSpace(a.RECDStatus))
	if a.RECDStatus == "" {
		a.RECDStatus = RECDUnknown
	}
	a.DocRef = clip(a.DocRef)
	a.Notes = clip(a.Notes)
	a.Consent.Number = clip(a.Consent.Number)
	a.Consent.Authority = clip(a.Consent.Authority)
	a.Consent.DocRef = clip(a.Consent.DocRef)
}

func (a *Asset) clamp() {
	a.CapacityKW = clampInt(a.CapacityKW, 0, MaxCapacityKW)
	a.RECDCapturePercent = clampInt(a.RECDCapturePercent, 0, MaxPercent)
	a.Service = clampService(a.Service, ServiceConfig{}) // zero stays zero: "use default"
	if !ValidRECDStatus(a.RECDStatus) {
		a.RECDStatus = RECDUnknown
	}
	if !ValidEmissionNorm(a.EmissionNorm) {
		a.EmissionNorm = ""
	}
	if !knownState(a.StateCode) {
		a.StateCode = ""
	}
	for _, d := range []*Date{&a.ManufactureDate, &a.CommissionedOn, &a.RECDFittedOn,
		&a.Consent.GrantedOn, &a.Consent.PrintedValidUntil, &a.Consent.FeePaidUntil} {
		if !d.Zero() && boundYear(*d, "date") != nil {
			*d = Date{}
		}
	}
}

// Validate refuses a bad asset from a form rather than repairing it, so the
// owner is told what is wrong instead of quietly overruled.
func (a Asset) Validate() error {
	if _, err := ParseSlug(a.ID, "genset"); err != nil {
		return err
	}
	if a.CapacityKW < 0 || a.CapacityKW > MaxCapacityKW {
		return fmt.Errorf("a capacity of %d kW is not one this tool will take: use 0 to %d", a.CapacityKW, MaxCapacityKW)
	}
	if a.StateCode != "" && !knownState(a.StateCode) {
		return fmt.Errorf("%q is not a state code this tool knows", a.StateCode)
	}
	if !ValidEmissionNorm(a.EmissionNorm) {
		return fmt.Errorf("%q is not an emission norm this tool knows", a.EmissionNorm)
	}
	if !ValidRECDStatus(a.RECDStatus) {
		return fmt.Errorf("%q is not an RECD status this tool knows", a.RECDStatus)
	}
	if a.RECDCapturePercent < 0 || a.RECDCapturePercent > 100 {
		return fmt.Errorf("a capture of %d%% is not a percentage", a.RECDCapturePercent)
	}
	for _, c := range []struct {
		d    Date
		what string
	}{
		{a.ManufactureDate, "manufacture date"}, {a.CommissionedOn, "commissioning date"},
		{a.RECDFittedOn, "RECD fitted date"}, {a.Consent.GrantedOn, "consent granted date"},
		{a.Consent.PrintedValidUntil, "consent validity date"}, {a.Consent.FeePaidUntil, "consent fee-paid-until date"},
	} {
		if err := boundYear(c.d, c.what); err != nil {
			return err
		}
	}
	if !a.ManufactureDate.Zero() && !a.CommissionedOn.Zero() && a.CommissionedOn.Before(a.ManufactureDate) {
		return fmt.Errorf("the genset cannot be commissioned on %s, before it was made on %s", a.CommissionedOn, a.ManufactureDate)
	}
	if !a.Consent.GrantedOn.Zero() {
		for _, c := range []struct {
			d    Date
			what string
		}{{a.Consent.PrintedValidUntil, "printed validity"}, {a.Consent.FeePaidUntil, "fee-paid-until"}} {
			if !c.d.Zero() && c.d.Before(a.Consent.GrantedOn) {
				return fmt.Errorf("the consent %s %s cannot be before it was granted on %s", c.what, c.d, a.Consent.GrantedOn)
			}
		}
	}
	if err := validateServiceCaps(a.Service); err != nil {
		return err
	}
	return nil
}

func validateServiceCaps(s ServiceConfig) error {
	if s.IntervalHours < 0 || s.IntervalHours > MaxIntervalHours {
		return fmt.Errorf("a service interval of %d hours is out of range (0 to %d)", s.IntervalHours, MaxIntervalHours)
	}
	if s.IntervalMonths < 0 || s.IntervalMonths > MaxIntervalMo {
		return fmt.Errorf("a service interval of %d months is out of range (0 to %d)", s.IntervalMonths, MaxIntervalMo)
	}
	if s.NoticeHours < 0 || s.NoticeHours > MaxIntervalHours {
		return fmt.Errorf("a service notice of %d hours is out of range", s.NoticeHours)
	}
	return nil
}

// PutAsset saves an asset, replacing the one with the same id. It validates
// first, so a rejected edit changes nothing.
func (r *Register) PutAsset(in Asset) (Asset, error) {
	in.canonicalise()
	if err := in.Validate(); err != nil {
		return Asset{}, err
	}
	for i, existing := range r.Assets {
		if existing.ID == in.ID {
			r.Assets[i] = in
			r.sortAssets()
			return in, nil
		}
	}
	if len(r.Assets) >= MaxAssets {
		return Asset{}, fmt.Errorf("this fleet already holds %d gensets, the most the tool keeps", MaxAssets)
	}
	r.Assets = append(r.Assets, in)
	r.sortAssets()
	return in, nil
}

// FindAsset looks one set up by id.
func (r *Register) FindAsset(id string) (Asset, bool) {
	id = slugify(id)
	for _, a := range r.Assets {
		if a.ID == id {
			return a, true
		}
	}
	return Asset{}, false
}

// RemoveAsset drops a set that carries no log history. A set with running-hour
// entries cannot be removed, because its history is an append-only record a
// regulator may reconcile and deleting the set would delete the record with no
// trace.
func (r *Register) RemoveAsset(id string) error {
	id = slugify(id)
	for i, a := range r.Assets {
		if a.ID != id {
			continue
		}
		if n := r.effectiveEntryCount(id); n > 0 {
			return fmt.Errorf("genset %q has %d log entries; its running-hour history is kept and a genset with history is not removed", id, n)
		}
		r.Assets = append(r.Assets[:i], r.Assets[i+1:]...)
		return nil
	}
	return fmt.Errorf("no genset %q is on the fleet", id)
}

// Sites lists every site across the fleet, the unnamed one first.
func (r *Register) Sites() []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range r.Assets {
		if seen[a.Site] {
			continue
		}
		seen[a.Site] = true
		out = append(out, a.Site)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i] == "") != (out[j] == "") {
			return out[i] == ""
		}
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

func (r *Register) sortAssets() {
	sort.SliceStable(r.Assets, func(i, j int) bool {
		a, b := r.Assets[i], r.Assets[j]
		if (a.Site == "") != (b.Site == "") {
			return a.Site == ""
		}
		if !strings.EqualFold(a.Site, b.Site) {
			return strings.ToLower(a.Site) < strings.ToLower(b.Site)
		}
		return a.ID < b.ID
	})
}

// ---------- shared helpers ----------

func knownState(code string) bool {
	if code == "" {
		return false
	}
	for _, s := range IndianStates {
		if s[0] == code {
			return true
		}
	}
	return false
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampService(s, fallback ServiceConfig) ServiceConfig {
	s.IntervalHours = clampInt(s.IntervalHours, 0, MaxIntervalHours)
	s.IntervalMonths = clampInt(s.IntervalMonths, 0, MaxIntervalMo)
	s.NoticeHours = clampInt(s.NoticeHours, 0, MaxIntervalHours)
	if fallback.IntervalHours > 0 {
		if s.IntervalHours == 0 {
			s.IntervalHours = fallback.IntervalHours
		}
		if s.IntervalMonths == 0 {
			s.IntervalMonths = fallback.IntervalMonths
		}
		if s.NoticeHours == 0 {
			s.NoticeHours = fallback.NoticeHours
		}
	}
	return s
}

func boundYear(d Date, what string) error {
	if d.Zero() {
		return nil
	}
	if d.Year < EarliestYear || d.Year > LatestYear {
		return fmt.Errorf("the %s %s looks like a typing slip — this tool takes years %d to %d", what, d, EarliestYear, LatestYear)
	}
	return nil
}

// ParseSlug validates a short identifier used as a key in the data file, a URL
// query and a CSV column: lower case, digits and hyphens only.
func ParseSlug(raw, what string) (string, error) {
	slug := slugify(raw)
	if slug == "" {
		return "", fmt.Errorf("the %s needs a short code (lower case, digits and hyphens)", what)
	}
	if len(slug) > 60 {
		return "", fmt.Errorf("the %s code %q is too long: keep it under 60 characters", what, raw)
	}
	for _, r := range slug {
		if r == '-' || unicode.IsDigit(r) || (r >= 'a' && r <= 'z') {
			continue
		}
		return "", fmt.Errorf("the %s code %q may only use a-z, 0-9 and hyphens", what, raw)
	}
	return slug, nil
}

func slugify(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// clip trims a free-text field, collapses whitespace, drops control characters
// and cuts to the field cap, so no pasted paragraph can distort the data file.
func clip(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= MaxTextLen {
		return s
	}
	return string([]rune(s)[:MaxTextLen])
}
