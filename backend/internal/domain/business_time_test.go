package domain

import (
	"testing"
	"time"
)

func TestBusinessDayUsesTashkentDate(t *testing.T) {
	got := BusinessDay(time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC))
	if got.Format(time.RFC3339) != "2026-12-25T00:00:00+05:00" {
		t.Fatalf("unexpected day %s", got.Format(time.RFC3339))
	}
}
