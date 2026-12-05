package store

import (
	"context"
	"fmt"
	"time"
)

type ImportRow struct {
	Line     int
	Name     string
	Body     string
	Rating   int
	Location string
	Email    string
	Date     time.Time
}

type Import struct {
	ID          int64     `json:"id"`
	Filename    string    `json:"filename"`
	RowsAdded   int       `json:"rowsAdded"`
	RowsSkipped int       `json:"rowsSkipped"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ImportRows stores rows from a CSV the business owns. Everything lands in
// the inbox as new; nothing is published until someone approves it.
func (s *Store) ImportRows(ctx context.Context, spaceID int64, filename, consentColumn string, rows []ImportRow, skipped int) (Import, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Import{}, err
	}
	defer tx.Rollback()

	now := s.now()
	res, err := tx.ExecContext(ctx, `INSERT INTO imports (space_id, filename, rows_added, rows_skipped, created_at) VALUES (?, ?, ?, ?, ?)`,
		spaceID, filename, len(rows), skipped, now)
	if err != nil {
		return Import{}, wrap("import", err)
	}
	importID, _ := res.LastInsertId()

	for _, r := range rows {
		t := Testimonial{
			SpaceID: spaceID, Kind: KindText, Rating: r.Rating, Body: r.Body,
			AuthorName: r.Name, AuthorLocation: r.Location, AuthorEmail: r.Email,
			ConsentText: fmt.Sprintf("Imported from %s, line %d. The %q column says the customer agreed to it being shown.", filename, r.Line, consentColumn),
		}
		if err := t.Validate(); err != nil {
			return Import{}, fmt.Errorf("line %d: %w", r.Line, err)
		}
		created := now
		if !r.Date.IsZero() {
			created = r.Date.Unix()
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO testimonials (space_id, status, kind, rating, body, author_name, author_location, author_email,
				consent_text, consent_at, source, import_id, created_at)
			VALUES (?, 'new', 'text', ?, ?, ?, ?, ?, ?, ?, 'csv', ?, ?)`,
			spaceID, t.Rating, t.Body, t.AuthorName, t.AuthorLocation, t.AuthorEmail, t.ConsentText, now, importID, created); err != nil {
			return Import{}, wrap("import row", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return Import{}, err
	}
	return Import{ID: importID, Filename: filename, RowsAdded: len(rows), RowsSkipped: skipped, CreatedAt: unix(now)}, nil
}

func (s *Store) Imports(ctx context.Context, spaceID int64) ([]Import, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, filename, rows_added, rows_skipped, created_at FROM imports WHERE space_id = ? ORDER BY id DESC`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Import{}
	for rows.Next() {
		var im Import
		var created int64
		if err := rows.Scan(&im.ID, &im.Filename, &im.RowsAdded, &im.RowsSkipped, &created); err != nil {
			return nil, err
		}
		im.CreatedAt = unix(created)
		out = append(out, im)
	}
	return out, rows.Err()
}
