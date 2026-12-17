package infra

import (
	"net"
	"net/url"
)

// postgresDSN builds a postgres:// connection URL. The user and password are escaped by url.UserPassword and the
// parameters by url.Values, so a password containing @ / ? % : # & works; the DSN is never assembled by string
// formatting. An empty searchPath leaves search_path out.
//
// rawTimezone appends the timezone parameter unescaped at the end: the GORM postgres driver reads TimeZone from the
// raw DSN text (it would get "Asia%2FTokyo" and fail to load the location), so the GORM connection keeps the plain
// form it always had. lib/pq decodes the parameter, so the ent connections use the escaped form.
func postgresDSN(host, port, user, password, dbname, sslmode, timezone, searchPath string, rawTimezone bool) string {
	q := url.Values{}
	q.Set("sslmode", sslmode)
	if !rawTimezone {
		q.Set("timezone", timezone)
	}
	if searchPath != "" {
		q.Set("search_path", searchPath)
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, port),
		Path:     "/" + dbname,
		RawQuery: q.Encode(),
	}
	dsn := u.String()
	if rawTimezone {
		dsn += "&timezone=" + timezone
	}
	return dsn
}
