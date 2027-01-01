package options

import "time"

// RCON is the options used when connecting using the RCON connection methods. Timeout uses its default value if it is
// not set.
type RCON struct {
	Timeout time.Duration
}
