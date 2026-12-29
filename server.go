package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/dg-set-service-cpcb-emission-log/internal/dgset"
)

const maxBodyBytes = 1 << 20 // 1 MiB: the interface never sends anything large

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin and no
// outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/asset", s.handleAsset)
	s.mux.HandleFunc("GET /api/log", s.handleLog)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/fleet.csv", s.handleFleetCSV)
	s.mux.HandleFunc("GET /api/log.csv", s.handleLogCSV)

	s.mux.HandleFunc("PUT /api/asset", s.handlePutAsset)
	s.mux.HandleFunc("DELETE /api/asset", s.handleDeleteAsset)
	s.mux.HandleFunc("POST /api/log", s.handleAppendLog)
	s.mux.HandleFunc("PUT /api/rule", s.handlePutRule)
	s.mux.HandleFunc("DELETE /api/rule", s.handleDeleteRule)
	s.mux.HandleFunc("POST /api/rule/seed", s.handleSeedRule)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type stateResponse struct {
	Today           dgset.Date          `json:"today"`
	DataFile        string              `json:"dataFile"`
	Fleet           dgset.Fleet         `json:"fleet"`
	Tiers           dgset.Tiers         `json:"tiers"`
	ServiceDefaults dgset.ServiceConfig `json:"serviceDefaults"`
	StateRules      []dgset.StateRule   `json:"stateRules"`
	SeedRules       []seedInfo          `json:"seedRules"`
	Assets          []dgset.Asset       `json:"assets"`
	Sites           []string            `json:"sites"`
	States          [][2]string         `json:"states"`
	EmissionNorms   []string            `json:"emissionNorms"`
	RECDStatuses    []string            `json:"recdStatuses"`
	Defaults        defaultsInfo        `json:"defaults"`
}

type seedInfo struct {
	Code   string `json:"code"`
	State  string `json:"state"`
	Loaded bool   `json:"loaded"`
}

type defaultsInfo struct {
	TierDays        []int `json:"tierDays"`
	IntervalHours   int   `json:"intervalHours"`
	IntervalMonths  int   `json:"intervalMonths"`
	NoticeHours     int   `json:"noticeHours"`
	UsefulLifeYears int   `json:"usefulLifeYears"`
	UsefulLifeHours int   `json:"usefulLifeHours"`
	MinCapture      int   `json:"minCapture"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:         dgset.Today(),
		DataFile:      s.store.Path(),
		States:        dgset.IndianStates,
		EmissionNorms: dgset.EmissionNorms,
		RECDStatuses: []string{dgset.RECDUnknown, dgset.RECDNotFitted, dgset.RECDFitted,
			dgset.RECDConverted, dgset.RECDReplaced, dgset.RECDExempt},
		Assets:     []dgset.Asset{},
		Sites:      []string{},
		StateRules: []dgset.StateRule{},
		SeedRules:  []seedInfo{},
		Defaults: defaultsInfo{
			TierDays:        dgset.DefaultTiers().Days(),
			IntervalHours:   dgset.DefaultServiceIntervalHours,
			IntervalMonths:  dgset.DefaultServiceIntervalMonths,
			NoticeHours:     dgset.DefaultServiceNoticeHours,
			UsefulLifeYears: dgset.DefaultUsefulLifeYears,
			UsefulLifeHours: dgset.DefaultUsefulLifeHours,
			MinCapture:      dgset.DefaultMinCapturePercent,
		},
	}
	s.store.Read(func(reg *dgset.Register) {
		out.Fleet = reg.Fleet
		out.Tiers = reg.Tiers
		out.ServiceDefaults = reg.ServiceDefaults
		out.StateRules = append(out.StateRules, reg.StateRules...)
		out.Assets = append(out.Assets, reg.Assets...)
		out.Sites = append(out.Sites, reg.Sites()...)
		for _, seed := range dgset.SeedStateRules() {
			_, loaded := reg.FindRule(seed.Code)
			out.SeedRules = append(out.SeedRules, seedInfo{Code: seed.Code, State: seed.State, Loaded: loaded})
		}
	})
	if len(out.Sites) == 0 {
		out.Sites = []string{""}
	}
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf     dgset.Date         `json:"asOf"`
	Site     string             `json:"site"`
	AllSites bool               `json:"allSites"`
	Rows     []dgset.BoardRow   `json:"rows"`
	Summary  dgset.FleetSummary `json:"summary"`
	Headline string             `json:"headline"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	site, allSites := siteParam(r)
	out := boardResponse{AsOf: asOf, Site: site, AllSites: allSites, Rows: []dgset.BoardRow{}}
	s.store.Read(func(reg *dgset.Register) {
		if allSites {
			out.Rows = append(out.Rows, reg.Board(asOf)...)
		} else {
			out.Rows = append(out.Rows, reg.SiteBoard(site, asOf)...)
		}
		out.Summary = reg.Summarise(out.Rows)
	})
	out.Headline = dgset.DescribeSummary(out.Summary)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var row dgset.BoardRow
	var found bool
	s.store.Read(func(reg *dgset.Register) {
		a, ok := reg.FindAsset(id)
		if !ok {
			return
		}
		found = true
		for _, br := range reg.Board(asOf) {
			if br.Asset.ID == a.ID {
				row = br
				return
			}
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no genset %q is on the fleet", id))
		return
	}
	writeJSON(w, http.StatusOK, row)
}

type logResponse struct {
	AssetID  string               `json:"assetId"`
	Entries  []dgset.LogEntryView `json:"entries"`
	ChainOK  bool                 `json:"chainOK"`
	BrokenAt int                  `json:"brokenAt"`
	Reason   string               `json:"reason"`
}

func (s *Server) handleLog(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which genset? pass its id"))
		return
	}
	out := logResponse{AssetID: id, Entries: []dgset.LogEntryView{}}
	s.store.Read(func(reg *dgset.Register) {
		out.Entries = append(out.Entries, reg.AssetLog(id)...)
		out.ChainOK, out.BrokenAt, out.Reason = reg.VerifyChain()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var ok bool
	var broken int
	var reason string
	s.store.Read(func(reg *dgset.Register) { ok, broken, reason = reg.VerifyChain() })
	writeJSON(w, http.StatusOK, map[string]any{"chainOK": ok, "brokenAt": broken, "reason": reason})
}

// ---------- writes ----------

// assetRequest is the asset form. CapacityKW arrives as a string so the one
// grouped-number parser reads it, the same parser that reads the hour meter.
type assetRequest struct {
	ID                 string              `json:"id"`
	Site               string              `json:"site"`
	Make               string              `json:"make"`
	Model              string              `json:"model"`
	Serial             string              `json:"serial"`
	CapacityKW         string              `json:"capacityKW"`
	ManufactureDate    dgset.Date          `json:"manufactureDate"`
	CommissionedOn     dgset.Date          `json:"commissionedOn"`
	StateCode          string              `json:"stateCode"`
	EmissionNorm       string              `json:"emissionNorm"`
	RECDStatus         string              `json:"recdStatus"`
	RECDFittedOn       dgset.Date          `json:"recdFittedOn"`
	RECDCapturePercent int                 `json:"recdCapturePercent"`
	Service            dgset.ServiceConfig `json:"service"`
	Consent            dgset.Consent       `json:"consent"`
	DocRef             string              `json:"docRef"`
	Notes              string              `json:"notes"`
}

func (s *Server) handlePutAsset(w http.ResponseWriter, r *http.Request) {
	var in assetRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	capacity, err := dgset.ParseIntGrouped(in.CapacityKW)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("capacity: %w", err))
		return
	}
	asset := dgset.Asset{
		ID: in.ID, Site: in.Site, Make: in.Make, Model: in.Model, Serial: in.Serial,
		CapacityKW: capacity, ManufactureDate: in.ManufactureDate, CommissionedOn: in.CommissionedOn,
		StateCode: in.StateCode, EmissionNorm: in.EmissionNorm,
		RECDStatus: in.RECDStatus, RECDFittedOn: in.RECDFittedOn, RECDCapturePercent: in.RECDCapturePercent,
		Service: in.Service, Consent: in.Consent, DocRef: in.DocRef, Notes: in.Notes,
	}
	var saved dgset.Asset
	if err := s.store.Write(func(reg *dgset.Register) error {
		var e error
		saved, e = reg.PutAsset(asset)
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteAsset(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(reg *dgset.Register) error { return reg.RemoveAsset(id) }); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

// logRequest is the add-entry / correction form. The hour meter and fuel
// arrive as strings so the grouped-number parser reads them and a figure the
// form pre-fills reads straight back.
type logRequest struct {
	AssetID     string     `json:"assetId"`
	Type        string     `json:"type"`
	EventDate   dgset.Date `json:"eventDate"`
	HourMeter   string     `json:"hourMeter"`
	FuelLitres  string     `json:"fuelLitres"`
	ServiceType string     `json:"serviceType"`
	Note        string     `json:"note"`
	DocRef      string     `json:"docRef"`
	Supersedes  int        `json:"supersedes"`
}

func (s *Server) handleAppendLog(w http.ResponseWriter, r *http.Request) {
	var in logRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	hours, err := dgset.ParseIntGrouped(in.HourMeter)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("hour meter: %w", err))
		return
	}
	fuel, err := dgset.ParseCentiL(in.FuelLitres)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("fuel: %w", err))
		return
	}
	entry := dgset.LogEntry{
		AssetID: in.AssetID, Type: in.Type, EventDate: in.EventDate,
		HourMeter: hours, FuelCentiL: fuel, ServiceType: in.ServiceType,
		Note: in.Note, DocRef: in.DocRef, Supersedes: in.Supersedes,
	}
	// "Now" is taken at the moment the entry is recorded, server-side, so it is
	// the tool's clock and not a stale value from a page left open.
	recordedAt := time.Now().Format(time.RFC3339)
	var saved dgset.LogEntry
	if err := s.store.Write(func(reg *dgset.Register) error {
		var e error
		saved, e = reg.AppendEntry(entry, recordedAt)
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutRule(w http.ResponseWriter, r *http.Request) {
	var in dgset.StateRule
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved dgset.StateRule
	if err := s.store.Write(func(reg *dgset.Register) error {
		var e error
		saved, e = reg.PutRule(in)
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if err := s.store.Write(func(reg *dgset.Register) error {
		if !reg.RemoveRule(code) {
			return fmt.Errorf("no rule for %q is loaded", code)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": code})
}

func (s *Server) handleSeedRule(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	var saved dgset.StateRule
	if err := s.store.Write(func(reg *dgset.Register) error {
		var e error
		saved, e = reg.AddSeedRule(code)
		return e
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsRequest struct {
	Fleet           *dgset.Fleet         `json:"fleet"`
	Tiers           *dgset.Tiers         `json:"tiers"`
	ServiceDefaults *dgset.ServiceConfig `json:"serviceDefaults"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *dgset.Register) error {
		if in.Tiers != nil {
			if err := in.Tiers.Validate(); err != nil {
				return err
			}
			reg.Tiers = in.Tiers.Normalise()
		}
		if in.ServiceDefaults != nil {
			sd := *in.ServiceDefaults
			if sd.IntervalHours <= 0 || sd.IntervalMonths <= 0 {
				return fmt.Errorf("the default service interval needs a positive number of hours and months")
			}
			reg.ServiceDefaults = sd
		}
		if in.Fleet != nil {
			reg.Fleet = *in.Fleet
		}
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- CSV exports (read-only; the data file itself is the backup) ----------

func (s *Server) handleFleetCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="dg-fleet.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"genset_id", "site", "make", "model", "capacity_kw",
		"manufacture_date", "state", "emission_norm", "recd_status",
		"current_hours", "last_service_on", "consent_number", "consent_watched_date"})
	asOf := dgset.Today()
	s.store.Read(func(reg *dgset.Register) {
		for _, row := range reg.Board(asOf) {
			a := row.Asset
			_ = cw.Write([]string{a.ID, a.Site, a.Make, a.Model, strconv.Itoa(a.CapacityKW),
				a.ManufactureDate.String(), dgset.StateName(a.StateCode), a.EmissionNorm, a.RECDStatus,
				strconv.Itoa(row.Usage.CurrentHours), row.Usage.LastServiceOn.String(),
				a.Consent.Number, row.Consent.TrackedDate.String()})
		}
	})
	cw.Flush()
}

func (s *Server) handleLogCSV(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="dg-log.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"seq", "genset_id", "type", "event_date", "recorded_at",
		"hour_meter", "fuel_litres", "service_type", "note", "supersedes", "superseded", "hash"})
	s.store.Read(func(reg *dgset.Register) {
		write := func(views []dgset.LogEntryView) {
			for _, v := range views {
				e := v.Entry
				superseded := ""
				if v.Superseded {
					superseded = fmt.Sprintf("by #%d", v.SupersededBy)
				}
				_ = cw.Write([]string{strconv.Itoa(e.Seq), e.AssetID, e.Type, e.EventDate.String(),
					e.RecordedAt, strconv.Itoa(e.HourMeter), dgset.FormatCentiL(e.FuelCentiL),
					e.ServiceType, e.Note, supersedesText(e.Supersedes), superseded, e.Hash})
			}
		}
		if id != "" {
			write(reg.AssetLog(id))
			return
		}
		for _, a := range reg.Assets {
			write(reg.AssetLog(a.ID))
		}
	})
	cw.Flush()
}

func supersedesText(seq int) string {
	if seq == 0 {
		return ""
	}
	return fmt.Sprintf("#%d", seq)
}

// ---------- plumbing ----------

func asOfParam(r *http.Request) (dgset.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return dgset.Today(), nil
	}
	parsed, err := dgset.ParseDate(raw)
	if err != nil {
		return dgset.Date{}, err
	}
	if parsed.Zero() {
		return dgset.Today(), nil
	}
	return parsed, nil
}

// siteParam distinguishes an absent site (the whole fleet) from an explicitly
// empty one (the unnamed site).
func siteParam(r *http.Request) (site string, allSites bool) {
	values := r.URL.Query()
	if !values.Has("site") {
		return "", true
	}
	return strings.TrimSpace(values.Get("site")), false
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
