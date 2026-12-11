package slogpretty

import (
	"log/slog"
	"os"
)

// ExampleNewPrettyHandler_basic shows basic handler configuration.
func ExampleNewPrettyHandler_basic() {
	h := NewPrettyHandler().
		WithColorEnabled(false).
		WithTimeLayout("").
		WithWriter(os.Stdout)
	logger := slog.New(h)
	logger.Info("Hello, world!", slog.String("user", "alice"), "user", "bob")
	// Output:
	// INFO  Hello, world! {"user":["alice","bob"]}
}

// ExampleNewPrettyHandler_withAttrsAndGroups shows grouped attributes.
func ExampleNewPrettyHandler_withAttrsAndGroups() {
	h := NewPrettyHandler().
		WithColorEnabled(false).
		WithTimeLayout("").
		WithWriter(os.Stdout)

	logger := slog.New(h)
	logger.Info("Order created",
		slog.Group("order",
			slog.Int("id", 123),
			slog.String("status", "paid"),
		),
		slog.String("user", "bob"),
	)
	// Output:
	// INFO  Order created {"order":{"id":123,"status":"paid"},"user":"bob"}
}
