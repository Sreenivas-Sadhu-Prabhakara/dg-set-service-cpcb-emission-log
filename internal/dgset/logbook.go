package dgset

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// The running-hour log is the regulator-facing part of this tool: a set's
// useful life runs out at fifty thousand hours, and that count is read off this
// log. So the log is append-only. There is no edit path and no delete path. A
// mistake is put right by a NEW entry that supersedes the old one and carries
// the corrected figures; the old entry stays in the file, struck through, and
// every total is DERIVED by replaying the entries that still stand — never
// stored and mutated.
//
// Each entry also carries a SHA-256 hash of the entry before it and of its own
// contents, so the chain can be re-walked and the first tampered entry named.
// The canonical form is tagged with a version so that adding a field later does
// not make every existing chain read as broken.

const (
	// EntryReading is an hour-meter reading, optionally with fuel added.
	EntryReading = "reading"
	// EntryService records that a service was carried out at a reading.
	EntryService = "service"

	// logCanonicalVersion tags the hashed form. Never change it for an entry
	// already written; a new form would get a new tag and old entries keep
	// hashing under this one.
	logCanonicalVersion = "dgset-log-v1"
)

// LogEntry is one immutable line of the running-hour and service log.
type LogEntry struct {
	Seq       int    `json:"seq"`
	AssetID   string `json:"assetId"`
	Type      string `json:"type"`
	EventDate Date   `json:"eventDate"` // the day the reading or service happened
	// RecordedAt is when the line was entered into the tool, kept distinct from
	// EventDate: a reading taken on Monday and typed in on Wednesday has two
	// different, separately recorded dates.
	RecordedAt string `json:"recordedAt"` // RFC3339, set by the tool at entry

	HourMeter   int    `json:"hourMeter"`
	FuelCentiL  int    `json:"fuelCentiL"`
	ServiceType string `json:"serviceType"`
	Note        string `json:"note"`
	DocRef      string `json:"docRef"`

	// Supersedes is the sequence number of the entry this one corrects, or 0.
	Supersedes int `json:"supersedes"`

	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// canonical is the exact byte string that is hashed. Field order and the
// version tag are fixed here forever.
func (e LogEntry) canonical() string {
	parts := []string{
		logCanonicalVersion,
		strconv.Itoa(e.Seq),
		e.AssetID,
		e.Type,
		e.EventDate.String(),
		e.RecordedAt,
		strconv.Itoa(e.HourMeter),
		strconv.Itoa(e.FuelCentiL),
		e.ServiceType,
		e.Note,
		e.DocRef,
		strconv.Itoa(e.Supersedes),
		e.PrevHash,
	}
	// A field separator that cannot appear inside a clipped text field (control
	// characters are stripped by clip), so two different field splits cannot
	// collide.
	return strings.Join(parts, "\x1f")
}

func (e LogEntry) computeHash() string {
	sum := sha256.Sum256([]byte(e.canonical()))
	return hex.EncodeToString(sum[:])
}

// AppendEntry adds one immutable entry. It assigns the sequence number, chains
// the hash onto the last entry, and returns the stored entry. recordedAt is the
// tool's own timestamp, passed in so the caller controls the clock (and a test
// is deterministic).
//
// A correction (Supersedes > 0) must point at an existing entry of the same
// asset that has not already been superseded. Everything else is validated the
// same way an ordinary entry is.
func (r *Register) AppendEntry(in LogEntry, recordedAt string) (LogEntry, error) {
	in.AssetID = slugify(in.AssetID)
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	in.ServiceType = clip(in.ServiceType)
	in.Note = clip(in.Note)
	in.DocRef = clip(in.DocRef)

	if _, ok := r.FindAsset(in.AssetID); !ok {
		return LogEntry{}, fmt.Errorf("no genset %q is on the fleet to log against", in.AssetID)
	}
	if in.Type != EntryReading && in.Type != EntryService {
		return LogEntry{}, fmt.Errorf("a log entry is a %q or a %q, not %q", EntryReading, EntryService, in.Type)
	}
	if in.EventDate.Zero() {
		return LogEntry{}, fmt.Errorf("a log entry needs the date the reading or service was taken")
	}
	if err := boundYear(in.EventDate, "reading date"); err != nil {
		return LogEntry{}, err
	}
	if in.HourMeter < 0 || in.HourMeter > MaxHourMeter {
		return LogEntry{}, fmt.Errorf("an hour-meter reading of %d is out of range (0 to %d)", in.HourMeter, MaxHourMeter)
	}
	if in.FuelCentiL < 0 || in.FuelCentiL > MaxFuelCentiL {
		return LogEntry{}, fmt.Errorf("that fuel quantity is out of range")
	}
	if in.Type == EntryReading {
		in.ServiceType = ""
	}
	if in.Supersedes > 0 {
		target, ok := r.entryBySeq(in.Supersedes)
		if !ok {
			return LogEntry{}, fmt.Errorf("there is no log entry #%d to correct", in.Supersedes)
		}
		if target.AssetID != in.AssetID {
			return LogEntry{}, fmt.Errorf("log entry #%d belongs to a different genset", in.Supersedes)
		}
		if r.isSuperseded(in.Supersedes) {
			return LogEntry{}, fmt.Errorf("log entry #%d has already been corrected; correct the entry that now stands", in.Supersedes)
		}
	}

	in.Seq = r.NextSeq
	in.RecordedAt = strings.TrimSpace(recordedAt)
	if len(r.Log) > 0 {
		in.PrevHash = r.Log[len(r.Log)-1].Hash
	}
	in.Hash = in.computeHash()

	r.Log = append(r.Log, in)
	r.NextSeq++
	return in, nil
}

func (r *Register) entryBySeq(seq int) (LogEntry, bool) {
	for _, e := range r.Log {
		if e.Seq == seq {
			return e, true
		}
	}
	return LogEntry{}, false
}

// isSuperseded reports whether some entry corrects the one with this seq.
func (r *Register) isSuperseded(seq int) bool {
	for _, e := range r.Log {
		if e.Supersedes == seq {
			return true
		}
	}
	return false
}

// effectiveEntries are the entries for one asset that still stand — every entry
// except those a later correction superseded — in replay order: by the event
// date, then by sequence number so a correction entered out of order lands in
// exactly the same place as one entered in order.
func (r *Register) effectiveEntries(assetID string) []LogEntry {
	assetID = slugify(assetID)
	out := make([]LogEntry, 0, len(r.Log))
	for _, e := range r.Log {
		if e.AssetID != assetID {
			continue
		}
		if r.isSuperseded(e.Seq) {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].EventDate.Equal(out[j].EventDate) {
			return out[i].EventDate.Before(out[j].EventDate)
		}
		return out[i].Seq < out[j].Seq
	})
	return out
}

func (r *Register) effectiveEntryCount(assetID string) int {
	return len(r.effectiveEntries(assetID))
}

// Usage is what the log tells us about one set, all of it derived by replay.
type Usage struct {
	HasReadings   bool `json:"hasReadings"`
	CurrentHours  int  `json:"currentHours"`
	LastReadingOn Date `json:"lastReadingOn"`

	HasService      bool `json:"hasService"`
	LastServiceOn   Date `json:"lastServiceOn"`
	LastServiceHour int  `json:"lastServiceHour"`

	TotalFuelCentiL  int `json:"totalFuelCentiL"`
	FuelPerHourCenti int `json:"fuelPerHourCentiL"` // approximate, over the logged span
	Entries          int `json:"entries"`

	// MeterWentBack is set when a later-dated reading shows fewer hours than an
	// earlier one. It is surfaced, not swallowed: it usually means a replaced
	// meter or a typo, and either way the derived current-hours figure cannot be
	// trusted until it is explained.
	MeterWentBack bool   `json:"meterWentBack"`
	MeterNote     string `json:"meterNote"`
}

// UsageOf replays one set's standing log entries into a Usage.
func (r *Register) UsageOf(assetID string) Usage {
	entries := r.effectiveEntries(assetID)
	var u Usage
	u.Entries = len(entries)
	var firstSet bool
	var spanStartHour, spanEndHour int
	prevHour := 0
	havePrev := false
	for _, e := range entries {
		if havePrev && e.HourMeter < prevHour {
			u.MeterWentBack = true
			u.MeterNote = fmt.Sprintf("entry #%d reads %d hours, below the %d hours before it", e.Seq, e.HourMeter, prevHour)
		}
		prevHour = e.HourMeter
		havePrev = true

		u.HasReadings = true
		u.CurrentHours = e.HourMeter
		u.LastReadingOn = e.EventDate
		if !firstSet {
			spanStartHour = e.HourMeter
			firstSet = true
		}
		spanEndHour = e.HourMeter
		u.TotalFuelCentiL += e.FuelCentiL
		if e.Type == EntryService {
			u.HasService = true
			u.LastServiceOn = e.EventDate
			u.LastServiceHour = e.HourMeter
		}
	}
	if span := spanEndHour - spanStartHour; span > 0 {
		u.FuelPerHourCenti = u.TotalFuelCentiL / span
	}
	return u
}

// VerifyChain re-walks the whole log in sequence order and reports the first
// entry whose stored hash does not match its contents or does not chain onto
// the entry before it. ok is true when the chain is intact.
func (r *Register) VerifyChain() (ok bool, brokenSeq int, reason string) {
	prevHash := ""
	// The chain is built in append (sequence) order, so walk it that way.
	ordered := make([]LogEntry, len(r.Log))
	copy(ordered, r.Log)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Seq < ordered[j].Seq })
	for _, e := range ordered {
		if e.PrevHash != prevHash {
			return false, e.Seq, fmt.Sprintf("entry #%d does not chain onto the entry before it", e.Seq)
		}
		if e.computeHash() != e.Hash {
			return false, e.Seq, fmt.Sprintf("entry #%d has been altered since it was written", e.Seq)
		}
		prevHash = e.Hash
	}
	return true, 0, ""
}
