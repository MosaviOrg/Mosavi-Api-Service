package cron

import (
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

// runTick runs one scheduled refresh: a returned error is logged once at ERROR, a panic is recovered and logged at
// ERROR with its stack, so the ticker goroutine (and the process) keeps running.
func runTick(name, what string, refresh func() error) {
	defer func() {
		if r := recover(); r != nil {
			log.Recovered(nil, name+" "+what, r)
		}
	}()
	log.Infof("%s %s", name, what)
	if err := refresh(); err != nil {
		log.Errorf("%s %s failed: %s", name, what, log.SafeErr(err))
	}
}
