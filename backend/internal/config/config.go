package config

import (
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/helpers"
	"github.com/RajVerma97/pulse-pay/internal/logger"
)

type Config struct {
	Environment string
	Server      ServerConfig
	Database    DatabaseConfig
	Redis       RedisConfig
	Logger      LoggerConfig
}

type ServerConfig struct {
	Port              string
	ShutdownTimeout   time.Duration
	UploadDir         string
	WorkerMetricsPort string
	AllowedOrigins    []string
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
	MaxConns int
	Timeout  time.Duration
}

type RedisConfig struct {
	Host     string
	Port     string
	DB       int
	CacheTTL time.Duration
}

type LoggerConfig struct {
	LogLevel string
	Format   string
}

func Load() Config {
	return Config{
		Environment: helpers.GetEnv("APP_ENV", logger.EnvProduction),
		Server: ServerConfig{
			Port:              helpers.GetEnv("PORT", "8080"),
			ShutdownTimeout:   helpers.GetEnv("SERVER_SHUTDOWN_TIMEOUT", 8*time.Second),
			UploadDir:         helpers.GetEnv("UPLOAD_DIR", "/data/uploads"),
			WorkerMetricsPort: helpers.GetEnv("WORKER_METRICS_PORT", "9090"),
			AllowedOrigins:    splitList(helpers.GetEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5173")),
		},
		Database: DatabaseConfig{
			Host:     helpers.GetEnv("DB_HOST", "postgres"),
			Port:     helpers.GetEnv("DB_PORT", "5432"),
			User:     helpers.GetEnv("DB_USER", "postgres"),
			Password: helpers.GetEnv("DB_PASSWORD", "postgres"),
			Name:     helpers.GetEnv("DB_NAME", "pulsepay"),
			SSLMode:  helpers.GetEnv("DB_SSLMODE", "disable"),
			MaxConns: helpers.GetEnv("DB_MAX_CONNS", 10),
			Timeout:  helpers.GetEnv("DB_TIMEOUT", 5*time.Second),
		},
		Redis: RedisConfig{
			Host:     helpers.GetEnv("REDIS_HOST", "redis"),
			Port:     helpers.GetEnv("REDIS_PORT", "6379"),
			DB:       helpers.GetEnv("REDIS_DB", 0),
			CacheTTL: helpers.GetEnv("CACHE_TTL", 10*time.Second),
		},
		Logger: LoggerConfig{
			LogLevel: helpers.GetEnv("LOG_LEVEL", logger.LevelInfo),
			Format:   helpers.GetEnv("LOG_FORMAT", logger.FormatJSON),
		},
	}
}

func splitList(value string) []string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func (d DatabaseConfig) URL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(d.User, d.Password),
		Host:     net.JoinHostPort(d.Host, d.Port),
		Path:     d.Name,
		RawQuery: url.Values{"sslmode": {d.SSLMode}}.Encode(),
	}
	return u.String()
}

func (r RedisConfig) Addr() string {
	return net.JoinHostPort(r.Host, r.Port)
}
