package middlewares

import (
	"testing"
	"time"
)

func TestAccessLogAtInfo(t *testing.T) {
	cases := []struct {
		status  int
		elapsed time.Duration
		want    bool
	}{
		{200, 10 * time.Millisecond, false},
		{404, 10 * time.Millisecond, false},
		{200, 2 * time.Second, true},
		{500, time.Millisecond, true},
		{503, time.Millisecond, true},
	}
	for _, c := range cases {
		if got := accessLogAtInfo(c.status, c.elapsed); got != c.want {
			t.Errorf("accessLogAtInfo(%d, %s) = %v", c.status, c.elapsed, got)
		}
	}
}
