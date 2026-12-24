package logger

import (
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// no-op until Init, so early calls don't panic
var log = zap.NewNop()

// Init sets up the logger for the given environment
func Init(env string) error {
	cfg := zap.NewProductionConfig()
	if env == "development" {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}
	cfg.EncoderConfig.TimeKey = "timestamp"
	cfg.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

	l, err := cfg.Build(zap.AddCallerSkip(1)) // report the caller, not this file
	if err != nil {
	return err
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
