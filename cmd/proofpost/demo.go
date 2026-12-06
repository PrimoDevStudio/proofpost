package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/primodevstudio/proofpost/internal/media"
	"github.com/primodevstudio/proofpost/internal/store"
)

type demoItem struct {
	name, location, body string
	rating               int
	status               string
	daysAgo              int
	tags                 []string
	featured             bool
	request              string
	video                bool
	seconds              int
}

var demoItems = []demoItem{
	{name: "Hannah K.", location: "Sellwood", rating: 4, status: store.StatusNew, daysAgo: 0, request: "water-heater-replacement",
		body: "Dan came out the same afternoon our water heater burst, explained the options without pushing the expensive one, and left the ceiling cleaner than he found it."},
	{name: "Marco R.", location: "Hawthorne", rating: 5, status: store.StatusApproved, daysAgo: 1, video: true, seconds: 41, tags: []string{"Leaks"},
		body: "Leak behind the wall, found without breaking tiles"},
	{name: "Claire Dubois", location: "Alberta Arts", rating: 5, status: store.StatusApproved, daysAgo: 5, tags: []string{"Remodels"},
		body: "Fair quote, on time, and they sent photos of the work before closing up the ceiling."},
	{name: "Tom S.", location: "Laurelhurst", rating: 5, status: store.StatusApproved, daysAgo: 9, tags: []string{"Water heaters"},
		body: "Booked online at 7am, plumber here by 10. Fixed price, no surprises on the invoice, and he showed me how to drain the tank myself next time."},
	{name: "Rachel P.", location: "Sellwood", rating: 5, status: store.StatusApproved, daysAgo: 12, featured: true, tags: []string{"Water heaters", "Emergency"},
		body: "They explained the options without pushing the expensive one, and left the basement cleaner than they found it."},
	{name: "Priya N.", location: "St Johns", rating: 5, status: store.StatusApproved, daysAgo: 15, tags: []string{"Emergency"},
		body: "Answered the phone on a Sunday night."},
	{name: "Lukas W.", location: "Pearl District", rating: 5, status: store.StatusApproved, daysAgo: 20, featured: true,
		body: "Third time using them. They remember our house and what was done last time."},
	{name: "Sofia M.", location: "Westmoreland", rating: 4, status: store.StatusApproved, daysAgo: 24, tags: []string{"Water heaters"}, request: "water-heater-replacement",
		body: "Water heater replaced the same day, and they handled the insurance paperwork."},
	{name: "Grace L.", location: "Kenton", rating: 5, status: store.StatusApproved, daysAgo: 31, tags: []string{"Drains"}, request: "drain-cleaning",
		body: "Our kitchen drain had been slow for months. Twenty minutes with a camera, a clear explanation of what was in there, and it has been fine since."},
	{name: "Owen T.", location: "Montavilla", rating: 5, status: store.StatusApproved, daysAgo: 38,
		body: "Polite, quick, wore shoe covers without being asked."},
	{name: "Mei Chen", location: "Richmond", rating: 5, status: store.StatusApproved, daysAgo: 44, tags: []string{"Remodels"},
		body: "We used Northside for the rough-in on our bathroom remodel. The inspector passed it first time and our contractor asked for their number."},
	{name: "Jonas B.", location: "Woodstock", rating: 4, status: store.StatusApproved, daysAgo: 52, tags: []string{"Leaks"},
		body: "Found a slow leak under the slab that two other companies missed. Not cheap, but they showed me exactly why."},
	{name: "Rafael G.", location: "Foster-Powell", rating: 5, status: store.StatusApproved, daysAgo: 60, tags: []string{"Drains"},
		body: "Main line backed up on Thanksgiving morning. They came anyway."},
	{name: "Amira S.", location: "Brooklyn", rating: 3, status: store.StatusHidden, daysAgo: 64,
		body: "Good work but arrived an hour after the window they gave me."},
	{name: "Ellen V.", location: "Irvington", rating: 5, status: store.StatusNew, daysAgo: 2, request: "drain-cleaning",
		body: "Quick and tidy. Would use again."},
	{name: "Noah P.", location: "Buckman", rating: 5, status: store.StatusNew, daysAgo: 3,
		body: "Fixed a running toilet and a dripping shower valve in one visit and charged for one call-out."},
}

func demo() error {
	st, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()

	if spaces, _ := st.Spaces(ctx); len(spaces) > 0 {
		return errors.New("demo data only loads into an empty install; point PROOFPOST_DATA at a new folder")
	}

	if n, _ := st.UserCount(ctx); n == 0 {
		if _, err := st.CreateUser(ctx, "demo@example.com", "Demo", "proofpost-demo"); err != nil {
			return err
		}
		fmt.Println("Log in with demo@example.com / proofpost-demo")
	}

	sp, err := st.CreateSpace(ctx, store.Space{
		Name: "Northside Plumbing", Location: "Portland, OR", AllowVideo: true,
		Heading:       "How did we do?",
		Intro:         "A few words help neighbors decide. About a minute.",
		Prompt:        "What would you tell a neighbor?",
		LocationLabel: "Neighborhood",
		ThankYou:      "Thank you. Dan and the team read every one.",
	})
	if err != nil {
		return err
	}

	requests := map[string]int64{}
	for _, r := range []struct{ label, heading string }{
		{"Water heater replacement", "How did the water heater replacement go?"},
		{"Drain cleaning", "How did the drain cleaning go?"},
	} {
		req, err := st.CreateRequest(ctx, sp.ID, r.label, r.heading)
		if err != nil {
			return err
		}
		requests[req.Code] = req.ID
	}

	wall, err := st.CreateWidget(ctx, store.Widget{SpaceID: sp.ID, Name: "Homepage wall", Kind: store.WidgetWall, AutoAdd: true})
	if err != nil {
		return err
	}
	carouselSettings := store.DefaultWidgetSettings()
	carouselSettings.Heading = "Water heater customers"
	carouselSettings.ShowAverage = false
	carouselSettings.ShowRating = true
	carouselSettings.Background = "#ffffff"
	carouselSettings.Card = "#f3efe8"
	carousel, err := st.CreateWidget(ctx, store.Widget{SpaceID: sp.ID, Name: "Water heater services", Kind: store.WidgetCarousel, Settings: carouselSettings})
	if err != nil {
		return err
	}
	cardSettings := store.DefaultWidgetSettings()
	cardSettings.Heading = ""
	cardSettings.Background = "#ffffff"
	if _, err := st.CreateWidget(ctx, store.Widget{SpaceID: sp.ID, Name: "Quote page card", Kind: store.WidgetCard, Settings: cardSettings}); err != nil {
		return err
	}

	lib, _ := media.New(filepath.Join(dataDir(), "media"), slog.Default())
	now := time.Now()
	for _, d := range demoItems {
		t := store.Testimonial{
			SpaceID: sp.ID, Kind: store.KindText, Rating: d.rating, Body: d.body,
			AuthorName: d.name, AuthorLocation: d.location, ConsentText: sp.ConsentText(),
			CreatedAt: now.Add(-time.Duration(d.daysAgo)*24*time.Hour - 3*time.Hour), Tags: d.tags,
		}
		t.ConsentAt = t.CreatedAt
		if id, ok := requests[d.request]; ok {
			t.RequestID = &id
		}
		if d.video {
			file, poster, ok := demoVideo(lib, d.seconds)
			if !ok {
				continue
			}
			t.Kind, t.VideoFile, t.PosterFile, t.VideoSeconds, t.VideoState = store.KindVideo, file, poster, d.seconds, store.VideoReady
		}
		saved, err := st.AddTestimonial(ctx, t)
		if err != nil {
			return fmt.Errorf("%s: %w", d.name, err)
		}
		if d.status != store.StatusNew {
			if _, err := st.SetStatus(ctx, saved.ID, d.status); err != nil {
				return err
			}
		}
		if d.featured {
			yes := true
			st.PatchTestimonial(ctx, saved.ID, store.Patch{Featured: &yes})
		}
		if d.status == store.StatusApproved && contains(d.tags, "Water heaters") {
			ids := []int64{wall.ID, carousel.ID}
			st.PatchTestimonial(ctx, saved.ID, store.Patch{Widgets: &ids})
		}
	}

	fmt.Println("Demo data loaded for Northside Plumbing.")
	return nil
}

// demoVideo renders a short placeholder clip so the wall has a video card.
// It needs ffmpeg; without it the video testimonial is left out.
func demoVideo(lib *media.Library, seconds int) (string, string, bool) {
	if lib == nil || lib.FFmpeg == "" {
		return "", "", false
	}
	name := store.Token(12)
	video, poster := name+".mp4", name+".jpg"
	run := func(args ...string) error {
		return exec.Command(lib.FFmpeg, append([]string{"-hide_banner", "-loglevel", "error", "-y"}, args...)...).Run()
	}
	err := run("-f", "lavfi", "-i", fmt.Sprintf("color=c=0xc8b9a3:s=720x960:d=%d,format=yuv420p", seconds),
		"-f", "lavfi", "-i", fmt.Sprintf("anullsrc=r=44100:cl=mono:d=%d", seconds),
		"-shortest", "-c:v", "libx264", "-preset", "veryfast", "-c:a", "aac", "-movflags", "+faststart",
		filepath.Join(lib.Dir, video))
	if err != nil {
		return "", "", false
	}
	if err := run("-i", filepath.Join(lib.Dir, video), "-frames:v", "1", filepath.Join(lib.Dir, poster)); err != nil {
		poster = ""
	}
	return video, poster, true
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// resetDemo empties the data folder and loads the demo data again.
func resetDemo() error {
	dir := dataDir()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return demo()
}

// nextReset is the next 03:00 UTC after now.
func nextReset(now time.Time) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, time.UTC)
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}
