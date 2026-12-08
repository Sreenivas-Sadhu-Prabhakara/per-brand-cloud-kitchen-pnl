package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/per-brand-cloud-kitchen-pnl/internal/pnl"
)

// maxBodyBytes caps every request body. A month of figures for a dozen brands
// is a few kilobytes.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and nothing is fetched from anywhere else.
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
	s.mux.HandleFunc("GET /api/report", s.handleReport)
	s.mux.HandleFunc("GET /api/report.csv", s.handleReportCSV)
	s.mux.HandleFunc("GET /api/trend", s.handleTrend)

	s.mux.HandleFunc("PUT /api/kitchen", s.handlePutKitchen)
	s.mux.HandleFunc("PUT /api/brand", s.handlePutBrand)
	s.mux.HandleFunc("DELETE /api/brand", s.handleDeleteBrand)
	s.mux.HandleFunc("PUT /api/month", s.handlePutMonth)
	s.mux.HandleFunc("DELETE /api/month", s.handleDeleteMonth)
	s.mux.HandleFunc("POST /api/month/start", s.handleStartMonth)
	s.mux.HandleFunc("POST /api/example", s.handleExample)
}

// ---------- reads ----------

type driverInfo struct {
	Code  pnl.Driver `json:"code"`
	Label string     `json:"label"`
}

type stateResponse struct {
	DataFile string       `json:"dataFile"`
	Kitchen  pnl.Kitchen  `json:"kitchen"`
	Drivers  []driverInfo `json:"drivers"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{DataFile: s.store.Path()}
	for _, d := range pnl.Drivers() {
		out.Drivers = append(out.Drivers, driverInfo{Code: d, Label: d.Label()})
	}
	s.store.Read(func(k *pnl.Kitchen) {
		// a deep copy through JSON, so the response never aliases the store
		raw, _ := json.Marshal(k)
		_ = json.Unmarshal(raw, &out.Kitchen)
	})
	out.Kitchen.Normalise()
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) report(r *http.Request) (pnl.Report, error) {
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if err := pnl.ValidPeriod(period); err != nil {
		return pnl.Report{}, err
	}
	var out pnl.Report
	var err error
	s.store.Read(func(k *pnl.Kitchen) { out, err = k.Report(period) })
	return out, err
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	out, err := s.report(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReportCSV(w http.ResponseWriter, r *http.Request) {
	out, err := s.report(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="brand-pnl-%s.csv"`, out.Period))
	// The status line has gone with the first byte; a failed write can only
	// stop, and the owner downloads again. Nothing is changed by an export.
	_ = pnl.WriteReportCSV(w, out)
}

type trendResponse struct {
	pnl.Trend
	Warning string `json:"warning,omitempty"`
}

func (s *Server) handleTrend(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := strings.TrimSpace(q.Get("from")), strings.TrimSpace(q.Get("to"))
	for _, p := range []string{from, to} {
		if p == "" {
			continue
		}
		if err := pnl.ValidPeriod(p); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	var out trendResponse
	var err error
	s.store.Read(func(k *pnl.Kitchen) { out.Trend, err = k.Trend(from, to) })
	if err != nil {
		out.Warning = err.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

type kitchenRequest struct {
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

func (s *Server) handlePutKitchen(w http.ResponseWriter, r *http.Request) {
	var in kitchenRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	currency, err := pnl.ParseCurrency(in.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	name := strings.TrimSpace(in.Name)
	if len(name) > 120 {
		writeError(w, http.StatusBadRequest, fmt.Errorf("a kitchen name can be at most 120 characters"))
		return
	}
	if err := s.store.Write(func(k *pnl.Kitchen) error {
		k.Name, k.Currency = name, currency
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutBrand(w http.ResponseWriter, r *http.Request) {
	var in pnl.Brand
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved pnl.Brand
	if err := s.store.Write(func(k *pnl.Kitchen) error {
		var err error
		saved, err = k.PutBrand(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteBrand(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(k *pnl.Kitchen) error { return k.RemoveBrand(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutMonth(w http.ResponseWriter, r *http.Request) {
	var in pnl.Month
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(k *pnl.Kitchen) error { return k.PutMonth(in) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleReportFor(w, in.Period)
}

func (s *Server) handleReportFor(w http.ResponseWriter, period string) {
	var out pnl.Report
	var err error
	s.store.Read(func(k *pnl.Kitchen) { out, err = k.Report(period) })
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteMonth(w http.ResponseWriter, r *http.Request) {
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if err := s.store.Write(func(k *pnl.Kitchen) error {
		if !k.RemoveMonth(period) {
			return fmt.Errorf("there are no figures for %q", period)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": period})
}

func (s *Server) handleStartMonth(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := strings.TrimSpace(q.Get("from")), strings.TrimSpace(q.Get("to"))
	var started pnl.Month
	if err := s.store.Write(func(k *pnl.Kitchen) error {
		if from == "" {
			if err := pnl.ValidPeriod(to); err != nil {
				return err
			}
			if _, exists := k.Month(to); exists {
				return fmt.Errorf("%s already has figures", to)
			}
			// a first month: every brand, one empty line each, no pools yet
			started = pnl.Month{Period: to, Pools: []pnl.CostPool{}}
			for _, b := range k.Brands {
				started.Entries = append(started.Entries, pnl.BrandMonth{BrandID: b.ID, Sales: []pnl.SalesLine{}})
			}
			return k.PutMonth(started)
		}
		var err error
		started, err = k.StartMonth(from, to)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, started)
}

func (s *Server) handleExample(w http.ResponseWriter, r *http.Request) {
	if err := s.store.LoadExample(); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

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
