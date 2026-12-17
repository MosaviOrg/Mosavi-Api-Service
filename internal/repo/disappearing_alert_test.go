package repo

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAlertAggregator(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	var sent []string
	var scheduled []time.Duration
	var pendingFlush func()
	a := newAlertAggregator(time.Minute, func(text string, total int) { sent = append(sent, fmt.Sprintf("%d|%s", total, text)) })
	a.now = func() time.Time { return now }
	a.afterFunc = func(d time.Duration, f func()) { scheduled = append(scheduled, d); pendingFlush = f }

	alert := func(scenario, id string) DisappearingMessageSyncAlert {
		return DisappearingMessageSyncAlert{Scenario: scenario, EventID: id}
	}

	// first alert after a quiet period: flushed at once
	a.add([]DisappearingMessageSyncAlert{alert("invalid_tags", "e1")})
	if len(scheduled) != 1 || scheduled[0] != 0 {
		t.Fatalf("first flush delay %v", scheduled)
	}
	pendingFlush()
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "1|") {
		t.Fatalf("first message: %v", sent)
	}

	// a burst within the interval: one flush scheduled at the end of the interval, one message with counts
	now = now.Add(10 * time.Second)
	for i := 0; i < 60; i++ {
		a.add([]DisappearingMessageSyncAlert{alert("relay_query_error", fmt.Sprintf("r%d", i))})
	}
	a.add([]DisappearingMessageSyncAlert{alert("invalid_tags", "e2")})
	if len(scheduled) != 2 || scheduled[1] != 50*time.Second {
		t.Fatalf("burst scheduling: %v", scheduled)
	}
	now = now.Add(50 * time.Second)
	pendingFlush()
	if len(sent) != 2 {
		t.Fatalf("burst produced %d messages", len(sent))
	}
	msg := sent[1]
	for _, want := range []string{"61|", "61 alerts", "*invalid_tags* (1 items): e2", "*relay_query_error* (60 items)", "(and 10 more)"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message misses %q: %s", want, msg)
		}
	}
	if strings.Contains(msg, "r55") {
		t.Errorf("ids beyond the cap listed: %s", msg)
	}

	// nothing pending: nothing sent
	pendingFlush()
	if len(sent) != 2 {
		t.Errorf("empty flush sent a message")
	}
}
