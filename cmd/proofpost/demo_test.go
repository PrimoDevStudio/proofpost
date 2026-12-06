package main

import (
	"testing"
	"time"
)

func TestNextReset(t *testing.T) {
	cases := map[string]string{
		"2026-12-06T01:00:00Z": "2026-12-06T03:00:00Z",
		"2026-12-06T03:00:00Z": "2026-12-07T03:00:00Z",
		"2026-12-31T22:15:00Z": "2027-01-01T03:00:00Z",
	}
	for now, want := range cases {
		n, _ := time.Parse(time.RFC3339, now)
		if got := nextReset(n).Format(time.RFC3339); got != want {
			t.Errorf("nextReset(%s) = %s, want %s", now, got, want)
		}
	}
}
