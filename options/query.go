package options

import (
	"net"
	"time"
)

// Query is the options used by all query functions. Timeout and ReceiveLimitBytes use their default value if they are
// not set.
type Query struct {
	Timeout           time.Duration
	SessionID         int32
	ReceiveLimitBytes int64
	EnableSRV         bool
	Debug             bool
	// Dialer makes the connections to the server, such as to check the addresses that they are made to using its Control
	// function. Its timeout is not used.
	Dialer *net.Dialer
}
