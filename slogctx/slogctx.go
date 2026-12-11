// Package slogctx adds structured attributes from context.Context to slog records.
package slogctx

import (
	"context"
	"log/slog"
	"slices"
)

type (
	// Handler adds attributes stored in context.Context to records handled by its wrapped handler.
	Handler struct {
		slog.Handler
	}

	// fieldsData stores a slice of key-value pairs for logging.
	fieldsData struct {
		slice []field
	}

	// field represents a key-value pair for logging.
	field struct {
		key string
		val any
	}
)

// contextKeyFields is used as a unique key for storing attributes in context.Context.
// This key is unexported, so only this package can access the stored values.
var contextKeyFields = &struct{}{}

// Ensure Handler implements slog.Handler.
var _ slog.Handler = Handler{}

// NewHandler returns a handler that adds context attributes to records.
func NewHandler(handler slog.Handler) slog.Handler {
	return Handler{Handler: handler}
}

// Enabled checks if the given log level is enabled for this context.
// It uses the underlying slog.Handler's Enabled method.
func (h Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.Handler.Enabled(ctx, level)
}

// Handle adds attributes from context to the log record.
// It retrieves attributes from context.Context using the contextKeyFields key.
// Multiple values for the same key are all added to the record.
func (h Handler) Handle(ctx context.Context, record slog.Record) error {
	if p, ok := ctx.Value(contextKeyFields).(*fieldsData); ok {
		for _, f := range p.slice {
			record.AddAttrs(slog.Any(f.key, f.val))
		}
	}
	return h.Handler.Handle(ctx, record)
}

// WithAttrs returns a new Handler with additional attributes.
// The attributes are added to the log record when Handle is called.
func (h Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return Handler{
		h.Handler.WithAttrs(attrs),
	}
}

// WithGroup returns a new Handler with an attribute group.
// The group name is used to group attributes in the log output.
func (h Handler) WithGroup(name string) slog.Handler {
	return Handler{
		Handler: h.Handler.WithGroup(name),
	}
}

// WithValues returns a new context with the provided key-value pairs added for logging.
// Only string keys are accepted and empty keys are ignored.
// If args has an odd length, its last value is ignored. Duplicate keys are preserved.
func WithValues(ctx context.Context, args ...any) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}

	n := len(args)
	if n%2 != 0 {
		n--
	}
	if n == 0 {
		return ctx
	}

	newFields := make([]field, 0, n/2)
	for i := 0; i+1 < n; i += 2 {
		key, ok := args[i].(string)
		if !ok || key == "" {
			continue
		}
		newFields = append(newFields, field{key: key, val: args[i+1]})
	}
	if len(newFields) == 0 {
		return ctx
	}

	p, _ := ctx.Value(contextKeyFields).(*fieldsData)
	if p == nil || len(p.slice) == 0 {
		return context.WithValue(ctx, contextKeyFields, &fieldsData{slice: newFields})
	}

	combined := append(slices.Clone(p.slice), newFields...)
	return context.WithValue(ctx, contextKeyFields, &fieldsData{slice: combined})
}

// WithUniqueValues returns a new context with the provided key-value pairs added for logging,
// replacing any existing values for the same keys.
// Only string keys are accepted and empty keys are ignored.
// If args has an odd length, its last value is ignored.
func WithUniqueValues(ctx context.Context, args ...any) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}

	n := len(args)
	if n%2 != 0 {
		n-- // odd value is ignored
	}
	if n == 0 {
		return ctx
	}

	newFields := make([]field, 0, n/2)
	replaceSet := make(map[string]struct{}, n/2)
	for i := 0; i+1 < n; i += 2 {
		key, ok := args[i].(string)
		if !ok || key == "" {
			continue
		}
		replaceSet[key] = struct{}{}
		newFields = append(newFields, field{key: key, val: args[i+1]})
	}
	if len(newFields) == 0 {
		return ctx
	}

	var existing []field
	if p, ok := ctx.Value(contextKeyFields).(*fieldsData); ok && len(p.slice) > 0 {
		existing = p.slice
	}

	result := make([]field, 0, len(existing)+len(newFields))

	for _, f := range existing {
		if _, replace := replaceSet[f.key]; !replace {
			result = append(result, f)
		}
	}

	combined := append(result, newFields...)

	return context.WithValue(ctx, contextKeyFields, &fieldsData{slice: combined})
}

// WithoutAllKeys returns a new context with all logging attributes removed.
func WithoutAllKeys(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextKeyFields, nil)
}

// WithoutKeys returns a new context with the specified keys removed from the logging attributes.
func WithoutKeys(ctx context.Context, keys ...string) context.Context {
	if ctx == nil || len(keys) == 0 {
		return ctx
	}

	p, ok := ctx.Value(contextKeyFields).(*fieldsData)
	if !ok || p == nil || len(p.slice) == 0 {
		return ctx
	}

	keySet := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		keySet[k] = struct{}{}
	}

	result := make([]field, 0, len(p.slice))
	for _, f := range p.slice {
		if _, skip := keySet[f.key]; !skip {
			result = append(result, f)
		}
	}

	if len(result) == 0 {
		return context.WithValue(ctx, contextKeyFields, nil)
	}
	return context.WithValue(ctx, contextKeyFields, &fieldsData{slice: result})
}

// GetFirstValue retrieves the first value associated with the given key from the context attributes.
// Returns the value and true if found, or (nil, false) if the key is empty or not present.
//
// Example:
//
//	val, ok := GetFirstValue(ctx, "userID")
//	if ok { /* use val */ }
func GetFirstValue(ctx context.Context, key string) (any, bool) {
	if key == "" {
		return nil, false
	}
	p, _ := ctx.Value(contextKeyFields).(*fieldsData)
	if p == nil {
		return nil, false
	}
	for _, f := range p.slice {
		if f.key == key {
			return f.val, true
		}
	}
	return nil, false
}

// HasKey checks if the given key exists in the context attributes.
// Returns true if the key is present and not empty, otherwise false.
//
// Example:
//
//	if HasKey(ctx, "requestID") { /* ... */ }
func HasKey(ctx context.Context, key string) bool {
	if key == "" {
		return false
	}
	p, _ := ctx.Value(contextKeyFields).(*fieldsData)
	if p == nil {
		return false
	}
	for _, f := range p.slice {
		if f.key == key {
			return true
		}
	}
	return false
}
