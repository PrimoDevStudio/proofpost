// Package csvimport reads testimonials from a CSV export the business owns.
// A consent column is required, and only rows that say yes are imported.
package csvimport

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrNoConsentColumn = errors.New(`the file needs a consent column (for example "consent" or "permission") so only testimonials people agreed to share are imported`)
	ErrNoTextColumn    = errors.New(`the file needs a column with the testimonial text (for example "testimonial", "text" or "comment")`)
	ErrNoNameColumn    = errors.New(`the file needs a name column`)
)

var aliases = map[string][]string{
	"name":     {"name", "author", "customer", "full name", "customer name", "reviewer"},
	"body":     {"testimonial", "text", "body", "comment", "comments", "review", "feedback", "message", "quote"},
	"rating":   {"rating", "stars", "score"},
	"location": {"location", "city", "town", "neighborhood", "neighbourhood", "area", "suburb"},
	"email":    {"email", "e-mail", "email address"},
	"date":     {"date", "submitted", "submitted at", "created", "created at"},
	"consent":  {"consent", "permission", "can publish", "ok to publish", "publish", "may publish", "approved for marketing"},
}

type Row struct {
	Line     int
	Name     string
	Body     string
	Rating   int
	Location string
	Email    string
	Date     time.Time
}

type Skipped struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

type Result struct {
	Rows          []Row     `json:"-"`
	Skipped       []Skipped `json:"skipped"`
	ConsentColumn string    `json:"consentColumn"`
}

func Parse(r io.Reader) (Result, error) {
	var res Result
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	header, err := cr.Read()
	if err == io.EOF {
		return res, errors.New("the file is empty")
	}
	if err != nil {
		return res, fmt.Errorf("could not read the file as CSV: %w", err)
	}

	cols := map[string]int{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		for field, names := range aliases {
			if _, taken := cols[field]; taken {
				continue
			}
			for _, n := range names {
				if h == n {
					cols[field] = i
					if field == "consent" {
						res.ConsentColumn = strings.TrimSpace(header[i])
					}
				}
			}
		}
	}
	if _, ok := cols["consent"]; !ok {
		return res, ErrNoConsentColumn
	}
	if _, ok := cols["body"]; !ok {
		return res, ErrNoTextColumn
	}
	if _, ok := cols["name"]; !ok {
		return res, ErrNoNameColumn
	}

	get := func(rec []string, field string) string {
		i, ok := cols[field]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}

	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		// Blank lines are skipped by the reader, so ask it for the real line.
		line, _ := cr.FieldPos(0)
		if err != nil {
			var perr *csv.ParseError
			if errors.As(err, &perr) {
				line = perr.StartLine
			}
			res.Skipped = append(res.Skipped, Skipped{line, "could not be read"})
			continue
		}
		if isBlank(rec) {
			continue
		}
		if !agreed(get(rec, "consent")) {
			res.Skipped = append(res.Skipped, Skipped{line, "no consent"})
			continue
		}
		row := Row{
			Line:     line,
			Name:     get(rec, "name"),
			Body:     get(rec, "body"),
			Location: get(rec, "location"),
			Email:    get(rec, "email"),
		}
		if row.Name == "" {
			res.Skipped = append(res.Skipped, Skipped{line, "missing name"})
			continue
		}
		if row.Body == "" {
			res.Skipped = append(res.Skipped, Skipped{line, "missing text"})
			continue
		}
		if utf8.RuneCountInString(row.Body) > 2000 {
			res.Skipped = append(res.Skipped, Skipped{line, "text longer than 2000 characters"})
			continue
		}
		if v := get(rec, "rating"); v != "" {
			n, err := parseRating(v)
			if err != nil {
				res.Skipped = append(res.Skipped, Skipped{line, "rating is not 1 to 5"})
				continue
			}
			row.Rating = n
		}
		if v := get(rec, "date"); v != "" {
			row.Date = parseDate(v)
		}
		res.Rows = append(res.Rows, row)
	}
	return res, nil
}

func isBlank(rec []string) bool {
	for _, v := range rec {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

func agreed(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "yes", "y", "true", "1", "agreed", "granted", "x":
		return true
	}
	return false
}

// parseRating accepts "4", "4.0", "4/5" and "4 of 5".
func parseRating(v string) (int, error) {
	v = strings.ToLower(v)
	for _, sep := range []string{"/", " of "} {
		if i := strings.Index(v, sep); i > 0 {
			v = v[:i]
		}
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || f < 1 || f > 5 {
		return 0, errors.New("bad rating")
	}
	return int(f + 0.5), nil
}

var dateLayouts = []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02", "02/01/2006", "01/02/2006", "2 Jan 2006", "Jan 2, 2006"}

func parseDate(v string) time.Time {
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, v); err == nil {
			return t
		}
	}
	return time.Time{}
}
