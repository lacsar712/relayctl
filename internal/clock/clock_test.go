package clock_test

import (
	"testing"
	"time"

	"github.com/lacsar712/relayctl/internal/clock"
)

func TestProcessClock(t *testing.T) {
	c := clock.NewProcessClock(time.Unix(0, 0).UTC())
	c.Advance(time.Second)
	if c.Since(time.Unix(0, 0).UTC()) != time.Second {
		t.Fatal("advance failed")
	}
}
