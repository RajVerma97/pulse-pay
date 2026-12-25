package config

import (
	"reflect"
	"testing"
	"time"
)

func TestLoadParsesDurationsAndLoggerConfig(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("SERVER_SHUTDOWN_TIMEOUT", "12s")
	t.Setenv("DB_TIMEOUT", "3s")
	t.Setenv("DB_MAX_CONNS", "25")
	t.Setenv("CACHE_TTL", "2m")
	t.Setenv("REDIS_DB", "2")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("LOG_FORMAT", "console")
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://a.test, http://b.test")

	cfg := Load()
	if cfg.Environment != "development" {
		t.Fatalf("environment = %q", cfg.Environment)
	}
	if cfg.Server.ShutdownTimeout != 12*time.Second {
		t.Fatalf("shutdown timeout = %v", cfg.Server.ShutdownTimeout)
	}
	if cfg.Database.Timeout != 3*time.Second {
		t.Fatalf("db timeout = %v", cfg.Database.Timeout)
	}
	if cfg.Database.MaxConns != 25 {
		t.Fatalf("db max conns = %d", cfg.Database.MaxConns)
	}
	if cfg.Redis.CacheTTL != 2*time.Minute {
		t.Fatalf("cache ttl = %v", cfg.Redis.CacheTTL)
	}
	if cfg.Redis.DB != 2 {
		t.Fatalf("redis db = %d", cfg.Redis.DB)
	}
	if cfg.Logger.LogLevel != "debug" || cfg.Logger.Format != "console" {
		t.Fatalf("logger config = %+v", cfg.Logger)
	}
	wantOrigins := []string{"http://a.test", "http://b.test"}
	if !reflect.DeepEqual(cfg.Server.AllowedOrigins, wantOrigins) {
		t.Fatalf("allowed origins = %#v", cfg.Server.AllowedOrigins)
	}
}

func TestSplitList(t *testing.T) {
	if got := splitList(" a, ,b "); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("splitList = %#v", got)
	}
	if got := splitList(" , "); len(got) != 0 {
		t.Fatalf("splitList empty = %#v", got)
	}
}
