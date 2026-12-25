package config

import (
	"net"
	"net/url"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/helpers"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Logger   LoggerConfig
}

type ServerConfig struct {
	Port              string
	ShutdownTimeout   time.Duration
	UploadDir         string
	WorkerMetricsPort string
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
		Server: ServerConfig{
			Port:              helpers.GetEnv("PORT", "8080"),
			ShutdownTimeout:   helpers.GetEnv("SERVER_SHUTDOWN_TIMEOUT", 8*time.Second),
			UploadDir:         helpers.GetEnv("UPLOAD_DIR", "/data/uploads"),
			WorkerMetricsPort: helpers.GetEnv("WORKER_METRICS_PORT", "9090"),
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
			LogLevel: helpers.GetEnv("LOG_LEVEL", "info"),
			Format:   helpers.GetEnv("LOG_FORMAT", "json"),
		},
	}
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
