package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui := os.DirFS(".") // the handlers under test are /api; the file server is not exercised
	return httptest.NewServer(NewServer(store, ui))
}

func do(t *testing.T, srv *httptest.Server, method, path, body string) (int, string) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, srv.URL+path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

func TestServerAssetLogAndBoard(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()

	// Save an asset, capacity typed with international grouping.
	status, out := do(t, srv, "PUT", "/api/asset", `{
		"id":"dg-1","site":"Plant A","make":"Cummins","model":"C250","serial":"X1",
		"capacityKW":"1,250","manufactureDate":"2015-01-01","commissionedOn":"",
		"stateCode":"MH","emissionNorm":"CPCB-II","recdStatus":"not-fitted","recdFittedOn":"",
		"recdCapturePercent":0,
		"service":{"intervalHours":0,"intervalMonths":0,"noticeHours":0},
		"consent":{"number":"C-1","authority":"MPCB","grantedOn":"2024-01-01","printedValidUntil":"","feePaidUntil":"2027-01-01","docRef":""},
		"docRef":"","notes":""}`)
	if status != http.StatusOK {
		t.Fatalf("PUT asset status %d: %s", status, out)
	}

	// Append a reading with a grouped hour meter.
	status, out = do(t, srv, "POST", "/api/log", `{
		"assetId":"dg-1","type":"reading","eventDate":"2026-06-01",
		"hourMeter":"12,000","fuelLitres":"1,234.50","serviceType":"","note":"monthly read","docRef":"","supersedes":0}`)
	if status != http.StatusOK {
		t.Fatalf("POST log status %d: %s", status, out)
	}

	// A malformed grouping must be refused, not silently reinterpreted.
	status, out = do(t, srv, "POST", "/api/log", `{
		"assetId":"dg-1","type":"reading","eventDate":"2026-07-01",
		"hourMeter":"1,20,00","fuelLitres":"","serviceType":"","note":"","docRef":"","supersedes":0}`)
	if status == http.StatusOK {
		t.Fatalf("a malformed hour meter was accepted: %s", out)
	}

	// The board should show the set, with its running hours derived from the log.
	status, out = do(t, srv, "GET", "/api/board", "")
	if status != http.StatusOK {
		t.Fatalf("GET board status %d: %s", status, out)
	}
	var board boardResponse
	if err := json.Unmarshal([]byte(out), &board); err != nil {
		t.Fatal(err)
	}
	if len(board.Rows) != 1 {
		t.Fatalf("board has %d rows, want 1", len(board.Rows))
	}
	if got := board.Rows[0].Usage.CurrentHours; got != 12000 {
		t.Fatalf("current hours %d, want 12000 (parsed from \"12,000\")", got)
	}
	if board.Rows[0].Asset.CapacityKW != 1250 {
		t.Fatalf("capacity %d, want 1250 (parsed from \"1,250\")", board.Rows[0].Asset.CapacityKW)
	}
	if !board.Summary.ChainOK {
		t.Fatal("the log chain should verify on a freshly written file")
	}
}
