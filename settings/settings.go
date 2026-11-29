// Package settings reads effective settings through the core port. Each
// helper returns the fallback when no Settings module is installed, the key
// is not declared, or the stored value cannot be read, so callers keep
// working from configuration.
package settings

import (
	"context"
	"strconv"
	"time"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

func value(ctx context.Context, key string) (string, bool) {
	reader, err := facades.Resolve[contracts.SettingsReader](contracts.SettingsReaderBinding)
	if err != nil {
		return "", false
	}
	v, err := reader.Effective(ctx, key)
	if err != nil {
		return "", false
	}
	return v.Value, true
}

// String is the effective text value.
func String(ctx context.Context, key, fallback string) string {
	if v, ok := value(ctx, key); ok {
		return v
	}
	return fallback
}

// Int is the effective integer value.
func Int(ctx context.Context, key string, fallback int) int {
	if v, ok := value(ctx, key); ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

// Bool is the effective boolean value.
func Bool(ctx context.Context, key string, fallback bool) bool {
	if v, ok := value(ctx, key); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

// Duration is the effective duration value.
func Duration(ctx context.Context, key string, fallback time.Duration) time.Duration {
	if v, ok := value(ctx, key); ok {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
