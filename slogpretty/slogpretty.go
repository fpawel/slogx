// Package slogpretty provides a structured, optionally colored slog handler.
package slogpretty

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/fatih/color"
	"github.com/fpawel/slogx/internal"
	"github.com/mattn/go-isatty"
	"github.com/neilotoole/jsoncolor"
)

// PrettyHandler writes slog records with a timestamp, level, message, and JSON attributes.
type PrettyHandler struct {
	Logger          *log.Logger     // Underlying Go logger for output
	TimestampFormat string          // Format for timestamps (default: "15:04:05")
	Level           slog.Leveler    // Minimum log level to output
	AddSource       bool            // If true, includes file and line number in logs
	BaseAttrs       []slog.Attr     // Default attributes added to every log record
	AttrGroups      []string        // Attribute group nesting for structured logs
	EnableColor     bool            // Enables color output if true
	RewriteAttrFunc RewriteAttrFunc // Optional function to rewrite attributes before output
}

// RewriteAttrFunc allows rewriting or filtering attributes before output.
type RewriteAttrFunc func(groups []string, a slog.Attr) slog.Attr

// FormatAttrsFunc formats attributes for log output.
type FormatAttrsFunc func(map[string]any) string

// partsPool is used to reuse temporary slices for log message parts.
var partsPool = sync.Pool{
	New: func() any { return make([]interface{}, 0, 8) },
}

// NewPrettyHandler creates a new PrettyHandler with default settings.
//
// Color output is enabled if the output is a terminal.
func NewPrettyHandler() *PrettyHandler {
	return &PrettyHandler{
		Logger:          log.New(os.Stderr, "", 0),
		TimestampFormat: internal.DefaultTimeLayout,
		Level:           slog.LevelDebug,
		EnableColor:     isatty.IsTerminal(os.Stderr.Fd()),
	}
}

// SetPrettyHandlerAsDefault sets PrettyHandler as the default slog handler.
func SetPrettyHandlerAsDefault() {
	slog.SetDefault(slog.New(NewPrettyHandler()))
}

func jsonifyErr(err error) string {
	b, _ := json.Marshal(map[string]string{"error": err.Error()})
	return string(b)
}

// jsonAttrFormatter formats attributes as "{key1:value1 key2:value2}".
func (h *PrettyHandler) jsonAttrFormatter(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}

	if h.EnableColor {
		buf := bytes.NewBuffer(nil)
		enc := jsoncolor.NewEncoder(buf)
		enc.SetColors(jsoncolor.DefaultColors())
		if err := enc.Encode(m); err != nil {
			return jsonifyErr(fmt.Errorf("failed to marshall JSON attributes: %w", err))
		}
		return strings.TrimSpace(buf.String())
	}

	b, err := json.Marshal(m)
	if err != nil {
		return jsonifyErr(fmt.Errorf("failed to marshall JSON attributes: %w", err))
	}
	return string(b)
}

// clone returns a copy of the handler with the same settings.
func (h *PrettyHandler) clone() *PrettyHandler {
	return &PrettyHandler{
		Logger:          h.Logger,
		TimestampFormat: h.TimestampFormat,
		Level:           h.Level,
		AddSource:       h.AddSource,
		RewriteAttrFunc: h.RewriteAttrFunc,
		BaseAttrs:       append([]slog.Attr(nil), h.BaseAttrs...),
		AttrGroups:      append([]string(nil), h.AttrGroups...),
		EnableColor:     h.EnableColor,
	}
}

// colorize applies a color function if color is enabled.
func (h *PrettyHandler) colorize(s string, f func(string, ...interface{}) string) string {
	if h.EnableColor && f != nil {
		return f(s)
	}
	return s
}

// WithWriter returns a copy of the handler with a new output writer. It enables
// color when w is a terminal file; any later call to WithColorEnabled overrides this setting.
func (h *PrettyHandler) WithWriter(w io.Writer) *PrettyHandler {
	clone := h.clone()
	clone.Logger = log.New(w, "", 0)
	file, ok := w.(*os.File)
	clone.EnableColor = ok && file != nil && isatty.IsTerminal(file.Fd())
	return clone
}

// WithTimeLayout returns a copy of the handler with a new timestamp format.
func (h *PrettyHandler) WithTimeLayout(layout string) *PrettyHandler {
	clone := h.clone()
	clone.TimestampFormat = layout
	return clone
}

// WithLogLevel returns a copy of the handler with a new minimum log level.
func (h *PrettyHandler) WithLogLevel(l slog.Leveler) *PrettyHandler {
	clone := h.clone()
	clone.Level = l
	return clone
}

// WithSourceInfo returns a copy of the handler with source info enabled or disabled.
func (h *PrettyHandler) WithSourceInfo(v bool) *PrettyHandler {
	clone := h.clone()
	clone.AddSource = v
	return clone
}

// WithAttrRewriter returns a copy of the handler with a new attribute rewriter.
func (h *PrettyHandler) WithAttrRewriter(f RewriteAttrFunc) *PrettyHandler {
	clone := h.clone()
	clone.RewriteAttrFunc = f
	return clone
}

// WithColorEnabled returns a copy of the handler with color enabled or disabled.
// When called after WithWriter, this setting overrides the writer's terminal detection.
func (h *PrettyHandler) WithColorEnabled(enabled bool) *PrettyHandler {
	clone := h.clone()
	clone.EnableColor = enabled
	return clone
}

// WithAttrs returns a copy of the handler with additional base attributes.
func (h *PrettyHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := h.clone()
	clone.BaseAttrs = append(clone.BaseAttrs, attrs...)
	return clone
}

// WithGroup returns a copy of the handler with an additional attribute group.
func (h *PrettyHandler) WithGroup(name string) slog.Handler {
	clone := h.clone()
	clone.AttrGroups = append(clone.AttrGroups, name)
	return clone
}

// Enabled reports whether the handler handles records at the given level.
func (h *PrettyHandler) Enabled(_ context.Context, l slog.Level) bool {
	return l.Level() >= h.Level.Level()
}

// Handle formats and outputs a log record.
func (h *PrettyHandler) Handle(_ context.Context, r slog.Record) error {
	if h.Logger == nil {
		return fmt.Errorf("logger is not initialized")
	}

	parts := partsPool.Get().([]interface{})
	parts = parts[:0]
	defer partsPool.Put(parts[:0])

	if h.TimestampFormat != "" {
		parts = append(parts, h.colorize(r.Time.Format(h.TimestampFormat), color.WhiteString))
	}

	parts = append(parts, h.formatLevelLabel(r), h.colorize(r.Message, color.CyanString))

	if attrStr, err := h.renderAttrs(r); err == nil && attrStr != "" {
		parts = append(parts, attrStr)
	} else if err != nil {
		return err
	}

	if h.AddSource && r.PC != 0 {
		if src := formatSourceInfo(r); src != "" {
			parts = append(parts, h.colorize(src, color.GreenString))
		}
	}

	h.Logger.Println(parts...)
	return nil
}

// formatLevelLabel returns the formatted log level label, with color if enabled.
func (h *PrettyHandler) formatLevelLabel(r slog.Record) string {
	return internal.FormatLevelLabel(r, h.EnableColor)
}

// renderAttrs collects and formats attributes for a log record.
func (h *PrettyHandler) renderAttrs(r slog.Record) (string, error) {
	var attrs []slog.Attr
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a)
		return true
	})
	attrs = append(attrs, h.BaseAttrs...)

	m := flattenAttrs(attrs, h.AttrGroups, h.RewriteAttrFunc)
	if len(m) == 0 {
		return "", nil
	}

	for i := len(h.AttrGroups) - 1; i >= 0; i-- {
		m = map[string]any{h.AttrGroups[i]: m}
	}

	return h.jsonAttrFormatter(m), nil
}

// flattenAttrs flattens attributes and groups into a map for formatting.
func flattenAttrs(attrs []slog.Attr, groups []string, replace func([]string, slog.Attr) slog.Attr) map[string]any {
	out := make(map[string]any, len(attrs))
	for _, a := range attrs {
		if replace != nil {
			a = replace(groups, a)
		}
		value := a.Value.Any()
		if a.Value.Kind() == slog.KindGroup {
			value = flattenAttrs(a.Value.Group(), append(groups, a.Key), replace)
		} else {
			value = formatErrorValue(value)
		}
		if v, ok := out[a.Key]; ok {
			xs, ok := v.([]any)
			if ok {
				out[a.Key] = append(xs, value)
			} else {
				out[a.Key] = []any{v, value}
			}
		} else {
			out[a.Key] = value
		}
	}
	return out
}

func formatErrorValue(value any) any {
	if _, ok := value.(json.Marshaler); ok {
		return value
	}
	err, ok := value.(error)
	if !ok || err == nil {
		return value
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		causes := joined.Unwrap()
		causeMessages := make([]string, 0, len(causes))
		messages := make([]any, 0, len(causes))
		for _, cause := range causes {
			if cause != nil {
				causeMessages = append(causeMessages, cause.Error())
				messages = append(messages, formatErrorValue(cause))
			}
		}
		if err.Error() == strings.Join(causeMessages, "\n") {
			return messages
		}
	}
	return err.Error()
}

// formatSourceInfo returns a string with file, line, and function name for the log record.
func formatSourceInfo(r slog.Record) string {
	if r.PC == 0 {
		return ""
	}
	fs := runtime.CallersFrames([]uintptr{r.PC})
	f, _ := fs.Next()
	funcName, file := f.Function, f.File
	if f.Function == "" {
		funcName = "unknown-function"
	}
	if file == "" {
		file = "unknown-file"
	}
	funcName = filepath.Base(funcName)
	file = filepath.Base(file)
	if i := internal.LastDot(funcName); i >= 0 {
		funcName = funcName[i:]
	}
	return fmt.Sprintf("%s:%d%s", file, f.Line, funcName)
}
