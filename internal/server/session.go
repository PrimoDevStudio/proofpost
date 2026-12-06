package server

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/primodevstudio/proofpost/internal/store"
)

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.UserCount(r.Context())
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needsSetup": n == 0, "demo": s.Demo})
}

// setup creates the first account on a fresh install. Once any account
// exists it is closed; further accounts are added from the command line.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Business string `json:"business"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if n, _ := s.Store.UserCount(r.Context()); n > 0 {
		writeError(w, http.StatusForbidden, "This install is already set up.")
		return
	}
	fields := store.ValidationError{}
	in.Email = strings.TrimSpace(in.Email)
	if strings.TrimSpace(in.Name) == "" {
		fields["name"] = "Add your name."
	}
	if !strings.Contains(in.Email, "@") {
		fields["email"] = "Add a valid email address."
	}
	if len(in.Password) < 10 {
		fields["password"] = "Use at least 10 characters."
	}
	if strings.TrimSpace(in.Business) == "" {
		fields["business"] = "Add your business name."
	}
	if len(fields) > 0 {
		s.writeStoreError(w, fields)
		return
	}
	u, err := s.Store.CreateUser(r.Context(), in.Email, strings.TrimSpace(in.Name), in.Password)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	if _, err := s.Store.CreateSpace(r.Context(), store.Space{Name: strings.TrimSpace(in.Business), AllowVideo: true}); err != nil {
		s.writeStoreError(w, err)
		return
	}
	s.startSession(w, r, u)
}

type attempts struct {
	sync.Mutex
	m map[string][]time.Time
}

// tooManyLogins allows ten attempts per address per fifteen minutes.
func (s *Server) tooManyLogins(r *http.Request) bool {
	key := s.clientIP(r)
	now := s.Now()
	s.logins.Lock()
	defer s.logins.Unlock()
	if s.logins.m == nil {
		s.logins.m = map[string][]time.Time{}
	}
	recent := s.logins.m[key][:0]
	for _, t := range s.logins.m[key] {
		if now.Sub(t) < 15*time.Minute {
			recent = append(recent, t)
		}
	}
	s.logins.m[key] = append(recent, now)
	return len(recent) >= 10
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if s.tooManyLogins(r) {
		writeError(w, http.StatusTooManyRequests, "Too many attempts. Try again in a few minutes.")
		return
	}
	u, ok := s.Store.Authenticate(r.Context(), strings.TrimSpace(in.Email), in.Password)
	if !ok {
		writeError(w, http.StatusUnauthorized, "That email and password do not match.")
		return
	}
	s.startSession(w, r, u)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u store.User) {
	token, err := s.Store.CreateSession(r.Context(), u.ID, sessionTTL)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil || strings.HasPrefix(s.PublicURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.Store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, r.Context().Value(ctxKey{}).(store.User))
}
