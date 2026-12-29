package dgset

// The SPCB Consent to Operate changed shape in 2026. Under the Consent
// Guidelines as amended by G.S.R. 63(E) of 23 January 2026, a consent once
// granted stays valid until it is cancelled, and the State may take a one-time
// fee covering 5 to 25 years, which falls due again at the end of that period.
// But consents issued earlier often still print a fixed validity date and
// still run to it. So the tool never assumes a regime: it watches whatever date
// the owner recorded, and says plainly when no renewal date is tracked rather
// than letting a blank read as "all clear".

// Consent regimes.
const (
	ConsentPrinted        = "printed"         // an older consent with a fixed validity date
	ConsentFeePeriod      = "fee-period"      // the 2026 regime, with a one-time-fee period end
	ConsentUntilCancelled = "until-cancelled" // granted, valid until cancelled, no period tracked
	ConsentNone           = "none"            // no consent recorded
)

// ConsentStatus is the standing of one site's Consent to Operate.
type ConsentStatus struct {
	Regime      string `json:"regime"`
	Level       Level  `json:"level"`
	Label       string `json:"label"`
	Colour      string `json:"colour"`
	TrackedDate Date   `json:"trackedDate"`
	DaysLeft    int    `json:"daysLeft"`
	Note        string `json:"note"`
}

// ConsentStatusOf judges one asset's consent as of a day.
func (r *Register) ConsentStatusOf(a Asset, asOf Date) ConsentStatus {
	c := a.Consent
	has := c.Number != "" || c.Authority != "" || !c.GrantedOn.Zero() ||
		!c.PrintedValidUntil.Zero() || !c.FeePaidUntil.Zero()
	if !has {
		return ConsentStatus{Regime: ConsentNone, Level: LevelUnknown, Colour: "amber",
			Label: "no Consent to Operate recorded",
			Note:  "Record the consent this site runs under, so a lapse or a fee period cannot pass unnoticed."}
	}

	// Pick the date to watch: the sooner of a printed validity date and a
	// fee-period end, when both are present, with the other noted.
	var watch Date
	regime := ConsentUntilCancelled
	switch {
	case !c.PrintedValidUntil.Zero() && !c.FeePaidUntil.Zero():
		regime = ConsentPrinted
		watch = c.PrintedValidUntil
		if c.FeePaidUntil.Before(watch) {
			regime = ConsentFeePeriod
			watch = c.FeePaidUntil
		}
	case !c.PrintedValidUntil.Zero():
		regime, watch = ConsentPrinted, c.PrintedValidUntil
	case !c.FeePaidUntil.Zero():
		regime, watch = ConsentFeePeriod, c.FeePaidUntil
	}

	out := ConsentStatus{Regime: regime}
	switch regime {
	case ConsentPrinted:
		st := StatusOf(watch, asOf, r.Tiers)
		out.Level, out.Label, out.Colour = st.Level, st.Label, st.Colour
		out.TrackedDate, out.DaysLeft = watch, st.DaysLeft
		out.Note = "This consent prints a fixed validity date and the tool watches it. Under the 2026 amendment a consent granted now stays valid until cancelled; confirm with your board whether yours has migrated to a one-time-fee period."
	case ConsentFeePeriod:
		st := StatusOf(watch, asOf, r.Tiers)
		out.Level, out.Label, out.Colour = st.Level, st.Label, st.Colour
		out.TrackedDate, out.DaysLeft = watch, st.DaysLeft
		out.Note = "Valid until cancelled. The one-time consent fee covers a period ending on this date, when the fee falls due again (G.S.R. 63(E) of 23 January 2026)."
	default: // until-cancelled, no date tracked
		out.Level, out.Colour = LevelNone, "grey"
		out.Label = "valid until cancelled — no renewal date tracked"
		out.Note = "Under the 2026 amendment a Consent to Operate stays valid until cancelled. If a one-time-fee period applies to yours, record the date it ends so the tool can remind you; if your consent still prints a fixed validity date, record that date instead."
	}
	return out
}
