package dgset

import (
	"fmt"
	"sort"
	"strings"
)

// The board is the one view that answers the question an AMC firm actually
// asks: across the whole fleet, which gensets have a service overdue, a
// retrofit duty unmet, or a consent lapsing — and which ones the tool simply
// cannot judge because a fact is missing. A missing fact is its own kind of
// attention item here; it is never counted as "fine".

// BoardRow is one genset with every verdict computed as of the board date.
type BoardRow struct {
	Asset    Asset           `json:"asset"`
	Usage    Usage           `json:"usage"`
	Service  ServiceDue      `json:"service"`
	Retrofit RetrofitVerdict `json:"retrofit"`
	Consent  ConsentStatus   `json:"consent"`
	Worst    Level           `json:"worst"`
	// Flags are short human reasons the set needs attention, worst first.
	Flags []string `json:"flags"`
}

// rowFor computes every verdict for one set.
func (r *Register) rowFor(a Asset, asOf Date) BoardRow {
	u := r.UsageOf(a.ID)
	row := BoardRow{
		Asset:    a,
		Usage:    u,
		Service:  r.ServiceDueOf(a, u, asOf),
		Retrofit: r.RetrofitOf(a, u, asOf),
		Consent:  r.ConsentStatusOf(a, asOf),
		Flags:    []string{},
	}
	rl := retrofitLevel(row.Retrofit)
	row.Worst = worseOf(worseOf(row.Service.Level, rl), row.Consent.Level)

	// Flags, in rough order of seriousness.
	if row.Service.Level == LevelOverdue {
		row.Flags = append(row.Flags, "service "+row.Service.Label)
	}
	if row.Retrofit.Status == RetrofitRequired {
		if !row.Retrofit.Deadline.Zero() {
			row.Flags = append(row.Flags, "RECD retrofit required by "+row.Retrofit.Deadline.String())
		} else {
			row.Flags = append(row.Flags, "RECD retrofit required")
		}
	}
	if row.Consent.Level == LevelOverdue {
		row.Flags = append(row.Flags, "consent "+row.Consent.Label)
	}
	if u.MeterWentBack {
		row.Flags = append(row.Flags, "hour meter not reliable: "+u.MeterNote)
	}
	if row.Service.Level.NeedsAction() && row.Service.Level != LevelOverdue {
		row.Flags = append(row.Flags, "service "+row.Service.Label)
	}
	if row.Consent.Level.NeedsAction() && row.Consent.Level != LevelOverdue {
		row.Flags = append(row.Flags, "consent "+row.Consent.Label)
	}
	if row.Retrofit.Status == RetrofitUnknown {
		row.Flags = append(row.Flags, "retrofit: "+row.Retrofit.Headline)
	}
	if row.Retrofit.RuleLoaded && row.Retrofit.Unverified &&
		(row.Retrofit.Status == RetrofitRequired || row.Retrofit.Status == RetrofitNotYet) {
		row.Flags = append(row.Flags, "retrofit rule for "+StateName(row.Retrofit.RuleCode)+" is unconfirmed")
	}
	if !u.HasReadings {
		row.Flags = append(row.Flags, "no hour reading logged")
	}
	return row
}

// retrofitLevel maps a retrofit verdict to a board level. An unmet, in-scope
// duty is always red; a missing fact is amber; a set outside the rule on size
// or vintage is no concern of this rule and ranks as none.
func retrofitLevel(v RetrofitVerdict) Level {
	switch v.Status {
	case RetrofitRequired:
		if !v.Deadline.Zero() && v.DeadlineStatus.Level == LevelOverdue {
			return LevelOverdue
		}
		return LevelUrgent
	case RetrofitUnknown:
		return LevelUnknown
	case RetrofitNotYet:
		return LevelOK
	case RetrofitSatisfied:
		if v.Colour == "amber" {
			return LevelNotice
		}
		return LevelOK
	case RetrofitOutOfScope:
		if v.Colour == "amber" { // past useful life — needs confirmation
			return LevelNotice
		}
		return LevelNone
	default:
		return LevelNone
	}
}

// Board is every set, worst first, as of a day.
func (r *Register) Board(asOf Date) []BoardRow {
	rows := make([]BoardRow, 0, len(r.Assets))
	for _, a := range r.Assets {
		rows = append(rows, r.rowFor(a, asOf))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if ri, rj := rows[i].Worst.rank(), rows[j].Worst.rank(); ri != rj {
			return ri < rj
		}
		if rows[i].Asset.Site != rows[j].Asset.Site {
			return rows[i].Asset.Site < rows[j].Asset.Site
		}
		return rows[i].Asset.ID < rows[j].Asset.ID
	})
	return rows
}

// SiteBoard is the board for one site.
func (r *Register) SiteBoard(site string, asOf Date) []BoardRow {
	var out []BoardRow
	for _, row := range r.Board(asOf) {
		if strings.EqualFold(row.Asset.Site, site) {
			out = append(out, row)
		}
	}
	return out
}

// FleetSummary is the strip of figures above the board.
type FleetSummary struct {
	Total         int  `json:"total"`
	NeedAttention int  `json:"needAttention"`
	ServiceDue    int  `json:"serviceDue"`
	RetrofitOpen  int  `json:"retrofitOpen"`
	ConsentDue    int  `json:"consentDue"`
	MeterIssues   int  `json:"meterIssues"`
	Unjudged      int  `json:"unjudged"`
	ChainOK       bool `json:"chainOK"`
	ChainBrokenAt int  `json:"chainBrokenAt"`
}

// Summarise counts a board, and verifies the log's hash chain so a tampered
// file is reported on the very view the operator looks at first.
func (r *Register) Summarise(rows []BoardRow) FleetSummary {
	s := FleetSummary{Total: len(rows)}
	for _, row := range rows {
		if row.Worst.NeedsAction() {
			s.NeedAttention++
		}
		if row.Service.Level.NeedsAction() {
			s.ServiceDue++
		}
		if row.Retrofit.Status == RetrofitRequired {
			s.RetrofitOpen++
		}
		if row.Retrofit.Status == RetrofitUnknown {
			s.Unjudged++
		}
		if row.Consent.Level.NeedsAction() {
			s.ConsentDue++
		}
		if row.Usage.MeterWentBack {
			s.MeterIssues++
		}
	}
	s.ChainOK, s.ChainBrokenAt, _ = r.VerifyChain()
	return s
}

// LogView is the log for one asset in display order, newest standing entry
// first, with each entry marked whether it still stands.
type LogEntryView struct {
	Entry      LogEntry `json:"entry"`
	Superseded bool     `json:"superseded"`
	// SupersededByNote names the correcting entry, for the struck-through line.
	SupersededBy int `json:"supersededBy"`
}

// AssetLog returns one set's log, newest sequence first, with corrections
// marked. Both standing and superseded entries are returned: an append-only log
// shows its corrections, it does not hide them.
func (r *Register) AssetLog(assetID string) []LogEntryView {
	assetID = slugify(assetID)
	bySuperseded := map[int]int{}
	for _, e := range r.Log {
		if e.Supersedes > 0 {
			bySuperseded[e.Supersedes] = e.Seq
		}
	}
	var out []LogEntryView
	for _, e := range r.Log {
		if e.AssetID != assetID {
			continue
		}
		by, superseded := bySuperseded[e.Seq]
		out = append(out, LogEntryView{Entry: e, Superseded: superseded, SupersededBy: by})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Entry.Seq > out[j].Entry.Seq })
	return out
}

// describeWorst is a short line for the fleet headline.
func DescribeSummary(s FleetSummary) string {
	if s.Total == 0 {
		return "No gensets on the fleet yet. Add one, then log its running hours."
	}
	if s.NeedAttention == 0 {
		return fmt.Sprintf("All %s need no action as of this date.", plural(s.Total, "genset", "gensets"))
	}
	return fmt.Sprintf("%s of %d need attention.", plural(s.NeedAttention, "genset", "gensets"), s.Total)
}
