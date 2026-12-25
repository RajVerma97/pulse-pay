package ingest

import (
	"errors"
	"testing"
)

func TestParseRowValid(t *testing.T) {
	rec := []string{"ext-1", "alice", "1000", "2026-12-25T00:00:00Z"}
	row, err := parseRow(rec, nil)
	if err != nil {
		t.Fatalf("parseRow: %v", err)
	}
	if row.ExternalRef != "ext-1" || row.Recipient != "alice" || row.Amount != 1000 {
		t.Fatalf("unexpected row: %+v", row)
	}
	if row.UpdatedAt.Format("2006-01-02T15:04:05Z07:00") != "2026-12-25T00:00:00Z" {
		t.Fatalf("unexpected updated_at: %v", row.UpdatedAt)
	}
}

func TestParseRowErrors(t *testing.T) {
	valid := []string{"ext-1", "alice", "1000", "2026-12-25T00:00:00Z"}
	cases := []struct {
		name    string
		rec     []string
		readErr error
		want    error
	}{
		{"malformed csv", valid, errors.New("bad quote"), ErrMalformedCSV},
		{"column count", []string{"a", "b", "c"}, nil, ErrColumnCount},
		{"missing ref", []string{"", "alice", "10", "2026-12-25T00:00:00Z"}, nil, ErrMissingFields},
		{"missing recipient", []string{"ref", "", "10", "2026-12-25T00:00:00Z"}, nil, ErrMissingFields},
		{"invalid chars", []string{"ref\x00", "alice", "10", "2026-12-25T00:00:00Z"}, nil, ErrInvalidChars},
		{"zero amount", []string{"ref", "alice", "0", "2026-12-25T00:00:00Z"}, nil, ErrInvalidAmount},
		{"negative amount", []string{"ref", "alice", "-1", "2026-12-25T00:00:00Z"}, nil, ErrInvalidAmount},
		{"non-numeric amount", []string{"ref", "alice", "abc", "2026-12-25T00:00:00Z"}, nil, ErrInvalidAmount},
		{"invalid updated_at", []string{"ref", "alice", "10", "yesterday"}, nil, ErrInvalidUpdatedAt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseRow(tc.rec, tc.readErr)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestValidText(t *testing.T) {
	if !validText("hello") {
		t.Fatal("expected valid ASCII")
	}
	if validText("bad\x00text") {
		t.Fatal("expected NUL to be invalid")
	}
	if validText(string([]byte{0xff, 0xfe})) {
		t.Fatal("expected invalid UTF-8 to be rejected")
	}
}
