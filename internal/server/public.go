package server

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/primodevstudio/proofpost/internal/media"
	"github.com/primodevstudio/proofpost/internal/store"
)

type publicSpace struct {
	Slug            string `json:"slug"`
	Name            string `json:"name"`
	Location        string `json:"location"`
	BrandColor      string `json:"brandColor"`
	Accent          string `json:"accent"`
	Heading         string `json:"heading"`
	Intro           string `json:"intro"`
	Prompt          string `json:"prompt"`
	LocationLabel   string `json:"locationLabel"`
	AllowVideo      bool   `json:"allowVideo"`
	MaxVideoSeconds int    `json:"maxVideoSeconds"`
	MaxVideoMB      int64  `json:"maxVideoMb"`
	ThankYou        string `json:"thankYou"`
	ConsentText     string `json:"consentText"`
	Request         string `json:"request,omitempty"`
}

func (s *Server) publicSpace(w http.ResponseWriter, r *http.Request) {
	sp, err := s.Store.SpaceBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	out := publicSpace{
		Slug: sp.Slug, Name: sp.Name, Location: sp.Location, BrandColor: sp.BrandColor, Accent: sp.Accent,
		Heading: sp.Heading, Intro: sp.Intro, Prompt: sp.Prompt, LocationLabel: sp.LocationLabel,
		AllowVideo: sp.AllowVideo && s.Media != nil && !s.Demo, MaxVideoSeconds: sp.MaxVideoSeconds, MaxVideoMB: s.MaxVideoMB,
		ThankYou: sp.ThankYou, ConsentText: sp.ConsentText(),
	}
	if code := r.URL.Query().Get("r"); code != "" {
		if req, err := s.Store.RequestByCode(r.Context(), sp.ID, code); err == nil {
			out.Request = req.Code
			if req.Heading != "" {
				out.Heading = req.Heading
			}
			s.Store.CountRequestView(r.Context(), req.ID)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// submit accepts the public form as multipart, so a video can come with it.
func (s *Server) submit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sp, err := s.Store.SpaceBySlug(ctx, r.PathValue("slug"))
	if err != nil {
		s.writeStoreError(w, err)
		return
	}

	ipHash := s.ipHash(r)
	if n, err := s.Store.RecentFromIP(ctx, ipHash, s.Now().Add(-time.Hour)); err == nil && n >= s.SubmitLimit {
		writeError(w, http.StatusTooManyRequests, "You have sent a few already. Try again later.")
		return
	}

	limit := s.MaxVideoMB<<20 + 1<<20
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("That video is over %d MB. Record a shorter one.", s.MaxVideoMB))
			return
		}
		writeError(w, http.StatusBadRequest, "The form could not be read. Try again.")
		return
	}
	defer r.MultipartForm.RemoveAll()

	// Bots fill in every field, people never see this one.
	if r.FormValue("website") != "" {
		writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
		return
	}

	rating, _ := strconv.Atoi(r.FormValue("rating"))
	t := store.Testimonial{
		SpaceID:        sp.ID,
		Kind:           r.FormValue("kind"),
		Rating:         rating,
		Body:           r.FormValue("body"),
		AuthorName:     r.FormValue("name"),
		AuthorLocation: r.FormValue("location"),
		AuthorEmail:    r.FormValue("email"),
		IPHash:         ipHash,
		Source:         "form",
	}
	if r.FormValue("consent") == "yes" {
		t.ConsentText = sp.ConsentText()
	}
	if code := r.FormValue("request"); code != "" {
		if req, err := s.Store.RequestByCode(ctx, sp.ID, code); err == nil {
			t.RequestID = &req.ID
		}
	}

	if t.Kind == store.KindVideo {
		if !sp.AllowVideo || s.Media == nil || s.Demo {
			writeError(w, http.StatusBadRequest, "Video testimonials are switched off.")
			return
		}
		// Check the rest of the form before keeping a large file.
		t.VideoFile = "pending"
		if err := t.Validate(); err != nil {
			s.writeStoreError(w, err)
			return
		}
		file, _, err := r.FormFile("video")
		if err != nil {
			s.writeStoreError(w, store.ValidationError{"video": "The video did not upload. Try again."})
			return
		}
		name, err := s.Media.Save(file, s.MaxVideoMB<<20)
		file.Close()
		if err != nil {
			if errors.Is(err, media.ErrType) {
				s.writeStoreError(w, store.ValidationError{"video": "That file type is not supported. Record in the browser or upload an MP4."})
				return
			}
			s.Log.Error("saving video", "err", err)
			s.writeStoreError(w, store.ValidationError{"video": "The video could not be saved. Try again."})
			return
		}
		seconds, _ := strconv.Atoi(r.FormValue("seconds"))
		t.VideoFile = name
		t.VideoSeconds = min(max(seconds, 0), sp.MaxVideoSeconds+5)
		t.VideoState = store.VideoProcessing
	}

	saved, err := s.Store.AddTestimonial(ctx, t)
	if err != nil {
		if t.VideoFile != "" {
			s.Media.Remove(t.VideoFile)
		}
		s.writeStoreError(w, err)
		return
	}
	if saved.Kind == store.KindVideo {
		s.Enqueue(saved.ID)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "thankYou": sp.ThankYou})
}

type feedResponse struct {
	Kind     string               `json:"kind"`
	Settings store.WidgetSettings `json:"settings"`
	Business string               `json:"business"`
	Location string               `json:"location"`
	Average  float64              `json:"average"`
	Rated    int                  `json:"rated"`
	Items    []store.PublicItem   `json:"items"`
	Media    string               `json:"media"`
}

func (s *Server) widgetFeed(w http.ResponseWriter, r *http.Request) {
	// The feed is embedded on customers' own sites.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	wd, err := s.Store.WidgetByToken(r.Context(), r.PathValue("token"))
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	sp, err := s.Store.Space(r.Context(), wd.SpaceID)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	feed, err := s.Store.Feed(r.Context(), wd)
	if err != nil {
		s.writeStoreError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, feedResponse{
		Kind: wd.Kind, Settings: wd.Settings, Business: sp.Name, Location: sp.Location,
		Average: feed.Average, Rated: feed.Rated, Items: feed.Items, Media: s.base(r) + "/media/",
	})
}

func (s *Server) base(r *http.Request) string {
	if s.PublicURL != "" {
		return strings.TrimRight(s.PublicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil || (s.TrustProxy && r.Header.Get("X-Forwarded-Proto") == "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) embed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Write(s.EmbedScript)
}

var widgetPage = template.Must(template.New("w").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.Title}}</title>
<style>html,body{margin:0}</style>
</head>
<body>
<div data-proofpost="{{.Token}}"></div>
<script src="{{.Base}}/embed.js" async></script>
</body>
</html>`))

// widgetPage renders a widget on its own, for previews and iframe embeds.
func (s *Server) widgetPage(w http.ResponseWriter, r *http.Request) {
	wd, err := s.Store.WidgetByToken(r.Context(), r.PathValue("token"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	widgetPage.Execute(w, map[string]string{"Title": wd.Name, "Token": wd.Token, "Base": s.base(r)})
}

func (s *Server) media(w http.ResponseWriter, r *http.Request) {
	if s.Media == nil {
		http.NotFound(w, r)
		return
	}
	path, ok := s.Media.Path(r.PathValue("file"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// ServeContent handles range requests, which video players rely on.
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

// Enqueue schedules a video for processing.
func (s *Server) Enqueue(id int64) {
	select {
	case s.jobs <- id:
	default:
		go func() { s.jobs <- id }()
	}
}

// Work processes videos until ctx ends. Recordings left half-done by a
// restart are picked up again first.
func (s *Server) Work(ctx context.Context) {
	go s.requeue(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-s.jobs:
			s.process(ctx, id)
		}
	}
}

func (s *Server) requeue(ctx context.Context) {
	ids, err := s.Store.PendingVideos(ctx)
	if err != nil {
		s.Log.Error("listing pending videos", "err", err)
		return
	}
	for _, id := range ids {
		s.Enqueue(id)
	}
}

func (s *Server) process(ctx context.Context, id int64) {
	t, err := s.Store.Testimonial(ctx, id)
	if err != nil || t.VideoState != store.VideoProcessing {
		return
	}
	res, err := s.Media.Process(ctx, t.VideoFile, t.VideoSeconds)
	if err != nil {
		s.Log.Error("processing video", "testimonial", id, "err", err)
		s.Store.SetVideo(ctx, id, t.VideoFile, "", t.VideoSeconds, store.VideoFailed)
		return
	}
	if err := s.Store.SetVideo(ctx, id, res.Video, res.Poster, res.Seconds, store.VideoReady); err != nil {
		s.Log.Error("saving processed video", "testimonial", id, "err", err)
	}
}
