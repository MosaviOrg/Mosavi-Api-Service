package infra

import (
	"context"
	"database/sql"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lib/pq"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// A password with URL delimiters must round-trip through both drivers and never show up in a logged connect error.
const trickyPassword = `p@ss/w?rd%:x#&=+ y`

func TestPostgresDSNRoundTrip(t *testing.T) {
	for _, raw := range []bool{false, true} {
		dsn := postgresDSN("127.0.0.1", "1", "app:user", trickyPassword, "moss", "disable", "Asia/Tokyo", "moss_api", raw)

		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatalf("url.Parse: %v", err)
		}
		if pw, _ := u.User.Password(); pw != trickyPassword || u.User.Username() != "app:user" {
			t.Errorf("raw=%v: user/password do not round-trip: %q %q", raw, u.User.Username(), pw)
		}
		q := u.Query()
		if q.Get("search_path") != "moss_api" || q.Get("sslmode") != "disable" || q.Get("timezone") != "Asia/Tokyo" {
			t.Errorf("raw=%v: parameters: %v", raw, q)
		}

		// pgx (used by the GORM driver)
		cfg, err := pgx.ParseConfig(dsn)
		if err != nil {
			t.Fatalf("pgx.ParseConfig: %v", err)
		}
		if cfg.Password != trickyPassword || cfg.User != "app:user" || cfg.Database != "moss" {
			t.Errorf("raw=%v: pgx parsed %q/%q/%q", raw, cfg.User, cfg.Password, cfg.Database)
		}

		// lib/pq (used by ent)
		kv, err := pq.ParseURL(dsn)
		if err != nil {
			t.Fatalf("pq.ParseURL: %v", err)
		}
		if !strings.Contains(kv, "password='"+trickyPassword+"'") || !strings.Contains(kv, "dbname='moss'") || !strings.Contains(kv, "user='app:user'") {
			t.Errorf("raw=%v: pq parsed %q", raw, log.Scrub(kv))
		}
	}
}

// The GORM postgres driver reads the timezone from the raw DSN text; the raw form keeps it loadable.
func TestPostgresDSNRawTimezoneForGorm(t *testing.T) {
	matcher := regexp.MustCompile("(time_zone|TimeZone|timezone)=(.*?)($|&| )") // same expression as gorm.io/driver/postgres
	dsn := postgresDSN("db", "5432", "u", "pw", "moss", "disable", "Asia/Tokyo", "moss_group", true)
	m := matcher.FindStringSubmatch(dsn)
	if len(m) < 3 || m[2] != "Asia/Tokyo" {
		t.Fatalf("gorm would read timezone %v from %q", m, dsn)
	}
	if _, err := time.LoadLocation(m[2]); err != nil {
		t.Fatalf("timezone not loadable: %v", err)
	}
}

func TestConnectErrorDoesNotLeakCredentials(t *testing.T) {
	dsn := postgresDSN("127.0.0.1", "1", "secretuser", trickyPassword, "secretdb", "disable", "UTC", "", false)

	// lib/pq through database/sql, as ent opens it
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pingErr := db.PingContext(ctx)
	if pingErr == nil {
		t.Skip("something listens on 127.0.0.1:1")
	}

	// pgx, as the GORM driver opens it
	_, pgxErr := pgx.Connect(ctx, postgresDSN("127.0.0.1", "1", "secretuser", trickyPassword, "secretdb", "disable", "UTC", "", true))
	if pgxErr == nil {
		t.Skip("something listens on 127.0.0.1:1")
	}

	for _, err := range []error{pingErr, pgxErr} {
		got := log.SafeErr(err)
		for _, leak := range []string{trickyPassword, "p@ss", "secretuser", "secretdb", "127.0.0.1"} {
			if strings.Contains(got, leak) {
				t.Errorf("logged error leaks %q: %q", leak, got)
			}
		}
	}
}
