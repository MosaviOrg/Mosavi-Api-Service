package util

// setup.go: testcontainers-go shared PG container wrapper (aligned with the channel project's ita).
//
// One container is shared globally: through `Reuse: true` + a fixed container name, multiple API test packages **share the same PG container**:
//   - the first process to enter pulls the image / starts the container
//   - later processes (including across go test invocations) attach to the existing container (zero startup cost)
//   - the container stays alive (no Terminate); Ryuk is disabled so it can be reused across invocations, cleaned up by the fixed name + an explicit
//     `docker rm moss-api-test-pg`. This avoids the impact of "starting and stopping a container per package" on the Docker daemon.
//
// An independent schema per package: the schema name is derived from the test binary name (deriveSchema -> ita_<pkg>), and each package migrates and creates tables in the same
// container on its own, completely eliminating data left over across packages.
//
// advisory lock: concurrent schema creation / migration by several packages contends for the PG shared catalog and causes DDL races; use
// pg_advisory_lock to serialize table creation. The lock is bound to a single connection and released automatically when the process exits (held until the process ends).

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
)

const (
	sharedPGContainerName = "moss-api-test-pg"
	sharedPGImage         = "postgres:16-alpine"
	testDBName            = "moss_test"
	testDBUser            = "postgres"
	testDBPass            = "postgres"
	advisoryLockID        = int64(920193192)
)

var (
	startOnce  sync.Once
	startErr   error
	sharedHost string
	sharedPort string
	pkgSchema  string
	heldLockDB *sql.DB // the connection holding the advisory lock, resident within the process
)

// PG is this test package's handle to the shared container + this package's schema.
type PG struct {
	Host   string
	Port   string
	Schema string
}

// StartSharedPG starts (or attaches to) the global shared PG container, creates this package's independent schema, and holds the advisory lock.
// Idempotent within a process; across processes it reuses the same-named container through testcontainers Reuse.
func StartSharedPG(ctx context.Context) (*PG, error) {
	startOnce.Do(func() { startErr = doStartSharedPG(ctx) })
	if startErr != nil {
		return nil, startErr
	}
	return &PG{Host: sharedHost, Port: sharedPort, Schema: pkgSchema}, nil
}

func doStartSharedPG(ctx context.Context) error {
	// Ryuk disabled: the shared container must survive across invocations and cannot be reclaimed by the session reaper.
	_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")

	req := testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: sharedPGImage,
			Name:  sharedPGContainerName,
			Env: map[string]string{
				"POSTGRES_USER":     testDBUser,
				"POSTGRES_PASSWORD": testDBPass,
				"POSTGRES_DB":       testDBName,
			},
			ExposedPorts: []string{"5432/tcp"},
			WaitingFor: wait.ForAll(
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
				wait.ForListeningPort("5432/tcp"),
			).WithDeadline(60 * time.Second),
			Labels: map[string]string{"org.mosavi.test-shared-pg": "1"},
		},
		Started: true,
		Reuse:   true,
	}
	c, err := testcontainers.GenericContainer(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to start the shared PG container: %w", err)
	}
	host, err := c.Host(ctx)
	if err != nil {
		return err
	}
	port, err := c.MappedPort(ctx, "5432/tcp")
	if err != nil {
		return err
	}
	sharedHost = host
	sharedPort = port.Port()
	pkgSchema = deriveSchema()

	// Hold the advisory lock to serialize schema creation / migration (held until the process ends).
	if err := acquireAdvisoryLock(ctx); err != nil {
		return err
	}
	// Pre-create this package's independent schema (the ent migration creates tables but not the schema, so create it first).
	return ensureSchema(ctx, pkgSchema)
}

// deriveSchema derives this package's independent schema from the test binary name (eliminating data left over across packages).
func deriveSchema() string {
	base := strings.TrimSuffix(filepath.Base(os.Args[0]), ".test")
	var b strings.Builder
	b.WriteString("ita_")
	for _, r := range strings.ToLower(base) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func baseDSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		testDBUser, testDBPass, sharedHost, sharedPort, testDBName)
}

func ensureSchema(ctx context.Context, schema string) error {
	db, err := sql.Open("postgres", baseDSN())
	if err != nil {
		return err
	}
	defer db.Close()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := db.PingContext(ctx); err == nil {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("ping to the shared PG timed out")
		}
		time.Sleep(100 * time.Millisecond)
	}
	_, err = db.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+schema)
	return err
}

// acquireAdvisoryLock blocks contending for the lock on advisoryLockID; the lock is bound to a single connection and released automatically when the process exits.
func acquireAdvisoryLock(ctx context.Context) error {
	db, err := sql.Open("postgres", baseDSN()+"&application_name=ita-lock")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "SELECT pg_advisory_lock($1)", advisoryLockID); err != nil {
		db.Close()
		return fmt.Errorf("failed to acquire the advisory lock: %w", err)
	}
	heldLockDB = db
	return nil
}

// Config builds the config.Env used by ita: MosaviUserDB points at this package's schema in the shared container, and Relays points at the given relay.
// Basic.MosaviServiceNsec left empty -> the encryption middleware is not mounted (ita uses plaintext).
func (pg *PG) Config(relays []string) config.Env {
	return config.Env{
		MosaviUserDB: config.MosaviUserDB{
			Host:     pg.Host,
			Port:     pg.Port,
			User:     testDBUser,
			Password: testDBPass,
			Name:     testDBName,
			Path:     pg.Schema, // ent search_path + repo table name prefix = this package's schema
			SSLMode:  "disable",
			Timezone: "UTC",
		},
		Relays: config.Relays{MossRelays: relays},
	}
}

// Open returns a *sql.DB connected directly to the test database (for assertions), with search_path set to this package's schema,
// so data.sql / result.sql use the unqualified table name user_profile and it resolves to this package's schema.
func (pg *PG) Open() (*sql.DB, error) {
	return sql.Open("postgres", baseDSN()+"&search_path="+pg.Schema)
}
