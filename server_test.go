package main

import (
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/per-brand-cloud-kitchen-pnl/internal/pnl"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kitchen.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, ui), path
}

func call(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestEndToEnd(t *testing.T) {
	s, path := newTestServer(t)

	if rec := call(t, s, "GET", "/", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>") {
		t.Fatalf("index: %d", rec.Code)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("looking at the tool should not create the data file")
	}

	if rec := call(t, s, "PUT", "/api/kitchen", `{"name":"Test","currency":"PHP"}`); rec.Code != 200 {
		t.Fatalf("kitchen: %d %s", rec.Code, rec.Body)
	}
	for _, name := range []string{"Adobo Co", "Silog Spot"} {
		if rec := call(t, s, "PUT", "/api/brand", `{"name":"`+name+`"}`); rec.Code != 200 {
			t.Fatalf("brand: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := call(t, s, "POST", "/api/month/start?to=2026-11", ""); rec.Code != 200 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}

	month := `{"period":"2026-11","entries":[
	  {"brandId":"adobo-co","prepMinutes":300,"foodCost":3000000,"packaging":0,"otherDirect":0,
	   "sales":[{"channel":"GrabFood","orders":100,"gross":10000000,"discount":0,"commissionRate":3000,"commissionOnGross":false,"otherFees":0}]},
	  {"brandId":"silog-spot","prepMinutes":100,"foodCost":1500000,"packaging":0,"otherDirect":0,
	   "sales":[{"channel":"foodpanda","orders":50,"gross":3000000,"discount":0,"commissionRate":3000,"commissionOnGross":false,"otherFees":0}]}],
	 "pools":[{"name":"Rent","amount":2000000,"driver":"prep_time","avoidable":false}]}`
	rec := call(t, s, "PUT", "/api/month", month)
	if rec.Code != 200 {
		t.Fatalf("month: %d %s", rec.Code, rec.Body)
	}
	var r pnl.Report
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	// Silog: net 21,000 - food 15,000 = 6,000; rent 20,000 * 1/4 = 5,000 -> 1,000
	if r.Currency != pnl.PHP || len(r.Lines) != 2 || r.Lines[1].NetProfit != 100000 {
		t.Fatalf("report %+v", r)
	}

	rec = call(t, s, "GET", "/api/report.csv?period=2026-11", "")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), "brand-pnl-2026-11.csv") || !strings.Contains(rec.Body.String(), "Silog Spot") {
		t.Fatalf("csv: %d %s", rec.Code, rec.Body)
	}

	if rec := call(t, s, "POST", "/api/month/start?from=2026-11&to=2026-12", ""); rec.Code != 200 {
		t.Fatalf("start from: %d %s", rec.Code, rec.Body)
	}
	rec = call(t, s, "GET", "/api/trend", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"periods":["2026-11","2026-12"]`) {
		t.Fatalf("trend: %d %s", rec.Code, rec.Body)
	}

	// the data survives a restart
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(k *pnl.Kitchen) {
		if k.Name != "Test" || len(k.Brands) != 2 || len(k.Months) != 2 {
			t.Errorf("reloaded %+v", k)
		}
	})
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}

	if rec := call(t, s, "DELETE", "/api/brand?id=adobo-co", ""); rec.Code != 400 {
		t.Errorf("deleting a brand with history: %d", rec.Code)
	}
	if rec := call(t, s, "POST", "/api/example", ""); rec.Code != 409 {
		t.Errorf("example over real data: %d", rec.Code)
	}
	if rec := call(t, s, "DELETE", "/api/month?period=2026-12", ""); rec.Code != 200 {
		t.Errorf("delete month: %d", rec.Code)
	}
}

func TestRefusals(t *testing.T) {
	s, _ := newTestServer(t)
	cases := []struct {
		method, target, body string
		want                 int
	}{
		{"GET", "/api/report?period=nope", "", 400},
		{"GET", "/api/report?period=2026-01", "", 400},
		{"GET", "/api/trend?from=x", "", 400},
		{"PUT", "/api/kitchen", `{"name":"x","currency":"USD"}`, 400},
		{"PUT", "/api/kitchen", `{"name":"x","surprise":1}`, 400},
		{"PUT", "/api/brand", `{"name":""}`, 400},
		{"PUT", "/api/month", `{"period":"2026-11","entries":[{"brandId":"ghost"}]}`, 400},
		{"PUT", "/api/month", `not json`, 400},
		{"DELETE", "/api/month?period=2026-11", "", 404},
		{"POST", "/api/month/start?from=2026-01&to=2026-02", "", 400},
		{"POST", "/api/month/start?to=bad", "", 400},
	}
	for _, c := range cases {
		rec := call(t, s, c.method, c.target, c.body)
		if rec.Code != c.want {
			t.Errorf("%s %s: %d; want %d (%s)", c.method, c.target, rec.Code, c.want, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("%s %s: no error message", c.method, c.target)
		}
	}
}

func TestExampleLoads(t *testing.T) {
	s, _ := newTestServer(t)
	if rec := call(t, s, "POST", "/api/example", ""); rec.Code != 200 {
		t.Fatalf("example: %d %s", rec.Code, rec.Body)
	}
	rec := call(t, s, "GET", "/api/report?period=2026-11", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"verdict":"kill"`) {
		t.Fatalf("example report: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers missing")
	}
}
