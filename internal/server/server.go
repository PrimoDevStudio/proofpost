// Package server exposes the dashboard API, the public collection endpoints,
// the widget feed and the embed script.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/primodevstudio/proofpost/internal/media"
	"github.com/primodevstudio/proofpost/internal/store"
)

const (
	sessionCookie = "pp_session"
	sessionTTL    = 30 * 24 * time.Hour
)

type Server struct {
	Store       *store.Store
	Media       *media.Library
	Dashboard   fs.FS // built dashboard, may be nil
	EmbedScript []byte
	PublicURL   string
	TrustProxy  bool
	Secret      string // salts hashed IP addresses
	MaxVideoMB  int64
	// Submissions allowed per address per hour on the public form.
	SubmitLimit int
	// Demo turns off video uploads, since a public demo shares one login,
	// and tells the login page to show the demo account.
	Demo bool
	Log  *slog.Logger
	Now  func() time.Time

	jobs   chan int64
	logins attempts
}

func New(st *store.Store, lib *media.Library) *Server {
	return &Server{
		Store:       st,
		Media:       lib,
		MaxVideoMB:  100,
		SubmitLimit: 6,
		Log:         slog.Default(),
		Now:         time.Now,
		jobs:        make(chan int64, 64),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public
	mux.HandleFunc("GET /api/public/spaces/{slug}", s.publicSpace)
	mux.HandleFunc("POST /api/public/spaces/{slug}/testimonials", s.submit)
	mux.HandleFunc("GET /api/public/widgets/{token}", s.widgetFeed)
	mux.HandleFunc("OPTIONS /api/public/widgets/{token}", s.widgetFeed)
	mux.HandleFunc("GET /embed.js", s.embed)
	mux.HandleFunc("GET /w/{token}", s.widgetPage)
	mux.HandleFunc("GET /media/{file}", s.media)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })

	// Session
	mux.HandleFunc("GET /api/setup", s.setupStatus)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)

	// Dashboard
	api := http.NewServeMux()
	api.HandleFunc("GET /api/me", s.me)
	api.HandleFunc("GET /api/spaces", s.listSpaces)
	api.HandleFunc("POST /api/spaces", s.createSpace)
	api.HandleFunc("GET /api/spaces/{id}", s.getSpace)
	api.HandleFunc("PUT /api/spaces/{id}", s.updateSpace)
	api.HandleFunc("GET /api/spaces/{id}/testimonials", s.listTestimonials)
	api.HandleFunc("GET /api/spaces/{id}/tags", s.listTags)
	api.HandleFunc("GET /api/spaces/{id}/requests", s.listRequests)
	api.HandleFunc("POST /api/spaces/{id}/requests", s.createRequest)
	api.HandleFunc("DELETE /api/spaces/{id}/requests/{rid}", s.deleteRequest)
	api.HandleFunc("GET /api/spaces/{id}/widgets", s.listWidgets)
	api.HandleFunc("POST /api/spaces/{id}/widgets", s.createWidget)
	api.HandleFunc("GET /api/spaces/{id}/imports", s.listImports)
	api.HandleFunc("POST /api/spaces/{id}/imports", s.importCSV)
	api.HandleFunc("GET /api/testimonials/{id}", s.getTestimonial)
	api.HandleFunc("POST /api/testimonials/{id}/status", s.setStatus)
	api.HandleFunc("PATCH /api/testimonials/{id}", s.patchTestimonial)
	api.HandleFunc("DELETE /api/testimonials/{id}", s.deleteTestimonial)
	api.HandleFunc("GET /api/widgets/{id}", s.getWidget)
	api.HandleFunc("PUT /api/widgets/{id}", s.updateWidget)
	api.HandleFunc("DELETE /api/widgets/{id}", s.deleteWidget)
	mux.Handle("/api/", s.auth(api))

	if s.Dashboard != nil {
		mux.Handle("/", spa(s.Dashboard))
	}
	return s.sameOrigin(mux)
}

type ctxKey struct{}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Log in to continue.")
			return
		}
		u, err := s.Store.SessionUser(r.Context(), c.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Your session has ended. Log in again.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

// sameOrigin refuses cross-site writes to the dashboard API. The session
// cookie is SameSite=Lax already; this also covers older browsers. The public
// form and widget feed are meant to be used from anywhere and are exempt.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		unsafe := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
		if unsafe && strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/public/") {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host {
					writeError(w, http.StatusForbidden, "Cross-site request refused.")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.TrustProxy {
		if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
			return strings.TrimSpace(strings.Split(fwd, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ipHash lets the form rate-limit by address without storing addresses.
func (s *Server) ipHash(r *http.Request) string {
	sum := sha256.Sum256([]byte(s.Secret + "|" + s.clientIP(r)))
	return hex.EncodeToString(sum[:16])
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeStoreError maps store errors to responses. Validation errors carry
// per-field messages for the form.
func (s *Server) writeStoreError(w http.ResponseWriter, err error) {
	if v, ok := store.IsValidation(err); ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "Check the highlighted fields.", "fields": v})
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "Not found.")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "That is already taken.")
	default:
		s.Log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "Something went wrong.")
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(v)
}

func spa(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if st, err := fs.Stat(dist, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "_nuxt/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, "The dashboard has not been built. Run `make web`.", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}
