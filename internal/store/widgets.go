package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

const (
	WidgetWall     = "wall"
	WidgetCarousel = "carousel"
	WidgetCard     = "card"
)

// WidgetSettings controls how a widget looks. It is stored as JSON so new
// options do not need a migration.
type WidgetSettings struct {
	Heading     string   `json:"heading"`
	Eyebrow     string   `json:"eyebrow"`
	ShowAverage bool     `json:"showAverage"`
	ShowRating  bool     `json:"showRating"`
	MaxColumns  int      `json:"maxColumns"`
	Limit       int      `json:"limit"`
	Background  string   `json:"background"`
	Card        string   `json:"card"`
	Text        string   `json:"text"`
	Muted       string   `json:"muted"`
	Highlights  []string `json:"highlights"`
	Radius      int      `json:"radius"`
	Font        string   `json:"font"`
}

func DefaultWidgetSettings() WidgetSettings {
	return WidgetSettings{
		Heading:     "What our customers say",
		ShowAverage: true,
		ShowRating:  false,
		MaxColumns:  3,
		Limit:       30,
		Background:  "#f3efe8",
		Card:        "#ffffff",
		Text:        "#1a1917",
		Muted:       "#6b6760",
		Highlights:  []string{"#1f3a5f", "#f2b134", "#e8704a"},
		Radius:      16,
		Font:        "system",
	}
}

func (ws *WidgetSettings) clamp() {
	d := DefaultWidgetSettings()
	if ws.MaxColumns < 1 || ws.MaxColumns > 4 {
		ws.MaxColumns = d.MaxColumns
	}
	if ws.Limit < 1 || ws.Limit > 100 {
		ws.Limit = d.Limit
	}
	if ws.Radius < 0 || ws.Radius > 32 {
		ws.Radius = d.Radius
	}
	for _, c := range []*string{&ws.Background, &ws.Card, &ws.Text, &ws.Muted} {
		if !isColor(*c) {
			*c = ""
		}
	}
	if ws.Background == "" {
		ws.Background = d.Background
	}
	if ws.Card == "" {
		ws.Card = d.Card
	}
	if ws.Text == "" {
		ws.Text = d.Text
	}
	if ws.Muted == "" {
		ws.Muted = d.Muted
	}
	clean := ws.Highlights[:0]
	for _, h := range ws.Highlights {
		if isColor(h) {
			clean = append(clean, h)
		}
	}
	ws.Highlights = clean
	if ws.Font != "serif" && ws.Font != "inherit" {
		ws.Font = "system"
	}
}

// isColor accepts #rgb and #rrggbb only; settings end up inside CSS.
func isColor(c string) bool {
	if len(c) != 4 && len(c) != 7 || !strings.HasPrefix(c, "#") {
		return false
	}
	for _, r := range c[1:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

type Widget struct {
	ID        int64          `json:"id"`
	SpaceID   int64          `json:"spaceId"`
	Token     string         `json:"token"`
	Name      string         `json:"name"`
	Kind      string         `json:"kind"`
	AutoAdd   bool           `json:"autoAdd"`
	Settings  WidgetSettings `json:"settings"`
	Items     int            `json:"items"`
	CreatedAt time.Time      `json:"createdAt"`
}

func (w *Widget) normalise() error {
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" {
		return ValidationError{"name": "Give the widget a name."}
	}
	switch w.Kind {
	case WidgetWall, WidgetCarousel, WidgetCard:
	default:
		return ValidationError{"kind": "Pick wall, carousel or card."}
	}
	w.Settings.clamp()
	return nil
}

func (s *Store) CreateWidget(ctx context.Context, w Widget) (Widget, error) {
	if w.Settings.Background == "" && w.Settings.Heading == "" {
		w.Settings = DefaultWidgetSettings()
	}
	if err := w.normalise(); err != nil {
		return Widget{}, err
	}
	settings, _ := json.Marshal(w.Settings)
	res, err := s.db.ExecContext(ctx, `INSERT INTO widgets (space_id, token, name, kind, auto_add, settings, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		w.SpaceID, Token(10), w.Name, w.Kind, boolInt(w.AutoAdd), string(settings), s.now())
	if err != nil {
		return Widget{}, wrap("create widget", err)
	}
	id, _ := res.LastInsertId()
	// A widget made after testimonials were approved should not start empty:
	// with auto-add on, it begins with everything already approved.
	if w.AutoAdd {
		if err := s.fillWithApproved(ctx, id); err != nil {
			return Widget{}, err
		}
	}
	return s.Widget(ctx, id)
}

func (s *Store) UpdateWidget(ctx context.Context, w Widget) (Widget, error) {
	if err := w.normalise(); err != nil {
		return Widget{}, err
	}
	var wasAuto bool
	if err := s.db.QueryRowContext(ctx, `SELECT auto_add FROM widgets WHERE id = ?`, w.ID).Scan(&wasAuto); err != nil {
		return Widget{}, ErrNotFound
	}
	settings, _ := json.Marshal(w.Settings)
	if _, err := s.db.ExecContext(ctx, `UPDATE widgets SET name = ?, kind = ?, auto_add = ?, settings = ? WHERE id = ?`,
		w.Name, w.Kind, boolInt(w.AutoAdd), string(settings), w.ID); err != nil {
		return Widget{}, wrap("update widget", err)
	}
	// Switching auto-add on catches the widget up with what is already approved.
	// Saving other settings later leaves hand-made removals alone.
	if w.AutoAdd && !wasAuto {
		if err := s.fillWithApproved(ctx, w.ID); err != nil {
			return Widget{}, err
		}
	}
	return s.Widget(ctx, w.ID)
}

const widgetSelect = `SELECT id, space_id, token, name, kind, auto_add, settings, created_at,
	(SELECT COUNT(*) FROM widget_items i JOIN testimonials t ON t.id = i.testimonial_id
		WHERE i.widget_id = widgets.id AND t.status = 'approved') FROM widgets WHERE `

func scanWidget(row interface{ Scan(...any) error }) (Widget, error) {
	var w Widget
	var settings string
	var created int64
	if err := row.Scan(&w.ID, &w.SpaceID, &w.Token, &w.Name, &w.Kind, &w.AutoAdd, &settings, &created, &w.Items); err != nil {
		return w, err
	}
	w.Settings = DefaultWidgetSettings()
	json.Unmarshal([]byte(settings), &w.Settings)
	w.CreatedAt = unix(created)
	return w, nil
}

func (s *Store) Widget(ctx context.Context, id int64) (Widget, error) {
	w, err := scanWidget(s.db.QueryRowContext(ctx, widgetSelect+`id = ?`, id))
	return w, notFound(err)
}

func (s *Store) WidgetByToken(ctx context.Context, token string) (Widget, error) {
	w, err := scanWidget(s.db.QueryRowContext(ctx, widgetSelect+`token = ?`, token))
	return w, notFound(err)
}

func (s *Store) Widgets(ctx context.Context, spaceID int64) ([]Widget, error) {
	rows, err := s.db.QueryContext(ctx, widgetSelect+`space_id = ? ORDER BY id`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Widget{}
	for rows.Next() {
		w, err := scanWidget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) DeleteWidget(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM widgets WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PublicItem is what a widget shows. It never includes email or IP data.
type PublicItem struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Rating   int    `json:"rating,omitempty"`
	Body     string `json:"body"`
	Name     string `json:"name"`
	Location string `json:"location,omitempty"`
	Featured bool   `json:"featured,omitempty"`
	Video    string `json:"video,omitempty"`
	Poster   string `json:"poster,omitempty"`
	Seconds  int    `json:"seconds,omitempty"`
	Date     string `json:"date"`
}

type WidgetFeed struct {
	Widget  Widget       `json:"-"`
	Items   []PublicItem `json:"items"`
	Average float64      `json:"average"`
	Rated   int          `json:"rated"`
}

// Feed returns approved testimonials in a widget, featured first. Videos are
// only included once processing has finished.
func (s *Store) Feed(ctx context.Context, w Widget) (WidgetFeed, error) {
	feed := WidgetFeed{Widget: w, Items: []PublicItem{}}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.kind, t.rating, t.body, t.author_name, t.author_location, t.featured,
			t.video_file, t.poster_file, t.video_seconds, t.video_state, t.created_at
		FROM widget_items i JOIN testimonials t ON t.id = i.testimonial_id
		WHERE i.widget_id = ? AND t.status = 'approved'
		ORDER BY t.featured DESC, t.created_at DESC, t.id DESC
		LIMIT ?`, w.ID, w.Settings.Limit)
	if err != nil {
		return feed, wrap("feed", err)
	}
	defer rows.Close()
	for rows.Next() {
		var it PublicItem
		var state string
		var created int64
		if err := rows.Scan(&it.ID, &it.Kind, &it.Rating, &it.Body, &it.Name, &it.Location, &it.Featured,
			&it.Video, &it.Poster, &it.Seconds, &state, &created); err != nil {
			return feed, err
		}
		if it.Kind == KindVideo && state != VideoReady {
			continue
		}
		it.Date = unix(created).Format("2006-01-02")
		feed.Items = append(feed.Items, it)
	}
	if err := rows.Err(); err != nil {
		return feed, err
	}

	var avg *float64
	err = s.db.QueryRowContext(ctx, `
		SELECT AVG(t.rating), COUNT(*) FROM widget_items i JOIN testimonials t ON t.id = i.testimonial_id
		WHERE i.widget_id = ? AND t.status = 'approved' AND t.rating > 0`, w.ID).Scan(&avg, &feed.Rated)
	if err != nil {
		return feed, err
	}
	if avg != nil {
		feed.Average = float64(int(*avg*10+0.5)) / 10
	}
	return feed, nil
}

func (s *Store) fillWithApproved(ctx context.Context, widgetID int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO widget_items (widget_id, testimonial_id)
		SELECT w.id, t.id FROM widgets w JOIN testimonials t ON t.space_id = w.space_id
		WHERE w.id = ? AND t.status = ?`, widgetID, StatusApproved)
	return wrap("fill widget", err)
}
