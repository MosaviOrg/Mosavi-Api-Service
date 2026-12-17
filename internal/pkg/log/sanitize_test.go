package log

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
)

func TestSafeErrPqAuthError(t *testing.T) {
	err := fmt.Errorf("open: %w", &pq.Error{Code: "28P01", Message: `password authentication failed for user "dbadmin"`})
	got := SafeErr(err)
	if strings.Contains(got, "dbadmin") || !strings.Contains(got, "28P01") {
		t.Errorf("SafeErr = %q", got)
	}
}

func TestSafeErrPqQueryErrorKept(t *testing.T) {
	err := &pq.Error{Code: "42P01", Message: `relation "groups" does not exist`}
	if got := SafeErr(err); !strings.Contains(got, `relation "groups" does not exist`) {
		t.Errorf("SafeErr = %q", got)
	}
}

// A real connect error of pgx names user, database and address; only the network operation may remain.
func TestSafeErrPgconnConnectError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := url.URL{Scheme: "postgres", User: url.UserPassword("secretuser", "s3cr3t@pw"), Host: "127.0.0.1:1", Path: "/secretdb",
		RawQuery: "sslmode=disable&connect_timeout=2"}
	_, err := pgconn.Connect(ctx, u.String())
	if err == nil {
		t.Skip("something listens on 127.0.0.1:1")
	}
	got := SafeErr(err)
	for _, leak := range []string{"secretuser", "s3cr3t", "secretdb", "127.0.0.1"} {
		if strings.Contains(got, leak) {
			t.Errorf("SafeErr leaks %q: %q (raw: %q)", leak, got, err.Error())
		}
	}
	if !strings.HasPrefix(got, "failed to connect to the database") {
		t.Errorf("SafeErr = %q", got)
	}
}

func TestSafeErrPgconnParseConfigError(t *testing.T) {
	_, err := pgconn.ParseConfig("postgres://" + "secretuser" + ":" + "pw" + "@" + "db.internal:notaport/secretdb")
	if err == nil {
		t.Fatal("want a parse error")
	}
	if got := SafeErr(err); strings.Contains(got, "secretuser") || strings.Contains(got, "db.internal") {
		t.Errorf("SafeErr leaks: %q", got)
	}
}

// A webhook URL is itself the secret: only the host may remain.
func TestSafeErrURLError(t *testing.T) {
	err := fmt.Errorf("slack: %w", &url.Error{Op: "Post", URL: "https://hooks.example.com/services/T000/B000/SECRETTOKEN?x=1",
		Err: &net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.IPv4(10, 1, 2, 3), Port: 443}, Err: errors.New("connection refused")}})
	got := SafeErr(err)
	if strings.Contains(got, "SECRETTOKEN") || strings.Contains(got, "10.1.2.3") || !strings.Contains(got, "hooks.example.com") {
		t.Errorf("SafeErr = %q", got)
	}
	malformed := &url.Error{Op: "parse", URL: "https://hooks.example.com/services/SECRET\x7f", Err: errors.New("net/url: invalid control character in URL")}
	if got := SafeErr(malformed); strings.Contains(got, "SECRET") {
		t.Errorf("SafeErr leaks the malformed URL: %q", got)
	}
}

func TestSafeErrNetErrors(t *testing.T) {
	op := &net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.IPv4(192, 168, 1, 5), Port: 6379}, Err: errors.New("connection refused")}
	if got := SafeErr(op); got != "dial tcp: connection refused" {
		t.Errorf("SafeErr(OpError) = %q", got)
	}
	dns := &net.DNSError{Err: "no such host", Name: "redis.internal.example"}
	if got := SafeErr(dns); strings.Contains(got, "redis.internal") {
		t.Errorf("SafeErr(DNSError) = %q", got)
	}
}

func TestScrub(t *testing.T) {
	in := `connect host=db.internal user=admin password=hunter2 dbname=maindb failed; see postgres://u:p@10.0.0.1:5432/db?sslmode=disable from [fe80::1]:5432 role "admin"`
	got := Scrub(in)
	for _, leak := range []string{"db.internal", "admin", "hunter2", "maindb", "u:p@", "10.0.0.1", "fe80::1", "sslmode"} {
		if strings.Contains(got, leak) {
			t.Errorf("Scrub leaks %q: %q", leak, got)
		}
	}
	if SafeErr(nil) != "<nil>" {
		t.Error("SafeErr(nil)")
	}
}
