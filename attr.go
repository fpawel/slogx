// Package slogx contains small helpers for log/slog.
package slogx

import (
	"log/slog"
	"time"
)

// Since returns a slog attribute containing the time elapsed since tm.
func Since(tm time.Time) slog.Attr {
	return slog.String("since", time.Since(tm).String())
}
