package clock

import "time"

type Clock interface {
	Now() time.Time
}

type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now().UTC()
}

type FakeClock struct {
	t time.Time
}

func NewFakeClock(t time.Time) *FakeClock {
	return &FakeClock{t: t.UTC()}
}

func (f *FakeClock) Now() time.Time {
	return f.t
}

func (f *FakeClock) Advance(d time.Duration) {
	f.t = f.t.Add(d)
}
