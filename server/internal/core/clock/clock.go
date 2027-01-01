// Package clock provides an injectable time source for services and stores.
package clock

import "time"

// Clock returns the current UTC time.
type Clock interface {
	Now() time.Time
}

// System is the production clock.
type System struct{}

// Now returns the current UTC time.
func (System) Now() time.Time { return time.Now().UTC() }

// Func adapts a function to Clock (useful in tests).
type Func func() time.Time

// Now returns the function result in UTC.
func (f Func) Now() time.Time { return f().UTC() }
