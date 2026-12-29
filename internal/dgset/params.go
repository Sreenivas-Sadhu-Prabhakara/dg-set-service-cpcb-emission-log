package dgset

import "time"

// Every figure and every citation this tool relies on lives in this one file.
// Nothing here is the tool inventing a rule: the service intervals are an
// operational convention (an OEM sets the real ones), and every statutory
// figure carries the notification or circular it came from and the date that
// source was read. A rate, a size band or a deadline the owner disagrees with
// is editable inside the tool, and the tool's arithmetic follows the owner's
// figure once they have set one.
//
// Sources were read on 22 December 2026. Confirm every one against the current
// direction of your own State Pollution Control Board before you act on it.

// ---------- service schedule (an operational convention, NOT a law) ----------

const (
	// DefaultServiceIntervalHours and DefaultServiceIntervalMonths are a plain
	// convention — roughly an oil-change interval on a small set. They are not
	// a statutory figure of any kind. Your engine maker's service schedule is
	// the real one; set it per genset.
	DefaultServiceIntervalHours  = 500
	DefaultServiceIntervalMonths = 12
	// DefaultServiceNoticeHours is how many running hours before a by-hours
	// service is due the board starts to warn.
	DefaultServiceNoticeHours = 50
)

// ---------- reminder tiers for dated renewals (days before the date) ----------

const (
	DefaultNoticeDays = 90
	DefaultWarnDays   = 30
	DefaultUrgentDays = 7
)

// MaxTierDays caps a tier so a mistyped figure cannot swallow the whole board.
const MaxTierDays = 3650

// ---------- RECD / useful life ----------
//
// Several State Pollution Control Boards require an in-use diesel generator of
// a given size and vintage to retrofit a Retrofit Emission Control Device
// (RECD), convert to gas or dual fuel, or be replaced. The common framing, in
// Maharashtra, Meghalaya and Uttarakhand, is that the duty falls on a set more
// than five years old that is still within its useful life, useful life being
// fifteen years or fifty thousand running hours, whichever is earlier.
// Karnataka has a similar order for 61 to 800 kW. Sets above 800 kW follow
// separate rules (G.S.R. 489(E) of 9 July 2002), and new sets up to 800 kW are
// bound at the point of manufacture by CPCB IV+ (G.S.R. 804(E) of 3 November
// 2022) rather than by a retrofit direction.
//
// These are defaults for a NEW state rule the owner adds. Each seeded rule
// below carries the figures its own source states.

const (
	DefaultUsefulLifeYears = 15
	DefaultUsefulLifeHours = 50000
	// DefaultMinCapturePercent is the minimum particulate capture a certified
	// RECD must achieve; it varies by state direction.
	DefaultMinCapturePercent = 70
)

// ---------- sanity caps ----------

const (
	MaxAssets        = 2000
	MaxLogEntries    = 200000
	MaxTextLen       = 500
	MaxCapacityKW    = 100000   // 100 MW: far beyond any genset, catches a slipped digit
	MaxHourMeter     = 10000000 // ten million running hours
	MaxFuelCentiL    = 1000000000
	MaxIntervalHours = 100000
	MaxIntervalMo    = 1200
	MaxPercent       = 100
	EarliestYear     = 1970
	LatestYear       = 2100
)

// RECD status values an asset can carry.
const (
	RECDUnknown   = "unknown"
	RECDNotFitted = "not-fitted"
	RECDFitted    = "fitted"
	RECDConverted = "converted" // to gas or dual fuel
	RECDReplaced  = "replaced"  // the whole set replaced with a compliant one
	RECDExempt    = "exempt"    // the owner holds a documented exemption
)

// ValidRECDStatus reports whether a status string is one of the known values.
func ValidRECDStatus(s string) bool {
	switch s {
	case RECDUnknown, RECDNotFitted, RECDFitted, RECDConverted, RECDReplaced, RECDExempt:
		return true
	default:
		return false
	}
}

// CPCB emission-norm labels an asset can be tagged with. These are
// informational: the tool does not compute anything from them, it records
// which norm the set was certified to. The citations live in the docs and
// README.
var EmissionNorms = []string{"unknown", "pre-CPCB", "CPCB-I", "CPCB-II", "CPCB-III", "CPCB-IV", "CPCB-IV+"}

// ValidEmissionNorm reports whether a norm string is known.
func ValidEmissionNorm(s string) bool {
	if s == "" {
		return true
	}
	for _, n := range EmissionNorms {
		if n == s {
			return true
		}
	}
	return false
}

// IndianStates maps a state/UT code to its name. The code is what an asset and
// a state rule are matched on, so it is fixed here rather than typed free-hand,
// which is how "Maharashtra" and "Maharastra" silently become two states and a
// rule stops matching.
var IndianStates = [][2]string{
	{"AN", "Andaman & Nicobar Islands"}, {"AP", "Andhra Pradesh"}, {"AR", "Arunachal Pradesh"},
	{"AS", "Assam"}, {"BR", "Bihar"}, {"CH", "Chandigarh"}, {"CT", "Chhattisgarh"},
	{"DN", "Dadra & Nagar Haveli and Daman & Diu"}, {"DL", "Delhi (NCT)"}, {"GA", "Goa"},
	{"GJ", "Gujarat"}, {"HR", "Haryana"}, {"HP", "Himachal Pradesh"}, {"JK", "Jammu & Kashmir"},
	{"JH", "Jharkhand"}, {"KA", "Karnataka"}, {"KL", "Kerala"}, {"LA", "Ladakh"},
	{"LD", "Lakshadweep"}, {"MP", "Madhya Pradesh"}, {"MH", "Maharashtra"}, {"MN", "Manipur"},
	{"ML", "Meghalaya"}, {"MZ", "Mizoram"}, {"NL", "Nagaland"}, {"OR", "Odisha"},
	{"PY", "Puducherry"}, {"PB", "Punjab"}, {"RJ", "Rajasthan"}, {"SK", "Sikkim"},
	{"TN", "Tamil Nadu"}, {"TG", "Telangana"}, {"TR", "Tripura"}, {"UP", "Uttar Pradesh"},
	{"UT", "Uttarakhand"}, {"WB", "West Bengal"},
}

// StateName returns the name for a code, or the code itself if it is unknown.
func StateName(code string) string {
	for _, s := range IndianStates {
		if s[0] == code {
			return s[1]
		}
	}
	return code
}

// SeedStateRules are the retrofit directions the tool ships as a starting
// point. Each one is sourced and dated. None of them is marked Confirmed: the
// owner reviews each against the current direction of their board and ticks it,
// and until they do the retrofit verdict it produces is stamped unconfirmed.
//
// Only states for which a dated figure could be sourced are seeded. Others —
// including the Delhi-NCR generator rules of the Commission for Air Quality
// Management, which could not be settled from a source — are left out on
// purpose, so an asset in such a state reports "no rule loaded, check your
// board" rather than a falsely reassuring "not required".
func SeedStateRules() []StateRule {
	return []StateRule{
		{
			Code: "MH", State: "Maharashtra",
			MinKW: 61, MaxKW: 800, AgeYearsTrigger: 5,
			UsefulLifeYears: 15, UsefulLifeHours: 50000, MinCapturePercent: 70,
			ComplyWithinDays: 90, OrderDate: NewDate(2026, time.October, 21),
			Source: "https://teamleaseregtech.com/updates/article/60657/maharashtra-pcb-revised-the-directions-for-retrofitting-emission-contr",
			Note:   "MPCB revised directions, 21 Oct 2026: in-use DG sets 61-800 kW, 90 days to fit a certified RECD. Useful-life framing (15 years or 50,000 hours) per the common CPCB/SPCB direction.",
		},
		{
			Code: "AS", State: "Assam",
			MinKW: 61, MaxKW: 800,
			UsefulLifeYears: 15, UsefulLifeHours: 50000, MinCapturePercent: 70,
			ComplyWithinDays: 365, OrderDate: NewDate(2026, time.November, 26),
			Source: "https://teamleaseregtech.com/updates/article/61839/pcba-issued-a-notification-regarding-control-of-emissions-from-in-use-/",
			Note:   "PCBA notification, 26 Nov 2026: in-use DG sets 61-800 kW. 180 days in non-attainment cities, 1 year elsewhere — the seeded figure is the 1-year case; set 180 days for a non-attainment city. Confirm the vintage cut-off with PCBA.",
		},
		{
			Code: "UT", State: "Uttarakhand",
			MinKW: 19, MaxKW: 800, MadeBeforeDate: NewDate(2023, time.July, 1),
			UsefulLifeYears: 15, UsefulLifeHours: 50000, MinCapturePercent: 70,
			ComplyWithinDays: 180, OrderDate: NewDate(2026, time.November, 17),
			Source: "https://teamleaseregtech.com/updates/article/62298/ukpcb-issued-notice-to-all-industries-commercial-establishments-instit/",
			Note:   "UKPCB notice, 17 Nov 2026: DG sets 19-800 kW manufactured before 1 July 2023, 6 months to comply.",
		},
		{
			Code: "KA", State: "Karnataka",
			MinKW: 61, MaxKW: 800, AgeYearsTrigger: 5,
			UsefulLifeYears: 15, UsefulLifeHours: 50000, MinCapturePercent: 70,
			ComplyWithinDays: 0,
			Source:           "https://www.corpseed.com/law-update/kspcb-makes-recd-retrofitting-mandatory-for-dg-sets-in-karnataka",
			Note:             "KSPCB order: RECD retrofitting for DG sets 61-800 kW. No compliance deadline is seeded because a dated one could not be sourced — enter the date and window from the order your board issued.",
		},
	}
}
