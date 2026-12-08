package main

import (
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, ui)
	s.today = func() string { return "2026-12-08" }
	return s, path
}

func call(t *testing.T, s *Server, method, target, body string, wantStatus int) map[string]any {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s: status %d, want %d: %s", method, target, rec.Code, wantStatus, rec.Body.String())
	}
	out := map[string]any{}
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: %v", method, target, err)
		}
	}
	return out
}

func seed(t *testing.T, s *Server) {
	t.Helper()
	call(t, s, "PUT", "/api/chemical", `{"id":"rr195","name":"Reactive Red 195","kind":"dye","pricePerKg":"1250.00","taxRate":"18"}`, 200)
	call(t, s, "PUT", "/api/chemical", `{"id":"salt","name":"Common salt","kind":"auxiliary","cas":["7647-14-5"],"pricePerKg":"8"}`, 200)
	call(t, s, "PUT", "/api/recipe", `{"code":"R-001","name":"Tomato Red","substrate":"cotton","lab":{"l":45.2,"a":58.1,"b":35.4},
		"liquorRatio":"8","lines":[{"chemical":"rr195","amount":"2","unit":"owf"},{"chemical":"salt","amount":"60","unit":"gpl"}],
		"steps":[{"name":"Exhaust","tempC":60,"minutes":30}]}`, 200)
}

func TestServesInterface(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Dye House Recipe") {
		t.Fatalf("index: %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing nosniff")
	}
}

func TestFullFlowPersists(t *testing.T) {
	s, path := newTestServer(t)
	seed(t, s)

	card := call(t, s, "GET", "/api/card?recipe=r-001&kg=100", "", 200)
	if card["liquor"] != "800.0" || card["subtotal"] != "2884.00" {
		t.Fatalf("card: %v", card)
	}

	batch := call(t, s, "POST", "/api/batch", `{"recipe":"R-001","fabricKg":"100","machine":"Jet 1"}`, 200)
	lot, _ := batch["lot"].(string)
	if lot != "LOT-2026-0001" || batch["date"] != "2026-12-08" {
		t.Fatalf("batch: %v", batch)
	}

	rep := call(t, s, "PUT", "/api/batch", `{"lot":"`+lot+`","status":"approved",
		"weighed":[{"chemical":"rr195","grams":"2010"},{"chemical":"salt","grams":""}],
		"litres":"800","steps":[{"name":"Exhaust","tempC":61,"minutes":30}],
		"additions":[],"resultLab":{"l":45.3,"a":58,"b":35.5}}`, 200)
	if rep["shade"] != "pass" || rep["rightFirstTime"] != true || rep["liquorOk"] != true {
		t.Fatalf("report: %v", rep)
	}
	lines := rep["lines"].([]any)
	if first := lines[0].(map[string]any); first["diffPct"] != "0.5" || first["within"] != true {
		t.Fatalf("line: %v", first)
	}

	found := call(t, s, "GET", "/api/search?l=45&a=58&b=35", "", 200)
	hits := found["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["code"] != "R-001" {
		t.Fatalf("search: %v", found)
	}

	// A fresh store over the same file sees everything.
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s2 := NewServer(store, s.ui)
	state := call(t, s2, "GET", "/api/state", "", 200)
	recipes := state["recipes"].([]any)
	stats := recipes[0].(map[string]any)["stats"].(map[string]any)
	if len(state["batches"].([]any)) != 1 || stats["rftPct"] != "100" {
		t.Fatalf("state after reload: %v", state)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file permissions: %v %v", info.Mode(), err)
	}
}

func TestBadRequestsAreRefused(t *testing.T) {
	s, _ := newTestServer(t)
	seed(t, s)
	call(t, s, "PUT", "/api/chemical", `{"id":"x","name":"x","kind":"dye","bogus":1}`, 400)
	call(t, s, "PUT", "/api/chemical", `{"id":"x","name":"x","kind":"dye","pricePerKg":"1.001"}`, 400)
	call(t, s, "PUT", "/api/chemical", ``, 400)
	call(t, s, "DELETE", "/api/chemical?id=salt", "", 409)
	call(t, s, "PUT", "/api/recipe", `{"code":"R-9","name":"x","liquorRatio":"8","lines":[]}`, 400)
	call(t, s, "GET", "/api/card?recipe=R-001&kg=abc", "", 400)
	call(t, s, "GET", "/api/card?recipe=nope&kg=1", "", 400)
	call(t, s, "POST", "/api/batch", `{"recipe":"R-001","fabricKg":"0"}`, 400)
	call(t, s, "PUT", "/api/batch", `{"lot":"nope","status":"dyed"}`, 400)
	call(t, s, "PUT", "/api/batch", `{"lot":"x","status":"dyed","weighed":[{"chemical":"rr195","grams":"-1"}]}`, 400)
	call(t, s, "GET", "/api/report?lot=nope", "", 404)
	call(t, s, "GET", "/api/search?l=50&a=x&b=0", "", 400)
	call(t, s, "GET", "/api/search?hex=nothex", "", 400)
	call(t, s, "PUT", "/api/settings", `{"shadeTolerance":"0","lotPrefix":"LOT"}`, 400)
	call(t, s, "DELETE", "/api/batch?lot=nope", "", 404)
	call(t, s, "DELETE", "/api/recipe?code=nope", "", 404)
}

func TestSettingsAndRestrictedList(t *testing.T) {
	s, _ := newTestServer(t)
	seed(t, s)
	state := call(t, s, "PUT", "/api/settings", `{"business":"Tiruppur Dyeing","currency":"INR","taxLabel":"GST","lotPrefix":"TD",
		"defaultTaxRate":"0","weighTolerance":"2","tempTolerance":2,"timeTolerance":5,"liquorTolerance":"5","shadeTolerance":"1.2",
		"minZdhcLevel":0,"restricted":[{"cas":"7647-14-5","name":"test","source":"buyer RSL","note":""}]}`, 200)
	settings := state["settings"].(map[string]any)
	if settings["lotPrefix"] != "TD" || settings["shadeTolerance"] != "1.2" {
		t.Fatalf("settings: %v", settings)
	}
	findings := state["recipes"].([]any)[0].(map[string]any)["findings"].([]any)
	if len(findings) != 1 || findings[0].(map[string]any)["severity"] != "block" {
		t.Fatalf("findings: %v", findings)
	}
	out := call(t, s, "POST", "/api/batch", `{"recipe":"R-001","fabricKg":"10"}`, 400)
	if !strings.Contains(out["error"].(string), "restricted") {
		t.Fatalf("issue should be blocked: %v", out)
	}
}

func TestDeletes(t *testing.T) {
	s, _ := newTestServer(t)
	seed(t, s)
	batch := call(t, s, "POST", "/api/batch", `{"recipe":"R-001","fabricKg":"5","date":"2026-01-05"}`, 200)
	call(t, s, "DELETE", "/api/batch?lot="+batch["lot"].(string), "", 200)
	call(t, s, "DELETE", "/api/recipe?code=R-001", "", 200)
	call(t, s, "DELETE", "/api/chemical?id=salt", "", 200)
	state := call(t, s, "GET", "/api/state", "", 200)
	if len(state["recipes"].([]any)) != 0 || len(state["batches"].([]any)) != 0 || len(state["chemicals"].([]any)) != 1 {
		t.Fatalf("state: %v", state)
	}
}
