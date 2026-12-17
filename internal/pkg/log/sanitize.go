package log

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
)

// SafeErr returns the text of err for a log line without the connection details that driver and network errors carry:
// a PostgreSQL connect error names the database user, database name, address and host name, a connection-string parse
// error the host and user, a *net.OpError the local and remote addresses, a *url.Error the full URL (a Slack webhook
// URL is itself the secret). Use it whenever an error from the database, Redis or an HTTP call is logged.
func SafeErr(err error) string {
	if err == nil {
		return "<nil>"
	}
	// a connection string that pgx cannot parse: its message and wrapped error may quote the host and the user
	var parseErr *pgconn.ParseConfigError
	if errors.As(err, &parseErr) {
		return "cannot parse the database connection string (check host, port, user, password and database)"
	}
	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		// keep only the reason: the SQLSTATE of a server answer, or the operation of a network failure
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			return "failed to connect to the database: SQLSTATE " + pgErr.Code
		}
		if s, ok := netReason(err); ok {
			return "failed to connect to the database: " + s
		}
		return "failed to connect to the database"
	}
	// lib/pq: authentication (class 28) and unknown database (3D) answers name the user or the database
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		code := string(pqErr.Code)
		if strings.HasPrefix(code, "28") || strings.HasPrefix(code, "3D") {
			return "the database refused the connection: SQLSTATE " + code
		}
		return Scrub(err.Error())
	}
	// an HTTP call: the URL may carry credentials (webhook path, query string); keep the operation, host and reason
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		host := ""
		if u, perr := url.Parse(urlErr.URL); perr == nil {
			host = u.Hostname()
		}
		reason := "invalid URL"
		if urlErr.Err != nil {
			if s, ok := netReason(urlErr.Err); ok {
				reason = s
			} else if host != "" {
				reason = Scrub(urlErr.Err.Error())
			}
		}
		if host == "" {
			return urlErr.Op + ": " + reason
		}
		return urlErr.Op + " " + host + ": " + reason
	}
	if s, ok := netReason(err); ok {
		return s
	}
	return Scrub(err.Error())
}

// netReason describes a network failure without addresses or host names.
func netReason(err error) (string, bool) {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "lookup failed: " + dnsErr.Err, true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Err != nil {
		return opErr.Op + " " + opErr.Net + ": " + Scrub(opErr.Err.Error()), true
	}
	return "", false
}

var (
	// scheme://user:password@host/path?query#fragment: keep scheme and host (the path of a webhook URL is the secret)
	urlPattern = regexp.MustCompile(`\b([a-zA-Z][a-zA-Z0-9+.\-]*://)(?:[^/\s"'@]*@)?([^/\s"'?#]*)[^\s"']*`)
	// key=value pairs of connection strings and PostgreSQL connect errors
	kvPattern = regexp.MustCompile("(?i)\\b(user|password|passwd|pwd|database|dbname|host|hostaddr|token|secret)=(\"[^\"]*\"|'[^']*'|[^\\s`'\"&]+)")
	// PostgreSQL messages that quote the role or the database: `for user "x"`, `role "x"`, `database "x"`
	quotedNamePattern = regexp.MustCompile(`(?i)\b(user|role|database) "[^"]*"`)
	// IPv4 address with an optional port
	ipv4Pattern = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d+)?\b`)
	// bracketed IPv6 address with an optional port, and bare IPv6 addresses with 8 groups or a "::"
	ipv6Pattern = regexp.MustCompile(`\[[0-9a-fA-F:.]+(?:%[0-9a-zA-Z]+)?\](?::\d+)?|\b(?:[0-9a-fA-F]{1,4}:){7}[0-9a-fA-F]{1,4}\b|(?:[0-9a-fA-F]{1,4})?::(?:[0-9a-fA-F]{1,4}:){0,6}[0-9a-fA-F]{1,4}\b`)
)

// Scrub removes connection details from a message: URL credentials, paths and query strings, key=value connection
// parameters (user, password, database, host, token, secret), quoted role / database names and IP addresses.
func Scrub(s string) string {
	s = urlPattern.ReplaceAllString(s, "$1$2")
	s = kvPattern.ReplaceAllString(s, "$1=<masked>")
	s = quotedNamePattern.ReplaceAllString(s, `$1 "<masked>"`)
	s = ipv6Pattern.ReplaceAllString(s, "<addr>")
	s = ipv4Pattern.ReplaceAllString(s, "<addr>")
	return s
}
