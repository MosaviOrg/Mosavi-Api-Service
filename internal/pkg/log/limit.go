package log

import (
	"fmt"
	"sync"
	"time"
)

// Limiter lets one WARN (or ERROR) line through per interval and writes the others at DEBUG, for lines that a flood of
// client input or a dependency outage could repeat without bound. The next line let through says how many lines were
// held back.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
	held     int
	now      func() time.Time
}

// NewLimiter returns a Limiter that writes at most one WARN line per interval.
func NewLimiter(interval time.Duration) *Limiter {
	return &Limiter{interval: interval, now: time.Now}
}

// Allow reports whether a line may be written at WARN now and, if so, how many lines were held back since the
// previous WARN line.
func (l *Limiter) Allow() (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Before(l.next) {
		l.held++
		return false, 0
	}
	held := l.held
	l.held = 0
	l.next = now.Add(l.interval)
	return true, held
}

// Warnf writes the line at WARN when the limiter allows it (with the number of lines held back since the previous
// WARN line), otherwise at DEBUG. cl may be nil (package-level logger, no trace ids).
func (l *Limiter) Warnf(cl *ContextLogger, template string, args ...interface{}) {
	if cl == nil {
		cl = WithFields()
	}
	ok, held := l.Allow()
	if !ok {
		cl.Debugf(template, args...)
		return
	}
	if held > 0 {
		cl.Warnf("%s (%d similar lines since the previous one were written at DEBUG)", fmt.Sprintf(template, args...), held)
		return
	}
	cl.Warnf(template, args...)
}

// Errorf is Warnf for a server fault that is handled where it is logged but may repeat once per request during an
// outage: one ERROR line per interval (with the number held back), the others at DEBUG.
func (l *Limiter) Errorf(cl *ContextLogger, template string, args ...interface{}) {
	if cl == nil {
		cl = WithFields()
	}
	ok, held := l.Allow()
	if !ok {
		cl.Debugf(template, args...)
		return
	}
	if held > 0 {
		cl.Errorf("%s (%d similar lines since the previous one were written at DEBUG)", fmt.Sprintf(template, args...), held)
		return
	}
	cl.Errorf(template, args...)
}
