package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/primodevstudio/proofpost/internal/media"
	"github.com/primodevstudio/proofpost/internal/store"
)

type env struct {
	t      *testing.T
	srv    *Server
	http   *httptest.Server
	client *http.Client
	space  store.Space
}

func setup(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	lib, err := media.New(t.TempDir(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	lib.FFmpeg = "" // keep tests independent of the machine
	srv := New(st, lib)
	srv.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	srv.Secret = "test"
	srv.EmbedScript = []byte("/* widget */")

	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	jar, _ := cookiejar.New(nil)
	return &env{t: t, srv: srv, http: hs, client: &http.Client{Jar: jar}}
}

func (e *env) do(method, path string, body any, headers ...string) (*http.Response, map[string]any) {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.http.URL+path, r)
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return e.send(req)
}

func (e *env) send(req *http.Request) (*http.Response, map[string]any) {
	e.t.Helper()
	res, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{"_raw": string(raw)}
	}
	return res, out
}

// signIn runs first-time setup, which also creates the first space.
func (e *env) signIn() {
	e.t.Helper()
	res, body := e.do("POST", "/api/setup", map[string]string{
		"name": "Dana", "email": "owner@example.com", "password": "long enough password", "business": "Northside Plumbing",
	})
	if res.StatusCode != 200 {
		e.t.Fatalf("setup: %d %v", res.StatusCode, body)
	}
	spaces, _ := e.srv.Store.Spaces(context.Background())
	e.space = spaces[0]
}

func (e *env) submit(fields map[string]string, video []byte) (*http.Response, map[string]any) {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	if video != nil {
		fw, _ := mw.CreateFormFile("video", "clip.webm")
		fw.Write(video)
	}
	mw.Close()
	req, _ := http.NewRequest("POST", e.http.URL+"/api/public/spaces/"+e.space.Slug+"/testimonials", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return e.send(req)
}

func TestSetupOnlyOnce(t *testing.T) {
	e := setup(t)
	_, body := e.do("GET", "/api/setup", nil)
	if body["needsSetup"] != true {
		t.Fatalf("setup status = %v", body)
	}
	res, body := e.do("POST", "/api/setup", map[string]string{"name": "", "email": "x", "password": "short", "business": ""})
	if res.StatusCode != 422 || len(body["fields"].(map[string]any)) != 4 {
		t.Fatalf("validation = %d %v", res.StatusCode, body)
	}
	e.signIn()
	res, _ = e.do("POST", "/api/setup", map[string]string{"name": "Eve", "email": "eve@example.com", "password": "long enough password", "business": "Mine"})
	if res.StatusCode != 403 {
		t.Fatalf("second setup = %d", res.StatusCode)
	}
}

func TestDashboardNeedsLogin(t *testing.T) {
	e := setup(t)
	e.signIn()
	res, _ := e.do("GET", "/api/spaces", nil)
	if res.StatusCode != 200 {
		t.Fatalf("signed in = %d", res.StatusCode)
	}
	e.do("POST", "/api/logout", nil)
	res, _ = e.do("GET", "/api/spaces", nil)
	if res.StatusCode != 401 {
		t.Fatalf("after logout = %d", res.StatusCode)
	}

	res, _ = e.do("POST", "/api/login", map[string]string{"email": "owner@example.com", "password": "nope"})
	if res.StatusCode != 401 {
		t.Fatalf("bad login = %d", res.StatusCode)
	}
	res, _ = e.do("POST", "/api/login", map[string]string{"email": "owner@example.com", "password": "long enough password"})
	if res.StatusCode != 200 {
		t.Fatalf("login = %d", res.StatusCode)
	}
	cookie := res.Header.Get("Set-Cookie")
	if !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "SameSite=Lax") {
		t.Errorf("cookie = %s", cookie)
	}
}

func TestCrossSiteWritesAreRefused(t *testing.T) {
	e := setup(t)
	e.signIn()
	res, _ := e.do("POST", "/api/spaces", map[string]string{"name": "Evil"}, "Origin", "https://evil.example")
	if res.StatusCode != 403 {
		t.Fatalf("cross-site = %d", res.StatusCode)
	}
	u, _ := url.Parse(e.http.URL)
	res, _ = e.do("POST", "/api/spaces", map[string]string{"name": "Second shop"}, "Origin", "http://"+u.Host)
	if res.StatusCode != 201 {
		t.Fatalf("same-site = %d", res.StatusCode)
	}
}

func TestPublicSubmission(t *testing.T) {
	e := setup(t)
	e.signIn()
	ctx := context.Background()
	req, _ := e.srv.Store.CreateRequest(ctx, e.space.ID, "Water heater replacement", "How did the water heater replacement go?")

	_, page := e.do("GET", "/api/public/spaces/"+e.space.Slug+"?r="+req.Code, nil)
	if page["heading"] != "How did the water heater replacement go?" || page["request"] != req.Code {
		t.Fatalf("page = %v", page)
	}

	res, body := e.submit(map[string]string{"kind": "text", "name": "Hannah K.", "body": "Same afternoon.", "rating": "4"}, nil)
	if res.StatusCode != 422 || body["fields"].(map[string]any)["consent"] == nil {
		t.Fatalf("without consent = %d %v", res.StatusCode, body)
	}

	res, body = e.submit(map[string]string{
		"kind": "text", "name": "Hannah K.", "location": "Sellwood", "body": "Same afternoon.",
		"rating": "4", "consent": "yes", "request": req.Code,
	}, nil)
	if res.StatusCode != 201 {
		t.Fatalf("submit = %d %v", res.StatusCode, body)
	}

	list, _ := e.srv.Store.Testimonials(ctx, e.space.ID, store.Filter{})
	if len(list) != 1 {
		t.Fatalf("stored = %d", len(list))
	}
	got := list[0]
	if got.Status != store.StatusNew || got.ConsentText != e.space.ConsentText() || got.RequestLabel != "Water heater replacement" || got.IPHash == "" {
		t.Errorf("stored = %+v", got)
	}
}

func TestHoneypotIsSilentlyDropped(t *testing.T) {
	e := setup(t)
	e.signIn()
	res, _ := e.submit(map[string]string{"kind": "text", "name": "Bot", "body": "Buy now", "consent": "yes", "website": "http://spam"}, nil)
	if res.StatusCode != 201 {
		t.Fatalf("status = %d", res.StatusCode)
	}
	if list, _ := e.srv.Store.Testimonials(context.Background(), e.space.ID, store.Filter{}); len(list) != 0 {
		t.Fatalf("bot submission stored")
	}
}

func TestSubmissionsAreRateLimited(t *testing.T) {
	e := setup(t)
	e.signIn()
	e.srv.SubmitLimit = 2
	for i := 0; i < 2; i++ {
		if res, _ := e.submit(map[string]string{"kind": "text", "name": "Tom", "body": "Good", "consent": "yes"}, nil); res.StatusCode != 201 {
			t.Fatalf("submit %d = %d", i, res.StatusCode)
		}
	}
	if res, _ := e.submit(map[string]string{"kind": "text", "name": "Tom", "body": "Good", "consent": "yes"}, nil); res.StatusCode != 429 {
		t.Fatalf("third = %d", res.StatusCode)
	}
}

func webm() []byte {
	return append([]byte{0x1a, 0x45, 0xdf, 0xa3}, bytes.Repeat([]byte{0}, 2048)...)
}

func TestVideoSubmission(t *testing.T) {
	e := setup(t)
	e.signIn()
	ctx := context.Background()

	res, body := e.submit(map[string]string{"kind": "video", "name": "Marco R.", "consent": "yes", "seconds": "41"}, []byte("not a video at all"))
	if res.StatusCode != 422 || body["fields"].(map[string]any)["video"] == nil {
		t.Fatalf("bad file = %d %v", res.StatusCode, body)
	}

	res, body = e.submit(map[string]string{"kind": "video", "name": "Marco R.", "consent": "yes", "seconds": "41", "rating": "5"}, webm())
	if res.StatusCode != 201 {
		t.Fatalf("video = %d %v", res.StatusCode, body)
	}
	list, _ := e.srv.Store.Testimonials(ctx, e.space.ID, store.Filter{})
	tm := list[0]
	if tm.VideoState != store.VideoProcessing || !strings.HasSuffix(tm.VideoFile, ".webm") {
		t.Fatalf("stored = %+v", tm)
	}

	e.srv.process(ctx, tm.ID)
	tm, _ = e.srv.Store.Testimonial(ctx, tm.ID)
	if tm.VideoState != store.VideoReady || tm.VideoSeconds != 41 {
		t.Fatalf("after processing = %+v", tm)
	}

	req, _ := http.NewRequest("GET", e.http.URL+"/media/"+tm.VideoFile, nil)
	req.Header.Set("Range", "bytes=0-3")
	res, _ = e.send(req)
	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("range request = %d", res.StatusCode)
	}
	if res, _ := e.do("GET", "/media/..%2Fproofpost.db", nil); res.StatusCode != 404 {
		t.Fatalf("traversal = %d", res.StatusCode)
	}
}

func TestVideoTooLarge(t *testing.T) {
	e := setup(t)
	e.signIn()
	e.srv.MaxVideoMB = 1
	big := append(webm(), bytes.Repeat([]byte{1}, 3<<20)...)
	res, _ := e.submit(map[string]string{"kind": "video", "name": "Marco", "consent": "yes"}, big)
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestWidgetFeedIsPublicAndClean(t *testing.T) {
	e := setup(t)
	e.signIn()
	ctx := context.Background()
	w, _ := e.srv.Store.CreateWidget(ctx, store.Widget{SpaceID: e.space.ID, Name: "Wall", Kind: store.WidgetWall, AutoAdd: true})
	tm, _ := e.srv.Store.AddTestimonial(ctx, store.Testimonial{SpaceID: e.space.ID, Kind: store.KindText, AuthorName: "Tom S.",
		AuthorEmail: "tom@example.com", Body: "Fixed price.", Rating: 5, ConsentText: e.space.ConsentText(), IPHash: "abc"})
	e.srv.Store.AddTestimonial(ctx, store.Testimonial{SpaceID: e.space.ID, Kind: store.KindText, AuthorName: "Not approved",
		Body: "Pending", ConsentText: e.space.ConsentText()})
	e.srv.Store.SetStatus(ctx, tm.ID, store.StatusApproved)

	anon := &http.Client{}
	res, err := anon.Get(e.http.URL + "/api/public/widgets/" + w.Token)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Error("missing CORS header")
	}
	text := string(raw)
	if strings.Contains(text, "tom@example.com") || strings.Contains(text, "abc") || strings.Contains(text, "Not approved") {
		t.Fatalf("feed leaks data: %s", text)
	}
	var feed feedResponse
	json.Unmarshal(raw, &feed)
	if len(feed.Items) != 1 || feed.Business != "Northside Plumbing" || feed.Average != 5 {
		t.Fatalf("feed = %+v", feed)
	}

	res, _ = anon.Get(e.http.URL + "/w/" + w.Token)
	page, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(page), `data-proofpost="`+w.Token+`"`) {
		t.Fatalf("widget page = %s", page)
	}
}

func TestModeration(t *testing.T) {
	e := setup(t)
	e.signIn()
	ctx := context.Background()
	w, _ := e.srv.Store.CreateWidget(ctx, store.Widget{SpaceID: e.space.ID, Name: "Carousel", Kind: store.WidgetCarousel})
	tm, _ := e.srv.Store.AddTestimonial(ctx, store.Testimonial{SpaceID: e.space.ID, Kind: store.KindText, AuthorName: "Tom",
		Body: "Good", ConsentText: "ok"})
	path := "/api/testimonials/" + itoa(tm.ID)

	res, body := e.do("POST", path+"/status", map[string]string{"status": "approved"})
	if res.StatusCode != 200 || body["status"] != "approved" {
		t.Fatalf("approve = %d %v", res.StatusCode, body)
	}
	res, body = e.do("PATCH", path, map[string]any{"featured": true, "tags": []string{"Drains"}, "widgets": []int64{w.ID}})
	if res.StatusCode != 200 || body["featured"] != true || len(body["widgets"].([]any)) != 1 {
		t.Fatalf("patch = %d %v", res.StatusCode, body)
	}
	_, list := e.do("GET", "/api/spaces/"+itoa(e.space.ID)+"/testimonials?status=approved", nil)
	if counts := list["counts"].(map[string]any); counts["approved"].(float64) != 1 {
		t.Fatalf("counts = %v", counts)
	}
	res, _ = e.do("DELETE", path, nil)
	if res.StatusCode != 204 {
		t.Fatalf("delete = %d", res.StatusCode)
	}
}

func TestCSVImport(t *testing.T) {
	e := setup(t)
	e.signIn()
	upload := func(query, csv string) (*http.Response, map[string]any) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", "reviews.csv")
		fw.Write([]byte(csv))
		mw.Close()
		req, _ := http.NewRequest("POST", e.http.URL+"/api/spaces/"+itoa(e.space.ID)+"/imports"+query, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return e.send(req)
	}

	res, body := upload("", "name,text\nTom,Great\n")
	if res.StatusCode != 422 || !strings.Contains(body["error"].(string), "consent column") {
		t.Fatalf("no consent column = %d %v", res.StatusCode, body)
	}

	csv := "name,text,rating,consent\nTom,Great,5,yes\nAna,Fine,4,no\n"
	res, body = upload("?preview=1", csv)
	if res.StatusCode != 200 || body["rows"].(float64) != 1 || len(body["skipped"].([]any)) != 1 {
		t.Fatalf("preview = %d %v", res.StatusCode, body)
	}
	if list, _ := e.srv.Store.Testimonials(context.Background(), e.space.ID, store.Filter{}); len(list) != 0 {
		t.Fatal("preview stored rows")
	}

	res, body = upload("", csv)
	if res.StatusCode != 201 {
		t.Fatalf("import = %d %v", res.StatusCode, body)
	}
	list, _ := e.srv.Store.Testimonials(context.Background(), e.space.ID, store.Filter{Status: store.StatusNew})
	if len(list) != 1 || list[0].Source != "csv" {
		t.Fatalf("imported = %+v", list)
	}
}

func TestLoginThrottle(t *testing.T) {
	e := setup(t)
	e.signIn()
	e.srv.Now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	var last int
	for i := 0; i < 11; i++ {
		res, _ := e.do("POST", "/api/login", map[string]string{"email": "owner@example.com", "password": "wrong"})
		last = res.StatusCode
	}
	if last != 429 {
		t.Fatalf("11th attempt = %d", last)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestDemoModeTurnsOffVideo(t *testing.T) {
	e := setup(t)
	e.signIn()
	e.srv.Demo = true

	_, page := e.do("GET", "/api/public/spaces/"+e.space.Slug, nil)
	if page["allowVideo"] != false {
		t.Fatalf("allowVideo = %v in demo mode", page["allowVideo"])
	}
	res, _ := e.submit(map[string]string{"kind": "video", "name": "Marco", "consent": "yes"}, webm())
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("video upload in demo mode = %d", res.StatusCode)
	}
	if _, status := e.do("GET", "/api/setup", nil); status["demo"] != true {
		t.Fatalf("setup status = %v", status)
	}
}
