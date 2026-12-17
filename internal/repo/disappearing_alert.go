package repo

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/slack"
)

const (
	// dismsgAlertInterval is the shortest time between two disappearing-message Slack alerts; alerts raised in between
	// are merged into the next message.
	dismsgAlertInterval = time.Minute
	// dismsgAlertMaxIDs is the number of event ids listed per scenario in one message; the rest are only counted.
	dismsgAlertMaxIDs = 50
)

// dismsgAlerts aggregates the alerts of all /dismsg requests: at most one Slack message per dismsgAlertInterval.
var dismsgAlerts = newAlertAggregator(dismsgAlertInterval, sendDismsgSlackAlert)

// alertAggregator merges alerts raised by many requests into one Slack message per interval, so that a burst of
// requests with missing events cannot flood the alert channel. The first alert after a quiet interval is sent at once.
type alertAggregator struct {
	mu        sync.Mutex
	interval  time.Duration
	pending   map[string]*scenarioAlerts
	total     int
	since     time.Time
	lastSent  time.Time
	scheduled bool

	send      func(text string, total int)
	now       func() time.Time
	afterFunc func(d time.Duration, f func())
}

type scenarioAlerts struct {
	count int
	ids   []string
}

func newAlertAggregator(interval time.Duration, send func(text string, total int)) *alertAggregator {
	return &alertAggregator{
		interval:  interval,
		pending:   map[string]*scenarioAlerts{},
		send:      send,
		now:       time.Now,
		afterFunc: func(d time.Duration, f func()) { time.AfterFunc(d, f) },
	}
}

// add queues alerts and schedules a flush (immediately when the last message is older than the interval).
func (a *alertAggregator) add(alerts []DisappearingMessageSyncAlert) {
	if len(alerts) == 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.total == 0 {
		a.since = a.now()
	}
	for _, alert := range alerts {
		s := a.pending[alert.Scenario]
		if s == nil {
			s = &scenarioAlerts{}
			a.pending[alert.Scenario] = s
		}
		s.count++
		if len(s.ids) < dismsgAlertMaxIDs {
			s.ids = append(s.ids, alert.EventID)
		}
		a.total++
	}
	if a.scheduled {
		return
	}
	a.scheduled = true
	delay := a.lastSent.Add(a.interval).Sub(a.now())
	if delay < 0 {
		delay = 0
	}
	a.afterFunc(delay, a.flush)
}

// flush sends the queued alerts as one message.
func (a *alertAggregator) flush() {
	a.mu.Lock()
	pending, total, since := a.pending, a.total, a.since
	a.pending = map[string]*scenarioAlerts{}
	a.total = 0
	a.scheduled = false
	a.lastSent = a.now()
	a.mu.Unlock()
	if total == 0 {
		return
	}
	a.send(formatAlerts(pending, total, since), total)
}

// formatAlerts builds the mrkdwn text: one line per scenario with its count and up to dismsgAlertMaxIDs event ids.
func formatAlerts(pending map[string]*scenarioAlerts, total int, since time.Time) string {
	scenarios := make([]string, 0, len(pending))
	for k := range pending {
		scenarios = append(scenarios, k)
	}
	sort.Strings(scenarios)

	var sb strings.Builder
	fmt.Fprintf(&sb, "*[Disappearing message alert]* %d alerts since %s\n", total, since.UTC().Format(time.RFC3339))
	for _, k := range scenarios {
		s := pending[k]
		fmt.Fprintf(&sb, "*%s* (%d items): %s", k, s.count, strings.Join(s.ids, ", "))
		if more := s.count - len(s.ids); more > 0 {
			fmt.Fprintf(&sb, " (and %d more)", more)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// sendDismsgSlackAlert posts an aggregated alert to the alert channel (the feedback channel when no alert channel is
// configured). The alert is best effort: a deployment without a webhook skips it.
func sendDismsgSlackAlert(text string, total int) {
	reportUrl := config.EnvConfig.Slack.AlertWebhooksBaseUrl
	if reportUrl == "" {
		reportUrl = config.EnvConfig.Slack.WebhooksBaseUrl
	}
	if reportUrl == "" {
		log.Debugf("disappearing message alert not sent (%d alerts): no Slack webhook configured", total)
		return
	}
	log.Infof("sending aggregated disappearing message Slack alert: %d alerts", total)
	if err := slack.ReportByUrl(text, config.EnvConfig, reportUrl); err != nil {
		if errors.Is(err, xerror.SlackNotFoundChannel) {
			log.Debugf("disappearing message alert not sent (%d alerts): no Slack webhook configured", total)
			return
		}
		log.Warnf("failed to send the aggregated disappearing message Slack alert (%d alerts): %s", total, log.SafeErr(err))
	}
}
