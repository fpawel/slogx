# slogx

`slogx` contains handlers and helpers for Go's standard `log/slog` package. It provides formatted JSON and YAML output, context attributes, and in-memory log capture for tests.

Install it with:

```sh
go get github.com/fpawel/slogx
```

The root package provides `slogx.Since`, which returns a `slog.Attr` with the elapsed time since a given time.

## slogpretty

Writes slog records with JSON attributes and optional terminal colors.

```go
package main

import (
	"errors"
	"log/slog"
	"os"

	"github.com/fpawel/slogx/slogpretty"
)

func main() {
	handler := slogpretty.NewPrettyHandler().WithTimeLayout("").WithWriter(os.Stdout)
	slog.New(handler).Error("request failed", "reason", errors.New("connection refused"))
}
```

Output:

```text
ERROR  request failed {"reason":"connection refused"}
```

## slogctx

Adds attributes stored in a context to log records.

```go
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/fpawel/slogx/slogctx"
)

func main() {
	handler := slogctx.NewHandler(slog.NewJSONHandler(os.Stdout, nil))
	logger := slog.New(handler)
	ctx := slogctx.WithValues(context.Background(), "request_id", "r-123")
	logger.InfoContext(ctx, "request started")
}
```

## slogtest

Captures records in memory for assertions in tests.

```go
package example

import (
	"testing"

	"github.com/fpawel/slogx/slogtest"
)

func TestLog(t *testing.T) {
	logger, observed := slogtest.NewTestLogger(t)
	logger.Info("started")
	if got := observed.Logs()[0].Message; got != "started" {
		t.Fatalf("message = %q", got)
	}
}
```

## slogyaml

Writes slog records as YAML.

```go
package main

import (
	"log/slog"
	"os"

	"github.com/fpawel/slogx/slogyaml"
)

func main() {
	logger := slog.New(slogyaml.NewYAMLHandler().WithWriter(os.Stdout))
	logger.Info("started", "request_id", "r-123")
}
```

Package reference: [pkg.go.dev/github.com/fpawel/slogx](https://pkg.go.dev/github.com/fpawel/slogx).

## License

[MIT](LICENSE)
