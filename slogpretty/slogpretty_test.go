package slogpretty

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPrettyHandler_ErrorAttributes(t *testing.T) {
	joined := errors.Join(errors.New("first"), errors.Join(errors.New("second"), errors.New("third")))
	var nilErr error
	cases := []struct {
		name  string
		attrs []any
		want  []string
	}{
		{name: "ordinary", attrs: []any{"reason", errors.New("failed")}, want: []string{`"reason":"failed"`}},
		{name: "wrapped", attrs: []any{"reason", fmt.Errorf("operation: %w", io.EOF)}, want: []string{`"reason":"operation: EOF"`}},
		{name: "joined", attrs: []any{"reason", joined}, want: []string{`"reason":["first",["second","third"]]`}},
		{name: "multiple_wrapped", attrs: []any{"reason", fmt.Errorf("save %s: %w: %w", "report", errors.New("errA"), errors.New("errB"))}, want: []string{`"reason":"save report: errA: errB"`}},
		{name: "wrapped_join", attrs: []any{"reason", fmt.Errorf("wrapped: %w", joined)}, want: []string{`"reason":"wrapped: first\nsecond\nthird"`}},
		{name: "group", attrs: []any{slog.Group("cause", slog.Any("reason", errors.New("failed")))}, want: []string{`"cause":{"reason":"failed"}`}},
		{name: "nil", attrs: []any{"reason", nilErr}, want: []string{`"reason":null`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			h := NewPrettyHandler().WithWriter(&buf).WithColorEnabled(false).WithTimeLayout("")
			slog.New(h).Error("failed", tc.attrs...)
			for _, want := range tc.want {
				require.Contains(t, buf.String(), want)
			}
		})
	}
}

func TestPrettyHandler_WithWriterColor(t *testing.T) {
	t.Run("writer disables color by default", func(t *testing.T) {
		var buf bytes.Buffer
		h := NewPrettyHandler().WithTimeLayout("").WithWriter(&buf)
		slog.New(h).Error("failed", "reason", errors.New("connection refused"))
		require.NotContains(t, buf.String(), "\x1b[")
	})

	t.Run("color can be enabled after writer", func(t *testing.T) {
		var buf bytes.Buffer
		h := NewPrettyHandler().WithTimeLayout("").WithWriter(&buf).WithColorEnabled(true)
		slog.New(h).Error("failed", "reason", errors.New("connection refused"))
		require.Contains(t, buf.String(), "\x1b[")
		require.Contains(t, buf.String(), "connection refused")
	})

	t.Run("writer overrides earlier color setting", func(t *testing.T) {
		var buf bytes.Buffer
		h := NewPrettyHandler().WithTimeLayout("").WithColorEnabled(true).WithWriter(&buf)
		slog.New(h).Error("failed", "reason", errors.New("connection refused"))
		require.NotContains(t, buf.String(), "\x1b[")
	})
}

type marshaledError struct{}

func (marshaledError) Error() string { return "message" }

func (marshaledError) MarshalJSON() ([]byte, error) { return []byte(`{"code":7}`), nil }

func TestPrettyHandler_JSONMarshalerError(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().WithWriter(&buf).WithColorEnabled(false).WithTimeLayout("")
	slog.New(h).Error("failed", "reason", marshaledError{})
	require.Contains(t, buf.String(), `"reason":{"code":7}`)
}

func TestPrettyHandler_Levels(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().
		WithWriter(&buf).
		WithColorEnabled(false).
		WithTimeLayout("")

	logger := slog.New(h.WithLogLevel(slog.LevelWarn))
	logger.Info("info should not appear")
	logger.Warn("warn should appear")
	logger.Error("error should appear")

	out := buf.String()
	require.NotContains(t, out, "info should not appear")
	require.Contains(t, out, "warn should appear")
	require.Contains(t, out, "ERROR")
}

func TestPrettyHandler_WithSourceInfo(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().
		WithWriter(&buf).
		WithColorEnabled(false).
		WithSourceInfo(true).
		WithTimeLayout("")

	logger := slog.New(h)
	logger.Info("msg")

	out := buf.String()
	require.Contains(t, out, "msg")
	require.Regexp(t, `\.go:\d+`, out)
	t.Log(out)
}

func TestPrettyHandler_WithAttrRewriter(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().
		WithWriter(&buf).
		WithColorEnabled(false).
		WithAttrRewriter(func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == "secret" {
				return slog.Attr{}
			}
			return a
		}).
		WithTimeLayout("")

	logger := slog.New(h)
	logger.Info("msg", slog.String("secret", "xxx"), slog.String("visible", "ok"))

	out := buf.String()
	require.NotContains(t, out, "secret")
	require.Contains(t, out, "visible")
}

func TestPrettyHandler_WithAttrsAndGroups(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().
		WithWriter(&buf).
		WithColorEnabled(false).
		WithTimeLayout("")

	logger := slog.New(h)
	logger = logger.With(slog.String("base", "b"))
	logger = logger.WithGroup("grp")
	logger.Info("msg", slog.Int("id", 1))

	out := buf.String()

	require.Contains(t, out, `"grp":`)
	require.Contains(t, out, `"id":1`)
	require.Contains(t, out, `"base":"b"`)
}

func TestPrettyHandler_WithWriter(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().
		WithWriter(&buf).
		WithColorEnabled(false).
		WithTimeLayout("")

	logger := slog.New(h)
	logger.Info("msg")
	require.Contains(t, buf.String(), "msg")
}

func TestPrettyHandler_LoggerNil(t *testing.T) {
	h := NewPrettyHandler()
	h.Logger = nil
	err := h.Handle(context.Background(), slog.NewRecord(time.Time{}, slog.LevelInfo, "msg", 0))
	require.Error(t, err)
}

func TestPrettyHandler_Colorize(t *testing.T) {
	h := NewPrettyHandler().WithColorEnabled(true)
	s := h.colorize("test", nil)
	require.Equal(t, "test", s)
}

func TestPrettyHandler_WithTimeLayout(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().
		WithWriter(&buf).
		WithColorEnabled(false).
		WithTimeLayout("2006")

	logger := slog.New(h)
	logger.Info("msg")
	require.Contains(t, buf.String(), time.Now().Format("2006"))
}

func getCallerPC() (uintptr, string, int, bool) {
	return getCallerPCDepth(1)
}

func getCallerPCDepth(depth int) (uintptr, string, int, bool) {
	pc, file, line, ok := getCaller(depth + 1)
	return pc, file, line, ok
}

func getCaller(depth int) (uintptr, string, int, bool) {
	var pcs [1]uintptr
	n := runtime.Callers(depth+2, pcs[:])
	if n == 0 {
		return 0, "", 0, false
	}
	frames := runtime.CallersFrames(pcs[:])
	f, _ := frames.Next()
	return pcs[0], f.File, f.Line, true
}

func Test_formatSourceInfo(t *testing.T) {
	r := slog.NewRecord(time.Now(), slog.LevelInfo, "msg", 0)
	require.Equal(t, "", formatSourceInfo(r))

	// Set a program counter to exercise source formatting.
	var pc uintptr
	pc, _, _, _ = getCallerPC()
	r = slog.NewRecord(time.Now(), slog.LevelInfo, "msg", pc)
	info := formatSourceInfo(r)
	require.Regexp(t, `\.go:\d+`, info)
}

func TestPrettyHandler_LevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	h := NewPrettyHandler().
		WithWriter(&buf).
		WithColorEnabled(false).
		WithTimeLayout("").
		WithLogLevel(slog.LevelWarn)
	logger := slog.New(h)
	logger.Debug("debug")
	logger.Info("info")
	logger.Warn("warn")
	logger.Error("error")
	out := buf.String()
	require.NotContains(t, out, "debug")
	require.NotContains(t, out, "info")
	require.Contains(t, out, "WARN")
	require.Contains(t, out, "ERROR")
}
