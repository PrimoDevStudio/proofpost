package store

import (
	"context"
	"testing"
	"time"
)

func newStore(t *testing.T) (*Store, Space) {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	clock := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
	sp, err := s.CreateSpace(context.Background(), Space{Name: "Northside Plumbing", Location: "Portland, OR", AllowVideo: true})
	if err != nil {
		t.Fatal(err)
	}
	return s, sp
}

func text(sp Space, name, body string, rating int) Testimonial {
	return Testimonial{SpaceID: sp.ID, Kind: KindText, AuthorName: name, Body: body, Rating: rating, ConsentText: sp.ConsentText()}
}

func TestSpaceDefaults(t *testing.T) {
	_, sp := newStore(t)
	if sp.Slug != "northside-plumbing" {
		t.Errorf("slug = %q", sp.Slug)
	}
	want := "Northside Plumbing may show this, with my name and town or neighborhood, on their website and social pages."
	if sp.ConsentText() != want {
		t.Errorf("consent = %q", sp.ConsentText())
	}
}

func TestTestimonialNeedsConsent(t *testing.T) {
	s, sp := newStore(t)
	tm := text(sp, "Hannah K.", "Came the same afternoon.", 4)
	tm.ConsentText = ""
	_, err := s.AddTestimonial(context.Background(), tm)
	v, ok := IsValidation(err)
	if !ok || v["consent"] == "" {
		t.Fatalf("err = %v", err)
	}
}

func TestValidation(t *testing.T) {
	s, sp := newStore(t)
	cases := map[string]Testimonial{
		"authorName": text(sp, "  ", "Body", 5),
		"body":       text(sp, "Tom", "   ", 5),
		"rating":     text(sp, "Tom", "Body", 7),
		"video":      {SpaceID: sp.ID, Kind: KindVideo, AuthorName: "Tom", ConsentText: "ok"},
	}
	for field, tm := range cases {
		_, err := s.AddTestimonial(context.Background(), tm)
		if v, ok := IsValidation(err); !ok || v[field] == "" {
			t.Errorf("%s: err = %v", field, err)
		}
	}
}

func TestApprovingAddsToAutoWidgetsOnce(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	wall, _ := s.CreateWidget(ctx, Widget{SpaceID: sp.ID, Name: "Homepage wall", Kind: WidgetWall, AutoAdd: true})
	carousel, _ := s.CreateWidget(ctx, Widget{SpaceID: sp.ID, Name: "Water heaters", Kind: WidgetCarousel})

	tm, err := s.AddTestimonial(ctx, text(sp, "Hannah K.", "Came the same afternoon.", 4))
	if err != nil {
		t.Fatal(err)
	}
	if tm.Status != StatusNew || len(tm.Widgets) != 0 {
		t.Fatalf("new testimonial = %+v", tm)
	}

	tm, _ = s.SetStatus(ctx, tm.ID, StatusApproved)
	if len(tm.Widgets) != 1 || tm.Widgets[0] != wall.ID {
		t.Fatalf("widgets after approve = %v", tm.Widgets)
	}

	// Removing it from the wall, hiding and approving again must not put it back.
	empty := []int64{carousel.ID}
	s.PatchTestimonial(ctx, tm.ID, Patch{Widgets: &empty})
	s.SetStatus(ctx, tm.ID, StatusHidden)
	tm, _ = s.SetStatus(ctx, tm.ID, StatusApproved)
	if len(tm.Widgets) != 1 || tm.Widgets[0] != carousel.ID {
		t.Fatalf("widgets after re-approve = %v", tm.Widgets)
	}
}

func TestNewAutoWidgetStartsWithApprovedTestimonials(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	approved, _ := s.AddTestimonial(ctx, text(sp, "Hannah K.", "Came the same afternoon.", 5))
	s.SetStatus(ctx, approved.ID, StatusApproved)
	pending, _ := s.AddTestimonial(ctx, text(sp, "Owen P.", "Still waiting on the invoice.", 3))

	wall, err := s.CreateWidget(ctx, Widget{SpaceID: sp.ID, Name: "Wall", Kind: WidgetWall, AutoAdd: true})
	if err != nil {
		t.Fatal(err)
	}
	if wall.Items != 1 {
		t.Fatalf("items = %d, want only the approved one", wall.Items)
	}
	manual, _ := s.CreateWidget(ctx, Widget{SpaceID: sp.ID, Name: "Hand picked", Kind: WidgetCard})
	if manual.Items != 0 {
		t.Fatalf("manual widget items = %d", manual.Items)
	}
	if tm, _ := s.Testimonial(ctx, pending.ID); len(tm.Widgets) != 0 {
		t.Fatalf("pending testimonial landed in %v", tm.Widgets)
	}

	// Turning auto-add on later catches up; saving again does not undo a removal.
	manual.AutoAdd = true
	manual, _ = s.UpdateWidget(ctx, manual)
	if manual.Items != 1 {
		t.Fatalf("after switching auto-add on, items = %d", manual.Items)
	}
	none := []int64{wall.ID}
	s.PatchTestimonial(ctx, approved.ID, Patch{Widgets: &none})
	manual.Name = "Renamed"
	manual, _ = s.UpdateWidget(ctx, manual)
	if manual.Items != 0 {
		t.Fatalf("saving re-added a removed testimonial, items = %d", manual.Items)
	}
}

func TestWidgetsFromOtherSpacesAreIgnored(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	other, _ := s.CreateSpace(ctx, Space{Name: "Other Co"})
	foreign, _ := s.CreateWidget(ctx, Widget{SpaceID: other.ID, Name: "Theirs", Kind: WidgetWall})
	tm, _ := s.AddTestimonial(ctx, text(sp, "Tom", "Good", 5))

	ids := []int64{foreign.ID}
	tm, err := s.PatchTestimonial(ctx, tm.ID, Patch{Widgets: &ids})
	if err != nil {
		t.Fatal(err)
	}
	if len(tm.Widgets) != 0 {
		t.Fatalf("widgets = %v", tm.Widgets)
	}
}

func TestFeedShowsApprovedFeaturedFirstAndAverages(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	w, _ := s.CreateWidget(ctx, Widget{SpaceID: sp.ID, Name: "Wall", Kind: WidgetWall, AutoAdd: true})

	a, _ := s.AddTestimonial(ctx, text(sp, "First", "Older", 5))
	b, _ := s.AddTestimonial(ctx, text(sp, "Second", "Newer", 4))
	c, _ := s.AddTestimonial(ctx, text(sp, "Third", "Unrated", 0))
	hidden, _ := s.AddTestimonial(ctx, text(sp, "Hidden", "Nope", 1))
	pending, _ := s.AddTestimonial(ctx, text(sp, "Pending", "Not yet", 1))
	video, _ := s.AddTestimonial(ctx, Testimonial{SpaceID: sp.ID, Kind: KindVideo, AuthorName: "Marco", VideoFile: "x.webm",
		VideoState: VideoProcessing, Rating: 5, ConsentText: sp.ConsentText()})

	for _, id := range []int64{a.ID, b.ID, c.ID, hidden.ID, video.ID} {
		s.SetStatus(ctx, id, StatusApproved)
	}
	s.SetStatus(ctx, hidden.ID, StatusHidden)
	yes := true
	s.PatchTestimonial(ctx, a.ID, Patch{Featured: &yes})
	_ = pending

	feed, err := s.Feed(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, it := range feed.Items {
		names = append(names, it.Name)
	}
	if got := len(names); got != 3 || names[0] != "First" || names[1] != "Third" || names[2] != "Second" {
		t.Fatalf("items = %v", names)
	}
	// 5, 4 and the processing video's 5 count; unrated ones do not.
	if feed.Average != 4.7 || feed.Rated != 3 {
		t.Errorf("average = %v from %d", feed.Average, feed.Rated)
	}

	s.SetVideo(ctx, video.ID, "x.mp4", "x.jpg", 41, VideoReady)
	feed, _ = s.Feed(ctx, w)
	if len(feed.Items) != 4 || feed.Items[1].Video != "x.mp4" {
		t.Fatalf("after processing: %+v", feed.Items)
	}
}

func TestWidgetSettingsAreSanitised(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	ws := DefaultWidgetSettings()
	ws.Background = "red;}body{display:none"
	ws.Highlights = []string{"#fff", "url(x)"}
	ws.MaxColumns = 12
	w, err := s.CreateWidget(ctx, Widget{SpaceID: sp.ID, Name: "Wall", Kind: WidgetWall, Settings: ws})
	if err != nil {
		t.Fatal(err)
	}
	if w.Settings.Background != "#f3efe8" || len(w.Settings.Highlights) != 1 || w.Settings.MaxColumns != 3 {
		t.Fatalf("settings = %+v", w.Settings)
	}
}

func TestImportLandsInInbox(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	im, err := s.ImportRows(ctx, sp.ID, "reviews.csv", "Consent", []ImportRow{
		{Line: 2, Name: "Tom S.", Body: "Fixed price.", Rating: 5},
		{Line: 3, Name: "Lukas W.", Body: "Third time.", Date: time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)},
	}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if im.RowsAdded != 2 || im.RowsSkipped != 4 {
		t.Errorf("import = %+v", im)
	}
	list, _ := s.Testimonials(ctx, sp.ID, Filter{Status: StatusNew})
	if len(list) != 2 || list[0].Source != "csv" {
		t.Fatalf("list = %+v", list)
	}
	if list[1].CreatedAt.Format("2006-01-02") != "2025-09-01" {
		t.Errorf("created = %v", list[1].CreatedAt)
	}
	if list[0].ConsentText != `Imported from reviews.csv, line 2. The "Consent" column says the customer agreed to it being shown.` {
		t.Errorf("consent = %q", list[0].ConsentText)
	}
}

func TestFiltersAndCounts(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	a, _ := s.AddTestimonial(ctx, text(sp, "Hannah", "Water heater burst", 4))
	s.AddTestimonial(ctx, text(sp, "Tom", "Drain cleared", 5))
	tags := []string{"Water heaters", "Emergency", "water heaters"}
	a, _ = s.PatchTestimonial(ctx, a.ID, Patch{Tags: &tags})
	if len(a.Tags) != 2 {
		t.Errorf("tags = %v", a.Tags)
	}
	s.SetStatus(ctx, a.ID, StatusApproved)

	if got, _ := s.Testimonials(ctx, sp.ID, Filter{Tag: "Emergency"}); len(got) != 1 {
		t.Errorf("tag filter = %d", len(got))
	}
	if got, _ := s.Testimonials(ctx, sp.ID, Filter{Query: "drain"}); len(got) != 1 || got[0].AuthorName != "Tom" {
		t.Errorf("search = %+v", got)
	}
	counts, _ := s.StatusCounts(ctx, sp.ID)
	if counts[StatusNew] != 1 || counts[StatusApproved] != 1 || counts[StatusHidden] != 0 {
		t.Errorf("counts = %v", counts)
	}
}

func TestRequests(t *testing.T) {
	ctx := context.Background()
	s, sp := newStore(t)
	r1, _ := s.CreateRequest(ctx, sp.ID, "Water heater replacement", "How did the water heater replacement go?")
	r2, _ := s.CreateRequest(ctx, sp.ID, "Water heater replacement", "")
	if r1.Code != "water-heater-replacement" || r2.Code == r1.Code {
		t.Fatalf("codes = %q, %q", r1.Code, r2.Code)
	}
	tm := text(sp, "Hannah", "Great", 5)
	tm.RequestID = &r1.ID
	tm, _ = s.AddTestimonial(ctx, tm)
	if tm.RequestLabel != "Water heater replacement" {
		t.Errorf("label = %q", tm.RequestLabel)
	}
	s.CountRequestView(ctx, r1.ID)
	got, _ := s.RequestByCode(ctx, sp.ID, r1.Code)
	if got.Views != 1 || got.Submissions != 1 {
		t.Errorf("request = %+v", got)
	}
}

func TestSessions(t *testing.T) {
	ctx := context.Background()
	s, _ := newStore(t)
	u, err := s.CreateUser(ctx, "owner@example.com", "Owner", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, "OWNER@example.com", "Again", "x"); err != ErrConflict {
		t.Errorf("duplicate err = %v", err)
	}
	if _, ok := s.Authenticate(ctx, "owner@example.com", "wrong"); ok {
		t.Error("wrong password accepted")
	}
	if _, ok := s.Authenticate(ctx, "nobody@example.com", "x"); ok {
		t.Error("unknown user accepted")
	}
	got, ok := s.Authenticate(ctx, "Owner@Example.com", "correct horse")
	if !ok || got.ID != u.ID {
		t.Fatal("login failed")
	}
	tok, _ := s.CreateSession(ctx, u.ID, time.Hour)
	if su, err := s.SessionUser(ctx, tok); err != nil || su.ID != u.ID {
		t.Fatalf("session = %v, %v", su, err)
	}
	s.DeleteSession(ctx, tok)
	if _, err := s.SessionUser(ctx, tok); err != ErrNotFound {
		t.Errorf("after logout err = %v", err)
	}
}
