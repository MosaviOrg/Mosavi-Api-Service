// Mosavi-Api-Service single binary; -mode distinguishes the resident process from the one-off process.
//
//	./moss_api_server                                          # default mode=server, starts HTTP
//	./moss_api_server -mode=server                             # explicit
//	./moss_api_server -mode=cron -job=user_profile_backfill    # one-off job
//	./moss_api_server -mode=cron -job=user_profile_backfill -batch-size=1000 -reset
//
// The design follows Mosavi-Channel-Service. When a scheduler launches the process periodically,
// it is enough to override the container command with the corresponding args,
// so one image supports many schedules.
//
// All flags are centralized at the top level of main.go - the Go flag package does not support "letting unknown flags pass"
// (the sub-FlagSet pattern cannot be cleanly layered with the top-level FlagSet). New flags for future jobs
// are also added here.
package main

import (
	"flag"
	"os"

	"github.com/MosaviOrg/Mosavi-Api-Service/cmd/cron"
	"github.com/MosaviOrg/Mosavi-Api-Service/cmd/server"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

func main() {
	fs := flag.NewFlagSet("moss_api_server", flag.ExitOnError)
	mode := fs.String("mode", "server", "run mode: server | cron")
	job := fs.String("job", "", "job to run in cron mode (e.g. user_profile_backfill)")
	batchSize := fs.Int("batch-size", 500, "user_profile_backfill: rows per batch")
	dryRun := fs.Bool("dry-run", false, "user_profile_backfill: count only, do not write")
	reset := fs.Bool("reset", false, "user_profile_backfill: clear the checkpoint and backfill from the beginning")

	if err := fs.Parse(os.Args[1:]); err != nil {
		log.Fatalf("parse top-level flags: %v", err)
	}

	switch *mode {
	case "server":
		server.Run()
	case "cron":
		cron.Run(*job, *batchSize, *dryRun, *reset)
	default:
		log.Fatalf("unknown mode: %s (expected: server | cron)", *mode)
	}
}
