package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/dye-house-recipe-batch-lot-manager/internal/dye"
)

// maxBodyBytes caps every request body. The interface never sends anything
// near this.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and nothing goes out.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	today func() string
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(),
		today: func() string { return time.Now().Format(time.DateOnly) }}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Recipes are a dye house's trade secret; a stray page in another tab must
	// not be able to read them.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/card", s.handleCard)
	s.mux.HandleFunc("GET /api/report", s.handleReport)
	s.mux.HandleFunc("GET /api/search", s.handleSearch)

	s.mux.HandleFunc("PUT /api/chemical", s.handlePutChemical)
	s.mux.HandleFunc("DELETE /api/chemical", s.handleDeleteChemical)
	s.mux.HandleFunc("PUT /api/recipe", s.handlePutRecipe)
	s.mux.HandleFunc("DELETE /api/recipe", s.handleDeleteRecipe)
	s.mux.HandleFunc("POST /api/batch", s.handleIssueBatch)
	s.mux.HandleFunc("PUT /api/batch", s.handleRecordResult)
	s.mux.HandleFunc("DELETE /api/batch", s.handleDeleteBatch)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type recipeView struct {
	dye.Recipe
	Stats    dye.RecipeStats `json:"stats"`
	Findings []dye.Finding   `json:"findings"`
	Swatch   string          `json:"swatch"` // the screen colour to paint: the swatch, else the standard
}

type stateResponse struct {
	Today     string         `json:"today"`
	DataFile  string         `json:"dataFile"`
	Settings  dye.Settings   `json:"settings"`
	Chemicals []dye.Chemical `json:"chemicals"`
	Recipes   []recipeView   `json:"recipes"`
	Batches   []dye.Batch    `json:"batches"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.today(), DataFile: s.store.Path(),
		Chemicals: []dye.Chemical{}, Recipes: []recipeView{}, Batches: []dye.Batch{}}
	s.store.Read(func(b *dye.Book) {
		out.Settings = b.Settings
		out.Chemicals = append(out.Chemicals, b.Chemicals...)
		for _, rec := range b.Recipes {
			view := recipeView{Recipe: rec, Stats: b.Stats(rec.Code), Findings: b.CheckRecipe(rec), Swatch: rec.Hex}
			if view.Swatch == "" && rec.Lab != nil {
				view.Swatch = dye.LabToHex(*rec.Lab)
			}
			out.Recipes = append(out.Recipes, view)
		}
		// Newest lot first: the log is read from the top.
		for i := len(b.Batches) - 1; i >= 0; i-- {
			out.Batches = append(out.Batches, b.Batches[i])
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kg, err := dye.ParseDec(q.Get("kg"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("weight of goods: %w", err))
		return
	}
	var card dye.Card
	s.store.Read(func(b *dye.Book) {
		rec, ok := b.FindRecipe(q.Get("recipe"))
		if !ok {
			err = fmt.Errorf("no recipe %q", q.Get("recipe"))
			return
		}
		card, err = b.BuildCard(rec, dye.KgToMass(kg))
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	var rep dye.Report
	var err error
	s.store.Read(func(b *dye.Book) { rep, err = b.Report(r.URL.Query().Get("lot")) })
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := dye.SearchQuery{Hex: q.Get("hex"), Text: q.Get("q"), Substrate: q.Get("substrate")}
	if q.Get("l") != "" || q.Get("a") != "" || q.Get("b") != "" {
		var lab dye.Lab
		var err error
		for _, f := range []struct {
			key string
			dst *float64
		}{{"l", &lab.L}, {"a", &lab.A}, {"b", &lab.B}} {
			if *f.dst, err = strconv.ParseFloat(strings.TrimSpace(q.Get(f.key)), 64); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("give all three of L*, a* and b* as numbers (%s is %q)", f.key, q.Get(f.key)))
				return
			}
		}
		query.Lab = &lab
	}
	if raw := q.Get("limit"); raw != "" {
		query.Limit, _ = strconv.Atoi(raw)
	}
	var hits []dye.Hit
	var err error
	s.store.Read(func(b *dye.Book) { hits, err = b.Search(query) })
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits})
}

// ---------- writes ----------

func (s *Server) handlePutChemical(w http.ResponseWriter, r *http.Request) {
	var in dye.Chemical
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved dye.Chemical
	if err := s.store.Write(func(b *dye.Book) error {
		var err error
		saved, err = b.PutChemical(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteChemical(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(b *dye.Book) error { return b.RemoveChemical(id) }); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutRecipe(w http.ResponseWriter, r *http.Request) {
	var in dye.Recipe
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved dye.Recipe
	if err := s.store.Write(func(b *dye.Book) error {
		var err error
		saved, err = b.PutRecipe(in, s.today())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteRecipe(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if err := s.store.Write(func(b *dye.Book) error { return b.RemoveRecipe(code) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": code})
}

func (s *Server) handleIssueBatch(w http.ResponseWriter, r *http.Request) {
	var in dye.IssueRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.Date) == "" {
		in.Date = s.today()
	}
	var batch dye.Batch
	if err := s.store.Write(func(b *dye.Book) error {
		var err error
		batch, err = b.IssueBatch(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

// weighedLine is a weighed amount as the dyer types it: grams.
type weighedLine struct {
	Chemical string `json:"chemical"`
	Grams    string `json:"grams"`
}

// resultRequest is ResultUpdate in the units the interface uses: grams for
// weights and litres for the bath, both as exact decimal text.
type resultRequest struct {
	Lot       string        `json:"lot"`
	Status    string        `json:"status"`
	Weighed   []weighedLine `json:"weighed"`
	Litres    string        `json:"litres"`
	Steps     []dye.Step    `json:"steps"`
	Additions []weighedLine `json:"additions"`
	ResultLab *dye.Lab      `json:"resultLab"`
	ResultHex string        `json:"resultHex"`
	Notes     *string       `json:"notes"`
}

func toActual(in []weighedLine, what string) ([]dye.ActualLine, error) {
	out := []dye.ActualLine{}
	for _, l := range in {
		if strings.TrimSpace(l.Grams) == "" {
			continue
		}
		mg, err := dye.ParseGrams(l.Grams)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", what, l.Chemical, err)
		}
		out = append(out, dye.ActualLine{Chemical: strings.TrimSpace(l.Chemical), Mg: mg})
	}
	return out, nil
}

func (s *Server) handleRecordResult(w http.ResponseWriter, r *http.Request) {
	var in resultRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	u := dye.ResultUpdate{Lot: in.Lot, Status: in.Status, Steps: in.Steps, ResultLab: in.ResultLab, ResultHex: in.ResultHex, Notes: in.Notes}
	var err error
	if u.Weighed, err = toActual(in.Weighed, "weighed"); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if u.Additions, err = toActual(in.Additions, "addition"); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	litres, err := dye.ParseDec(in.Litres)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("bath volume: %w", err))
		return
	}
	u.LiquorML = dye.MulDiv(int64(litres), 1000, dye.DecScale)

	var rep dye.Report
	if err := s.store.Write(func(b *dye.Book) error {
		if _, err := b.RecordResult(u); err != nil {
			return err
		}
		rep, err = b.Report(u.Lot)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleDeleteBatch(w http.ResponseWriter, r *http.Request) {
	lot := r.URL.Query().Get("lot")
	if err := s.store.Write(func(b *dye.Book) error { return b.RemoveBatch(lot) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": lot})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in dye.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Restricted == nil {
		in.Restricted = []dye.Restricted{}
	}
	if err := s.store.Write(func(b *dye.Book) error {
		if err := in.Validate(); err != nil {
			return err
		}
		b.Settings = in
		b.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("the request was empty")
		}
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
