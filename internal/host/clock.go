package host

import "time"

// RealClock implements Clock with the system clock.
type RealClock struct{}

var _ Clock = RealClock{}

// Now returns the current time.
func (RealClock) Now() time.Time {
	return time.Now()
}

// Sleep pauses the calling goroutine for d.
func (RealClock) Sleep(d time.Duration) {
	time.Sleep(d)
}
