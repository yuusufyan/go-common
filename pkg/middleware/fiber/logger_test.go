package fiber

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	gofiber "github.com/gofiber/fiber/v3"
	"github.com/yuusufyan/go-common/pkg/apperror"
	"github.com/yuusufyan/go-common/pkg/logger"
	"github.com/yuusufyan/go-common/pkg/utils"
)

func TestLoggerStatusMatchesResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    string
		handler gofiber.Handler
		status  int
		level   string
	}{
		{
			name:    "ok",
			path:    "/r",
			handler: func(c gofiber.Ctx) error { return c.SendString("ok") },
			status:  200,
			level:   "info",
		},
		{
			name:    "status written by handler",
			path:    "/r",
			handler: func(c gofiber.Ctx) error { return c.SendStatus(404) },
			status:  404,
			level:   "warning",
		},
		{
			name:    "app error",
			path:    "/r",
			handler: func(c gofiber.Ctx) error { return apperror.Unauthorized("invalid credentials") },
			status:  401,
			level:   "warning",
		},
		{
			name: "app error after status set",
			path: "/r",
			handler: func(c gofiber.Ctx) error {
				c.Status(201)
				return apperror.Conflict("duplicate")
			},
			status: 409,
			level:  "warning",
		},
		{
			name:    "fiber error",
			path:    "/r",
			handler: func(c gofiber.Ctx) error { return gofiber.NewError(429, "too many requests") },
			status:  429,
			level:   "warning",
		},
		{
			name:    "wrapped app error",
			path:    "/r",
			handler: func(c gofiber.Ctx) error { return errors.Join(errors.New("ctx"), apperror.BadRequest("bad")) },
			status:  400,
			level:   "warning",
		},
		{
			name:    "app error 5xx",
			path:    "/r",
			handler: func(c gofiber.Ctx) error { return apperror.InternalServer("failed") },
			status:  500,
			level:   "error",
		},
		{
			name:    "plain error",
			path:    "/r",
			handler: func(c gofiber.Ctx) error { return errors.New("db down") },
			status:  500,
			level:   "error",
		},
		{
			name:    "unknown route",
			path:    "/missing",
			handler: func(c gofiber.Ctx) error { return c.SendString("ok") },
			status:  404,
			level:   "warning",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			log := logger.NewWithConfig(logger.Config{JSON: true, Output: &buf})

			app := gofiber.New(gofiber.Config{ErrorHandler: utils.NewErrorHandler(log)})
			app.Use(Logger(log))
			app.Get("/r", tt.handler)

			resp, err := app.Test(httptest.NewRequest("GET", tt.path, nil))
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tt.status {
				t.Fatalf("response status=%d, want %d", resp.StatusCode, tt.status)
			}

			entry := requestLogEntry(t, buf.String())
			if entry.Status != resp.StatusCode || entry.Level != tt.level {
				t.Fatalf("logged status=%d level=%q, want %d %q", entry.Status, entry.Level, resp.StatusCode, tt.level)
			}
		})
	}
}

type requestLog struct {
	Level  string `json:"level"`
	Msg    string `json:"msg"`
	Status int    `json:"status"`
}

// requestLogEntry returns the single request line; the error handler may log its own lines.
func requestLogEntry(t *testing.T, out string) requestLog {
	t.Helper()
	var found []requestLog
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var e requestLog
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}
		if strings.HasPrefix(e.Msg, "HTTP Request") {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		t.Fatalf("got %d request log lines, want 1: %s", len(found), out)
	}
	return found[0]
}
