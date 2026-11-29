package tgerr

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestAsTakeoutInitDelay(t *testing.T) {
	if d, ok := AsTakeoutInitDelay(New(400, "TAKEOUT_INIT_DELAY_3600")); !ok || d != time.Hour {
		t.Fatalf("AsTakeoutInitDelay(TAKEOUT_INIT_DELAY_3600) = %v, %v, want 1h, true", d, ok)
	}
	if d, ok := AsTakeoutInitDelay(fmt.Errorf("init: %w", New(400, "TAKEOUT_INIT_DELAY_90"))); !ok || d != 90*time.Second {
		t.Fatalf("AsTakeoutInitDelay(wrapped TAKEOUT_INIT_DELAY_90) = %v, %v, want 90s, true", d, ok)
	}
	for _, err := range []error{
		nil,
		errors.New("TAKEOUT_INIT_DELAY_5"),
		New(420, "FLOOD_WAIT_5"),
		New(400, "TAKEOUT_INVALID"),
		New(400, "TAKEOUT_INIT_DELAY"),
	} {
		if d, ok := AsTakeoutInitDelay(err); ok {
			t.Errorf("AsTakeoutInitDelay(%v) = %v, true, want false", err, d)
		}
	}
}
