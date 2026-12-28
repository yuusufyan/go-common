package database

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/yuusufyan/go-common/pkg/logger"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	secretEmail = "owner@example.com"
	secretHash  = "hash-0f3a9c"
)

var errConnRefused = errors.New("connection refused")

// failingPool fails every query and accepts every exec, so both the error and the
// slow-query branches can be reached without a database.
type failingPool struct{}

func (failingPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errConnRefused
}

func (failingPool) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return okResult{}, nil
}

func (failingPool) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, errConnRefused
}

func (failingPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row {
	return nil
}

type okResult struct{}

func (okResult) LastInsertId() (int64, error) { return 0, nil }
func (okResult) RowsAffected() (int64, error) { return 1, nil }

type loggedUser struct {
	ID    int64
	Email string
}

func newTestDB(t *testing.T, buf *bytes.Buffer) *gorm.DB {
	t.Helper()
	gl := NewGormLogger(logger.NewWithConfig(logger.Config{JSON: true, Output: buf}))
	// Every successful query counts as slow.
	gl.SlowThreshold = -1

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: failingPool{}}), &gorm.Config{
		Logger:                 gl,
		SkipDefaultTransaction: true,
		DisableAutomaticPing:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestGormLoggerOmitsParams(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		run   func(db *gorm.DB)
		level string
		msg   string
	}{
		{
			name: "query error",
			run: func(db *gorm.DB) {
				db.Where("email = ? AND password_hash = ?", secretEmail, secretHash).First(&loggedUser{})
			},
			level: "error",
			msg:   "DB Error",
		},
		{
			name: "raw scan error",
			run: func(db *gorm.DB) {
				var u loggedUser
				db.Raw("SELECT id, email FROM users WHERE email = ? AND password_hash = ?", secretEmail, secretHash).Scan(&u)
			},
			level: "error",
			msg:   "DB Error",
		},
		{
			name: "slow exec",
			run: func(db *gorm.DB) {
				db.Exec("UPDATE users SET password_hash = ? WHERE email = ?", secretHash, secretEmail)
			},
			level: "warning",
			msg:   "Slow Query Detected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			tt.run(newTestDB(t, &buf))

			out := buf.String()
			if strings.Contains(out, secretEmail) || strings.Contains(out, secretHash) {
				t.Fatalf("log contains a parameter value: %s", out)
			}

			lines := strings.Split(strings.TrimSpace(out), "\n")
			if len(lines) != 1 {
				t.Fatalf("got %d log lines, want 1: %s", len(lines), out)
			}
			var entry struct {
				Level string `json:"level"`
				Msg   string `json:"msg"`
				SQL   string `json:"sql"`
			}
			if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
				t.Fatal(err)
			}
			if entry.Level != tt.level || !strings.HasPrefix(entry.Msg, tt.msg) {
				t.Fatalf("level=%q msg=%q, want %q %q", entry.Level, entry.Msg, tt.level, tt.msg)
			}
			if !strings.Contains(entry.SQL, "$1") || !strings.Contains(entry.SQL, "$2") {
				t.Fatalf("sql=%q, want placeholders", entry.SQL)
			}
		})
	}
}

func TestGormLoggerParamsFilter(t *testing.T) {
	t.Parallel()
	const query = "SELECT * FROM users WHERE email = $1"

	sql, params := NewGormLogger(logger.NewWithConfig(logger.Config{})).ParamsFilter(context.Background(), query, secretEmail)
	if sql != query || params != nil {
		t.Fatalf("got %q %v, want %q and no params", sql, params, query)
	}
}
