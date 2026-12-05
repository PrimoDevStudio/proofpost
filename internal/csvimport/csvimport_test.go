package csvimport

import (
	"errors"
	"strings"
	"testing"
)

func TestOnlyRowsWithConsentAreKept(t *testing.T) {
	in := "\ufeffCustomer,Comment,Stars,City,OK to publish\n" +
		"Tom S.,Fixed price and no surprises.,5,Laurelhurst,Yes\n" +
		"Ana P.,Great work.,4/5,,no\n" +
		",Missing a name,5,,yes\n" +
		"\n" +
		"Lukas W.,Third time using them.,4.0,Pearl District,y\n" +
		"Sofia M.,Too many stars,9,,yes\n"

	res, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if res.ConsentColumn != "OK to publish" {
		t.Errorf("consent column = %q", res.ConsentColumn)
	}
	if len(res.Rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(res.Rows), res.Rows)
	}
	if res.Rows[0].Name != "Tom S." || res.Rows[0].Rating != 5 || res.Rows[0].Location != "Laurelhurst" {
		t.Errorf("row 0 = %+v", res.Rows[0])
	}
	if res.Rows[1].Line != 6 || res.Rows[1].Rating != 4 {
		t.Errorf("row 1 = %+v", res.Rows[1])
	}

	reasons := map[int]string{}
	for _, s := range res.Skipped {
		reasons[s.Line] = s.Reason
	}
	want := map[int]string{3: "no consent", 4: "missing name", 7: "rating is not 1 to 5"}
	for line, reason := range want {
		if reasons[line] != reason {
			t.Errorf("line %d: got %q, want %q", line, reasons[line], reason)
		}
	}
}

func TestFilesWithoutConsentAreRefused(t *testing.T) {
	_, err := Parse(strings.NewReader("name,testimonial\nTom,Great\n"))
	if !errors.Is(err, ErrNoConsentColumn) {
		t.Fatalf("err = %v", err)
	}
}

func TestRequiredColumns(t *testing.T) {
	if _, err := Parse(strings.NewReader("name,consent\nTom,yes\n")); !errors.Is(err, ErrNoTextColumn) {
		t.Errorf("err = %v", err)
	}
	if _, err := Parse(strings.NewReader("text,consent\nGreat,yes\n")); !errors.Is(err, ErrNoNameColumn) {
		t.Errorf("err = %v", err)
	}
}

func TestDates(t *testing.T) {
	res, err := Parse(strings.NewReader("name,text,date,consent\nTom,Great,2026-03-04,yes\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Rows[0].Date.Format("2006-01-02"); got != "2026-03-04" {
		t.Errorf("date = %s", got)
	}
}
