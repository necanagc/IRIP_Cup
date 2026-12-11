package repository

import (
	"backend-go/internal/domain"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapDBError(t *testing.T) {
	if err := mapDBError(nil); err != nil {
		t.Fatalf("nil error mapped to %v", err)
	}
	if err := mapDBError(pgx.ErrNoRows); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ErrNoRows mapped to %v, want ErrNotFound", err)
	}

	unavailable := []struct {
		name string
		err  error
	}{
		{"deadline exceeded", context.DeadlineExceeded},
		{"eof", io.EOF},
		{"unexpected eof", io.ErrUnexpectedEOF},
		{"connect error", &pgconn.ConnectError{}},
		{"net error", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}},
		{"pg connection exception", &pgconn.PgError{Code: "08006"}},
		{"pg admin shutdown", &pgconn.PgError{Code: "57P01"}},
		{"pg cannot connect now", &pgconn.PgError{Code: "57P03"}},
		{"pg too many connections", &pgconn.PgError{Code: "53300"}},
	}
	for _, tt := range unavailable {
		t.Run(tt.name, func(t *testing.T) {
			got := mapDBError(tt.err)
			if !errors.Is(got, domain.ErrServiceUnavailable) {
				t.Fatalf("got %v, want ErrServiceUnavailable", got)
			}
			if strings.HasPrefix(got.Error(), domain.ErrServiceUnavailable.Error()) {
				t.Fatalf("error %q must not start with client sentinel prefix", got.Error())
			}
		})
	}

	other := []struct {
		name string
		err  error
	}{
		{"canceled", context.Canceled},
		{"unique violation", &pgconn.PgError{Code: "23505"}},
		{"syntax error", &pgconn.PgError{Code: "42601"}},
		{"generic", errors.New("boom")},
	}
	for _, tt := range other {
		t.Run(tt.name, func(t *testing.T) {
			got := mapDBError(tt.err)
			if errors.Is(got, domain.ErrServiceUnavailable) {
				t.Fatalf("got %v, must not be ErrServiceUnavailable", got)
			}
		})
	}
}
