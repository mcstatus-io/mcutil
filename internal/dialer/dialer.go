// Package dialer contains how the connections to servers are made.
package dialer

import (
	"net"
	"time"
)

// New returns a dialer that uses the timeout, and everything else of the custom dialer if there is one.
func New(custom *net.Dialer, timeout time.Duration) *net.Dialer {
	result := &net.Dialer{}

	if custom != nil {
		*result = *custom
	}

	result.Timeout = timeout

	return result
}
