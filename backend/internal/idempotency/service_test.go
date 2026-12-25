package idempotency

import "testing"

func TestHashPayloadStable(t *testing.T) {
	a, err := hashPayload(map[string]any{"a": 1, "b": 2})
	if err != nil {
		t.Fatal(err)
	}
	b, err := hashPayload(map[string]any{"b": 2, "a": 1})
	if err != nil {
		t.Fatal(err)
	}
	c, err := hashPayload(map[string]any{"a": 1, "b": 3})
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("expected same hash for reordered keys: %s != %s", a, b)
	}
	if a == c {
		t.Fatalf("expected different hash for different payloads: %s", a)
	}
}
