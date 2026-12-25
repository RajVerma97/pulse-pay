package logger

import (
	"fmt"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// no-op until Init, so early calls don't panic
var log = zap.NewNop()

// Init sets up the logger for the given environment, level and format.
func Init(env, level, format string) error {
	env = strings.ToLower(strings.TrimSpace(env))
	level = strings.ToLower(strings.TrimSpace(level))
	format = strings.ToLower(strings.TrimSpace(format))

	if format == "" {
		if env == EnvDevelopment {
			format = FormatConsole
		} else {
			format = FormatJSON
		}
	}
	if format != FormatJSON && format != FormatConsole {
		return fmt.Errorf("unsupported LOG_FORMAT %q (expected json or console)", format)
	}

	cfg := zap.NewProductionConfig()
	if env == EnvDevelopment && format == FormatConsole {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}
	cfg.Encoding = format

	if level != "" {
		lvl, err := zapcore.ParseLevel(level)
		if err != nil {
			return fmt.Errorf("invalid LOG_LEVEL %q: %w", level, err)
		}
		cfg.Level = zap.NewAtomicLevelAt(lvl)
	}

	cfg.EncoderConfig.TimeKey = "timestamp"
	cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

	l, err := cfg.Build(zap.AddCallerSkip(1)) // report the caller, not this file
	if err != nil {
		return fmt.Errorf("build logger: %w", err)
	}
	log = l
	return nil
}

func Debug(msg string, fields ...zap.Field) { log.Debug(msg, fields...) }

func Info(msg string, fields ...zap.Field) { log.Info(msg, fields...) }

func Warn(msg string, fields ...zap.Field) { log.Warn(msg, fields...) }

func Error(msg string, err error, fields ...zap.Field) {
	log.Error(msg, append(fields, zap.Error(err))...)
}

func Fatal(msg string, fields ...zap.Field) { log.Fatal(msg, fields...) }

// GetLogger returns the underlying logger for direct use
func GetLogger() *zap.Logger {
	return log.WithOptions(zap.AddCallerSkip(-1))
}

// With returns a child logger that always includes the given fields
func With(fields ...zap.Field) *zap.Logger {
	return GetLogger().With(fields...)
}

// Sync flushes buffered logs
func Sync() {
	_ = log.Sync()
}
