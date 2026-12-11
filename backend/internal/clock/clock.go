// Package clock makes time an injected dependency so tests never sleep.
package clock

import "time"

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// System is the real clock.
type System struct{}

// Now returns the current time.
func (System) Now() time.Time { return time.Now() }

// Fixed is a clock frozen at one instant, for tests.
type Fixed struct{ T time.Time }

// Now returns the frozen instant.
func (f Fixed) Now() time.Time { return f.T }
