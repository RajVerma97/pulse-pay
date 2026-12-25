package ingest

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Row struct {
	ExternalRef string
	Recipient   string
	Amount      int64
	UpdatedAt   time.Time
}

func parseRow(rec []string, readErr error) (Row, error) {
	switch {
	case readErr != nil:
		return Row{}, ErrMalformedCSV
	case len(rec) != len(csvHeader):
		return Row{}, ErrColumnCount
	case rec[0] == "" || rec[1] == "":
		return Row{}, ErrMissingFields
	case !validText(rec[0]) || !validText(rec[1]):
		return Row{}, ErrInvalidChars
	}

	amount, err := strconv.ParseInt(rec[2], 10, 64)
	if err != nil || amount <= 0 {
		return Row{}, ErrInvalidAmount
	}
	updatedAt, err := time.Parse(time.RFC3339, rec[3])
	if err != nil {
		return Row{}, ErrInvalidUpdatedAt
	}
	return Row{rec[0], rec[1], amount, updatedAt}, nil
}

// validText reports whether Postgres can store s as TEXT.
func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
