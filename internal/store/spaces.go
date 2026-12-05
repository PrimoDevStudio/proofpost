package store

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type Space struct {
	ID              int64     `json:"id"`
	Slug            string    `json:"slug"`
	Name            string    `json:"name"`
	Location        string    `json:"location"`
	BrandColor      string    `json:"brandColor"`
	Accent          string    `json:"accent"`
	Heading         string    `json:"heading"`
	Intro           string    `json:"intro"`
	Prompt          string    `json:"prompt"`
	LocationLabel   string    `json:"locationLabel"`
	AllowVideo      bool      `json:"allowVideo"`
	MaxVideoSeconds int       `json:"maxVideoSeconds"`
	ThankYou        string    `json:"thankYou"`
	CreatedAt       time.Time `json:"createdAt"`
	NewCount        int       `json:"newCount"`
}

// ConsentText is the exact sentence the customer agrees to. It is stored
// with each testimonial so later edits to the space do not change what
// someone consented to.
func (sp Space) ConsentText() string {
	return fmt.Sprintf("%s may show this, with my name and %s, on their website and social pages.",
		sp.Name, strings.ToLower(sp.LocationLabel))
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func Slugify(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

func (sp *Space) applyDefaults() {
	if sp.Slug == "" {
		sp.Slug = Slugify(sp.Name)
	}
	if sp.BrandColor == "" {
		sp.BrandColor = "#1f3a5f"
	}
	if sp.Accent == "" {
		sp.Accent = "#f2b134"
	}
	if sp.Heading == "" {
		sp.Heading = "How was your experience with " + sp.Name + "?"
	}
	if sp.Intro == "" {
		sp.Intro = "A few words help other customers decide. About a minute."
	}
	if sp.Prompt == "" {
		sp.Prompt = "What would you tell a friend?"
	}
	if sp.LocationLabel == "" {
		sp.LocationLabel = "Town or neighborhood"
	}
	if sp.MaxVideoSeconds <= 0 {
		sp.MaxVideoSeconds = 90
	}
	if sp.ThankYou == "" {
		sp.ThankYou = "Thank you. We read every one."
	}
}

const spaceCols = `id, slug, name, location, brand_color, accent, heading, intro, prompt, location_label,
	allow_video, max_video_seconds, thank_you, created_at,
	(SELECT COUNT(*) FROM testimonials t WHERE t.space_id = spaces.id AND t.status = 'new')`

func scanSpace(row interface{ Scan(...any) error }) (Space, error) {
	var sp Space
	var created int64
	err := row.Scan(&sp.ID, &sp.Slug, &sp.Name, &sp.Location, &sp.BrandColor, &sp.Accent, &sp.Heading, &sp.Intro,
		&sp.Prompt, &sp.LocationLabel, &sp.AllowVideo, &sp.MaxVideoSeconds, &sp.ThankYou, &created, &sp.NewCount)
	sp.CreatedAt = unix(created)
	return sp, err
}

func (s *Store) CreateSpace(ctx context.Context, sp Space) (Space, error) {
	sp.applyDefaults()
	if sp.Slug == "" {
		return Space{}, fmt.Errorf("a space needs a name")
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO spaces (slug, name, location, brand_color, accent, heading, intro, prompt, location_label,
			allow_video, max_video_seconds, thank_you, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sp.Slug, sp.Name, sp.Location, sp.BrandColor, sp.Accent, sp.Heading, sp.Intro, sp.Prompt, sp.LocationLabel,
		boolInt(sp.AllowVideo), sp.MaxVideoSeconds, sp.ThankYou, s.now())
	if isUnique(err) {
		return Space{}, ErrConflict
	}
	if err != nil {
		return Space{}, wrap("create space", err)
	}
	id, _ := res.LastInsertId()
	return s.Space(ctx, id)
}

func (s *Store) Space(ctx context.Context, id int64) (Space, error) {
	sp, err := scanSpace(s.db.QueryRowContext(ctx, `SELECT `+spaceCols+` FROM spaces WHERE id = ?`, id))
	return sp, notFound(err)
}

func (s *Store) SpaceBySlug(ctx context.Context, slug string) (Space, error) {
	sp, err := scanSpace(s.db.QueryRowContext(ctx, `SELECT `+spaceCols+` FROM spaces WHERE slug = ?`, slug))
	return sp, notFound(err)
}

func (s *Store) Spaces(ctx context.Context) ([]Space, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+spaceCols+` FROM spaces ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Space{}
	for rows.Next() {
		sp, err := scanSpace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (s *Store) UpdateSpace(ctx context.Context, sp Space) (Space, error) {
	sp.Slug = Slugify(sp.Slug)
	sp.applyDefaults()
	res, err := s.db.ExecContext(ctx, `
		UPDATE spaces SET slug = ?, name = ?, location = ?, brand_color = ?, accent = ?, heading = ?, intro = ?,
			prompt = ?, location_label = ?, allow_video = ?, max_video_seconds = ?, thank_you = ?
		WHERE id = ?`,
		sp.Slug, sp.Name, sp.Location, sp.BrandColor, sp.Accent, sp.Heading, sp.Intro, sp.Prompt, sp.LocationLabel,
		boolInt(sp.AllowVideo), sp.MaxVideoSeconds, sp.ThankYou, sp.ID)
	if isUnique(err) {
		return Space{}, ErrConflict
	}
	if err != nil {
		return Space{}, wrap("update space", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Space{}, ErrNotFound
	}
	return s.Space(ctx, sp.ID)
}

// Request is a named collection link, e.g. one per job type, so the page can
// ask about the specific work and the inbox shows where each reply came from.
type Request struct {
	ID          int64     `json:"id"`
	SpaceID     int64     `json:"spaceId"`
	Code        string    `json:"code"`
	Label       string    `json:"label"`
	Heading     string    `json:"heading"`
	Views       int       `json:"views"`
	Submissions int       `json:"submissions"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (s *Store) CreateRequest(ctx context.Context, spaceID int64, label, heading string) (Request, error) {
	code := Slugify(label)
	if code == "" {
		code = Token(5)
	}
	for attempt := 0; ; attempt++ {
		c := code
		if attempt > 0 {
			c = code + "-" + Token(2)
		}
		res, err := s.db.ExecContext(ctx, `INSERT INTO requests (space_id, code, label, heading, created_at) VALUES (?, ?, ?, ?, ?)`,
			spaceID, c, label, heading, s.now())
		if isUnique(err) && attempt < 5 {
			continue
		}
		if err != nil {
			return Request{}, wrap("create request", err)
		}
		id, _ := res.LastInsertId()
		return s.request(ctx, `r.id = ?`, id)
	}
}

const requestSelect = `SELECT r.id, r.space_id, r.code, r.label, r.heading, r.views, r.created_at,
	(SELECT COUNT(*) FROM testimonials t WHERE t.request_id = r.id) FROM requests r WHERE `

func scanRequest(row interface{ Scan(...any) error }) (Request, error) {
	var r Request
	var created int64
	err := row.Scan(&r.ID, &r.SpaceID, &r.Code, &r.Label, &r.Heading, &r.Views, &created, &r.Submissions)
	r.CreatedAt = unix(created)
	return r, err
}

func (s *Store) request(ctx context.Context, where string, arg any) (Request, error) {
	r, err := scanRequest(s.db.QueryRowContext(ctx, requestSelect+where, arg))
	return r, notFound(err)
}

func (s *Store) RequestByCode(ctx context.Context, spaceID int64, code string) (Request, error) {
	r, err := scanRequest(s.db.QueryRowContext(ctx, requestSelect+`r.space_id = ? AND r.code = ?`, spaceID, code))
	return r, notFound(err)
}

func (s *Store) Requests(ctx context.Context, spaceID int64) ([]Request, error) {
	rows, err := s.db.QueryContext(ctx, requestSelect+`r.space_id = ? ORDER BY r.created_at DESC, r.id DESC`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CountRequestView(ctx context.Context, id int64) {
	s.db.ExecContext(ctx, `UPDATE requests SET views = views + 1 WHERE id = ?`, id)
}

func (s *Store) DeleteRequest(ctx context.Context, spaceID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM requests WHERE id = ? AND space_id = ?`, id, spaceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
