package helpers

import (
	"os"
	"strconv"
	"time"
)

// GetEnv reads key from the environment and parses it into the type of
// defaultValue. If the variable is unset or cannot be parsed, defaultValue is
// returned. Supported types are string, int, int64, float64, bool and
// time.Duration.
func GetEnv[T any](key string, defaultValue T) T {
	value, exists := os.LookupEnv(key)
	if !exists {
		return defaultValue
	}

	switch any(defaultValue).(type) {
	case string:
		return any(value).(T)
	case int:
		if v, err := strconv.Atoi(value); err == nil {
			return any(v).(T)
		}
	case int64:
		if v, err := strconv.ParseInt(value, 10, 64); err == nil {
			return any(v).(T)
		}
	case float64:
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			return any(v).(T)
		}
	case bool:
		if v, err := strconv.ParseBool(value); err == nil {
			return any(v).(T)
		}
	case time.Duration:
		if v, err := time.ParseDuration(value); err == nil {
			return any(v).(T)
		}
	}
	return defaultValue
}
