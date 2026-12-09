// Package web serves the JSON API and the embedded single-page frontend.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"github.com/kleinsmk/swell-view-web/internal/service"
	"github.com/kleinsmk/swell-view-web/internal/spots"
	"github.com/kleinsmk/swell-view-web/internal/surfline"
)

//go:embed static
var staticFS embed.FS

type server struct {
	svc   *service.Service
	store *spots.Store
}

func NewServer(svc *service.Service, store *spots.Store) http.Handler {
	s := &server{svc: svc, store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/spots", s.listSpots)
	mux.HandleFunc("POST /api/spots", s.addSpot)
	mux.HandleFunc("DELETE /api/spots/{id}", s.removeSpot)
	mux.HandleFunc("GET /api/search", s.search)
	mux.HandleFunc("GET /api/forecast/{id}", s.forecast)
	sub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func validID(id string) bool { return len(id) == 24 && surfline.ExtractSpotID(id) == id }

func (s *server) listSpots(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.store.All())
}

func (s *server) addSpot(w http.ResponseWriter, r *http.Request) {
	var sp spots.Spot
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&sp); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	sp.ID = strings.TrimSpace(sp.ID)
	if !validID(sp.ID) {
		writeErr(w, http.StatusBadRequest, "id must be a 24-character Surfline spot id")
		return
	}
	if strings.TrimSpace(sp.Name) == "" {
		sp.Name = sp.ID
	}
	added, err := s.store.Add(sp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not save spot: "+err.Error())
		return
	}
	if !added {
		writeErr(w, http.StatusConflict, sp.Name+" is already in your spots")
		return
	}
	writeJSON(w, http.StatusCreated, sp)
}

func (s *server) removeSpot(w http.ResponseWriter, r *http.Request) {
	switch err := s.store.Remove(r.PathValue("id")); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, spots.ErrDefault):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, spots.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeErr(w, http.StatusBadRequest, "q is required")
		return
	}
	res, err := s.svc.Search(r.Context(), q)
	if err != nil {
		log.Printf("search %q: %v", q, err)
		writeErr(w, http.StatusBadGateway, "search failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) forecast(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeErr(w, http.StatusBadRequest, "invalid spot id")
		return
	}
	f, err := s.svc.Forecast(r.Context(), id, r.URL.Query().Get("refresh") == "1")
	if err != nil {
		log.Printf("forecast %s: %v", id, err)
		writeErr(w, http.StatusBadGateway, "could not load forecast: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}
