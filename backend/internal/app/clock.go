package app

import "time"

// Clock is injected so tests control time rather than sleeping.
type Clock interface {
	Now() time.Time
}
