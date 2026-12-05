package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	StatusNew      = "new"
	StatusApproved = "approved"
	StatusHidden   = "hidden"

	KindText  = "text"
	KindVideo = "video"

	VideoProcessing = "processing"
	VideoReady      = "ready"
	VideoFailed     = "failed"
)

type Testimonial struct {
	ID             int64      `json:"id"`
	SpaceID        int64      `json:"spaceId"`
	RequestID      *int64     `json:"requestId"`
	RequestLabel   string     `json:"requestLabel"`
	Status         string     `json:"status"`
	Kind           string     `json:"kind"`
	Rating         int        `json:"rating"`
	Body           string     `json:"body"`
	AuthorName     string     `json:"authorName"`
	AuthorLocation string     `json:"authorLocation"`
	AuthorEmail    string     `json:"authorEmail,omitempty"`
	ConsentText    string     `json:"consentText"`
	ConsentAt      time.Time  `json:"consentAt"`
	Source         string     `json:"source"`
	VideoFile      string     `json:"videoFile,omitempty"`
	PosterFile     string     `json:"posterFile,omitempty"`
	VideoSeconds   int        `json:"videoSeconds"`
	VideoState     string     `json:"videoState,omitempty"`
	Featured       bool       `json:"featured"`
	Tags           []string   `json:"tags"`
	IPHash         string     `json:"-"`
	CreatedAt      time.Time  `json:"createdAt"`
	ReviewedAt     *time.Time `json:"reviewedAt"`
	Widgets        []int64    `json:"widgets"`
}

type ValidationError map[string]string

func (v ValidationError) Error() string {
	parts := make([]string, 0, len(v))
	for k, msg := range v {
		parts = append(parts, k+": "+msg)
	}
	return strings.Join(parts, "; ")
}

const (
	maxBody = 2000
	maxName = 80
)

// Validate checks a testimonial before it is stored. Consent is required:
// nothing is saved without the customer agreeing to the exact wording.
func (t *Testimonial) Validate() error {
	t.Body = strings.TrimSpace(t.Body)
	t.AuthorName = strings.TrimSpace(t.AuthorName)
	t.AuthorLocation = strings.TrimSpace(t.AuthorLocation)
	t.AuthorEmail = strings.TrimSpace(t.AuthorEmail)

	errs := ValidationError{}
	if t.AuthorName == "" {
		errs["authorName"] = "Add your name so people know who said it."
	} else if utf8.RuneCountInString(t.AuthorName) > maxName {
		errs["authorName"] = "That name is too long."
	}
	if utf8.RuneCountInString(t.AuthorLocation) > maxName {
		errs["authorLocation"] = "That is too long."
	}
	if t.Rating < 0 || t.Rating > 5 {
		errs["rating"] = "Ratings go from 1 to 5."
	}
	switch t.Kind {
	case KindText:
		if t.Body == "" {
			errs["body"] = "Write a sentence or two."
		}
	case KindVideo:
		if t.VideoFile == "" {
			errs["video"] = "The video did not upload. Try again."
		}
	default:
		errs["kind"] = "Unknown testimonial type."
	}
	if utf8.RuneCountInString(t.Body) > maxBody {
		errs["body"] = fmt.Sprintf("Keep it under %d characters.", maxBody)
	}
	if strings.TrimSpace(t.ConsentText) == "" {
		errs["consent"] = "Please confirm we can show this."
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (s *Store) AddTestimonial(ctx context.Context, t Testimonial) (Testimonial, error) {
	if err := t.Validate(); err != nil {
		return Testimonial{}, err
	}
	if t.Status == "" {
		t.Status = StatusNew
	}
	if t.Source == "" {
		t.Source = "form"
	}
	now := s.now()
	consentAt := now
	if !t.ConsentAt.IsZero() {
		consentAt = t.ConsentAt.Unix()
	}
	created := now
	if !t.CreatedAt.IsZero() {
		created = t.CreatedAt.Unix()
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO testimonials (space_id, request_id, status, kind, rating, body, author_name, author_location,
			author_email, consent_text, consent_at, source, video_file, poster_file, video_seconds, video_state,
			featured, tags, ip_hash, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.SpaceID, t.RequestID, t.Status, t.Kind, t.Rating, t.Body, t.AuthorName, t.AuthorLocation, t.AuthorEmail,
		t.ConsentText, consentAt, t.Source, t.VideoFile, t.PosterFile, t.VideoSeconds, t.VideoState,
		boolInt(t.Featured), joinTags(t.Tags), t.IPHash, created)
	if err != nil {
		return Testimonial{}, wrap("add testimonial", err)
	}
	id, _ := res.LastInsertId()
	if t.Status == StatusApproved {
		if err := s.autoAdd(ctx, t.SpaceID, id); err != nil {
			return Testimonial{}, err
		}
	}
	return s.Testimonial(ctx, id)
}

const testimonialCols = `t.id, t.space_id, t.request_id, COALESCE(r.label, ''), t.status, t.kind, t.rating, t.body,
	t.author_name, t.author_location, t.author_email, t.consent_text, t.consent_at, t.source, t.video_file,
	t.poster_file, t.video_seconds, t.video_state, t.featured, t.tags, t.ip_hash, t.created_at, t.reviewed_at`

const testimonialFrom = ` FROM testimonials t LEFT JOIN requests r ON r.id = t.request_id `

func scanTestimonial(row interface{ Scan(...any) error }) (Testimonial, error) {
	var t Testimonial
	var reqID sql.NullInt64
	var consentAt, created int64
	var reviewed sql.NullInt64
	var tags string
	err := row.Scan(&t.ID, &t.SpaceID, &reqID, &t.RequestLabel, &t.Status, &t.Kind, &t.Rating, &t.Body,
		&t.AuthorName, &t.AuthorLocation, &t.AuthorEmail, &t.ConsentText, &consentAt, &t.Source, &t.VideoFile,
		&t.PosterFile, &t.VideoSeconds, &t.VideoState, &t.Featured, &tags, &t.IPHash, &created, &reviewed)
	if err != nil {
		return t, err
	}
	if reqID.Valid {
		t.RequestID = &reqID.Int64
	}
	if reviewed.Valid {
		r := unix(reviewed.Int64)
		t.ReviewedAt = &r
	}
	t.ConsentAt = unix(consentAt)
	t.CreatedAt = unix(created)
	t.Tags = splitTags(tags)
	t.Widgets = []int64{}
	return t, nil
}

func (s *Store) Testimonial(ctx context.Context, id int64) (Testimonial, error) {
	t, err := scanTestimonial(s.db.QueryRowContext(ctx, `SELECT `+testimonialCols+testimonialFrom+`WHERE t.id = ?`, id))
	if err != nil {
		return t, notFound(err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT widget_id FROM widget_items WHERE testimonial_id = ? ORDER BY widget_id`, id)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var w int64
		rows.Scan(&w)
		t.Widgets = append(t.Widgets, w)
	}
	return t, rows.Err()
}

type Filter struct {
	Status string
	Tag    string
	Query  string
	Limit  int
	Offset int
}

func (s *Store) Testimonials(ctx context.Context, spaceID int64, f Filter) ([]Testimonial, error) {
	where := []string{"t.space_id = ?"}
	args := []any{spaceID}
	if f.Status != "" {
		where = append(where, "t.status = ?")
		args = append(args, f.Status)
	}
	if f.Tag != "" {
		where = append(where, "(',' || t.tags || ',') LIKE ?")
		args = append(args, "%,"+f.Tag+",%")
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, "(t.body LIKE ? OR t.author_name LIKE ? OR t.author_location LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	args = append(args, f.Limit, max(f.Offset, 0))

	rows, err := s.db.QueryContext(ctx, `SELECT `+testimonialCols+testimonialFrom+
		`WHERE `+strings.Join(where, " AND ")+` ORDER BY t.created_at DESC, t.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, wrap("list testimonials", err)
	}
	defer rows.Close()
	out := []Testimonial{}
	for rows.Next() {
		t, err := scanTestimonial(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) StatusCounts(ctx context.Context, spaceID int64) (map[string]int, error) {
	out := map[string]int{StatusNew: 0, StatusApproved: 0, StatusHidden: 0}
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM testimonials WHERE space_id = ? GROUP BY status`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		rows.Scan(&k, &n)
		out[k] = n
	}
	return out, rows.Err()
}

func (s *Store) Tags(ctx context.Context, spaceID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tags FROM testimonials WHERE space_id = ? AND tags != ''`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	out := []string{}
	for rows.Next() {
		var raw string
		rows.Scan(&raw)
		for _, t := range splitTags(raw) {
			if !seen[strings.ToLower(t)] {
				seen[strings.ToLower(t)] = true
				out = append(out, t)
			}
		}
	}
	return out, rows.Err()
}

// SetStatus approves, hides or resets a testimonial. Approving adds it to
// every widget of the space that has auto-add switched on.
func (s *Store) SetStatus(ctx context.Context, id int64, status string) (Testimonial, error) {
	switch status {
	case StatusNew, StatusApproved, StatusHidden:
	default:
		return Testimonial{}, ValidationError{"status": "Unknown status."}
	}
	t, err := s.Testimonial(ctx, id)
	if err != nil {
		return t, err
	}
	if t.Status == status {
		return t, nil
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE testimonials SET status = ?, reviewed_at = ? WHERE id = ?`, status, s.now(), id); err != nil {
		return t, wrap("set status", err)
	}
	if status == StatusApproved && t.ReviewedAt == nil {
		if err := s.autoAdd(ctx, t.SpaceID, id); err != nil {
			return t, err
		}
	}
	return s.Testimonial(ctx, id)
}

type Patch struct {
	Featured *bool
	Tags     *[]string
	Widgets  *[]int64
}

func (s *Store) PatchTestimonial(ctx context.Context, id int64, p Patch) (Testimonial, error) {
	t, err := s.Testimonial(ctx, id)
	if err != nil {
		return t, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()

	if p.Featured != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE testimonials SET featured = ? WHERE id = ?`, boolInt(*p.Featured), id); err != nil {
			return t, err
		}
	}
	if p.Tags != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE testimonials SET tags = ? WHERE id = ?`, joinTags(*p.Tags), id); err != nil {
			return t, err
		}
	}
	if p.Widgets != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM widget_items WHERE testimonial_id = ?`, id); err != nil {
			return t, err
		}
		for _, w := range *p.Widgets {
			// Only widgets of the same space; anything else is silently ignored.
			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO widget_items (widget_id, testimonial_id)
				SELECT id, ? FROM widgets WHERE id = ? AND space_id = ?`, id, w, t.SpaceID); err != nil {
				return t, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return t, err
	}
	return s.Testimonial(ctx, id)
}

func (s *Store) SetVideo(ctx context.Context, id int64, file, poster string, seconds int, state string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE testimonials SET video_file = ?, poster_file = ?, video_seconds = ?, video_state = ? WHERE id = ?`,
		file, poster, seconds, state, id)
	return err
}

func (s *Store) DeleteTestimonial(ctx context.Context, id int64) (Testimonial, error) {
	t, err := s.Testimonial(ctx, id)
	if err != nil {
		return t, err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM testimonials WHERE id = ?`, id)
	return t, err
}

// RecentFromIP counts submissions from one hashed address, for rate limiting.
func (s *Store) RecentFromIP(ctx context.Context, ipHash string, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM testimonials WHERE ip_hash = ? AND created_at > ?`, ipHash, since.Unix()).Scan(&n)
	return n, err
}

func (s *Store) autoAdd(ctx context.Context, spaceID, testimonialID int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO widget_items (widget_id, testimonial_id)
		SELECT id, ? FROM widgets WHERE space_id = ? AND auto_add = 1`, testimonialID, spaceID)
	return wrap("auto add", err)
}

func splitTags(raw string) []string {
	out := []string{}
	for _, t := range strings.Split(raw, ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func joinTags(tags []string) string {
	seen := map[string]bool{}
	clean := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(strings.ReplaceAll(t, ",", " "))
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		clean = append(clean, t)
	}
	return strings.Join(clean, ",")
}

func IsValidation(err error) (ValidationError, bool) {
	var v ValidationError
	ok := errors.As(err, &v)
	return v, ok
}

// PendingVideos lists videos that still need processing, e.g. after a restart.
func (s *Store) PendingVideos(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM testimonials WHERE kind = 'video' AND video_state = 'processing' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
