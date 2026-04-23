package clock

import (
	"testing"
	"time"
)

func TestFakeClock_AdvanceMovesTime(t *testing.T) {
	start := time.Date(2026, time.April, 22, 8, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	clock := NewFakeClock(start)

	clock.Advance(time.Hour)

	got := clock.Now()
	want := start.UTC().Add(time.Hour)
	if !got.Equal(want) {
		t.Fatalf("Now() = %v, want %v", got, want)
	}
	if got.Location() != time.UTC {
		t.Fatalf("Location() = %v, want %v", got.Location(), time.UTC)
	}
}

func TestRealClock_ReturnsUTC(t *testing.T) {
	got := RealClock{}.Now()
	if got.Location() != time.UTC {
		t.Fatalf("Location() = %v, want %v", got.Location(), time.UTC)
	}
}
