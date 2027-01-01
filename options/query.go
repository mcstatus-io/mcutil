package options

import "time"

// Query is the options used by all query functions. Timeout and ReceiveLimitBytes use their default value if they are
// not set.
type Query struct {
	Timeout           time.Duration
	SessionID         int32
	ReceiveLimitBytes int64
	EnableSRV         bool
	Debug             bool
}
