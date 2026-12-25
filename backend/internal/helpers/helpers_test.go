package helpers

import (
	"testing"
	"time"
)

func TestGetEnvTypes(t *testing.T) {
	t.Setenv("PP_TEST_STRING", "hello")
	if got := GetEnv("PP_TEST_STRING", "default"); got != "hello" {
		t.Fatalf("string: got %q", got)
	}

	t.Setenv("PP_TEST_INT", "42")
	if got := GetEnv("PP_TEST_INT", 7); got != 42 {
		t.Fatalf("int: got %d", got)
	}

	t.Setenv("PP_TEST_INT64", "9000000000")
	if got := GetEnv("PP_TEST_INT64", int64(7)); got != 9000000000 {
		t.Fatalf("int64: got %d", got)
	}

	t.Setenv("PP_TEST_FLOAT", "1.5")
	if got := GetEnv("PP_TEST_FLOAT", 0.5); got != 1.5 {
		t.Fatalf("float64: got %v", got)
	}

	t.Setenv("PP_TEST_BOOL", "true")
	if got := GetEnv("PP_TEST_BOOL", false); !got {
		t.Fatalf("bool: got %v", got)
	}

	t.Setenv("PP_TEST_DURATION", "1500ms")
	if got := GetEnv("PP_TEST_DURATION", time.Second); got != 1500*time.Millisecond {
		t.Fatalf("duration: got %v", got)
	}
}

func TestGetEnvFallbacks(t *testing.T) {
	if got := GetEnv("PP_TEST_MISSING", "fallback"); got != "fallback" {
		t.Fatalf("missing: got %q", got)
	}

	t.Setenv("PP_TEST_BAD_INT", "not-an-int")
	if got := GetEnv("PP_TEST_BAD_INT", 10); got != 10 {
		t.Fatalf("bad int: got %d", got)
	}

	t.Setenv("PP_TEST_BAD_DURATION", "ten seconds")
	if got := GetEnv("PP_TEST_BAD_DURATION", 5*time.Second); got != 5*time.Second {
		t.Fatalf("bad duration: got %v", got)
	}
}
