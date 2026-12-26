package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenCSVHeaderNormalization(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr error
	}{
		{
			name:    "plain header",
			content: "external_ref,recipient_account_id,amount_cents,updated_at\nref,alice,100,2026-12-25T00:00:00Z\n",
		},
		{
			name:    "utf8 bom",
			content: "\uFEFFexternal_ref,recipient_account_id,amount_cents,updated_at\nref,alice,100,2026-12-25T00:00:00Z\n",
		},
		{
			name:    "whitespace around fields",
			content: " external_ref , recipient_account_id , amount_cents , updated_at \nref,alice,100,2026-12-25T00:00:00Z\n",
		},
		{
			name:    "wrong header",
			content: "external_ref,recipient_account_id,amount_cents\n",
			wantErr: ErrInvalidHeader,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "batch.csv")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatalf("write CSV: %v", err)
			}
			f, _, err := openCSV(path)
			if f != nil {
				defer f.Close()
			}
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("openCSV: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}
