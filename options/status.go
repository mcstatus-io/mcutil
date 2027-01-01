package options

import (
	"net"
	"time"
)

// StatusModern is the options used by the status.Modern() function. Timeout and ReceiveLimitBytes use their default
// value if they are not set.
type StatusModern struct {
	EnableSRV         bool
	Timeout           time.Duration
	ProtocolVersion   int
	ReceiveLimitBytes int64
	Ping              bool
	Debug             bool
	// Dialer makes the connections to the server, such as to check the addresses that they are made to using its Control
	// function. Its timeout is not used.
	Dialer *net.Dialer
}

// StatusLegacy is the options used by the status.Legacy() function. Timeout and ReceiveLimitBytes use their default
// value if they are not set. ProtocolVersion is only sent if it belongs to Minecraft 1.6 (73 to 78), as servers on these
// versions take over a second to respond without it.
type StatusLegacy struct {
	EnableSRV         bool
	Timeout           time.Duration
	ProtocolVersion   int
	ReceiveLimitBytes int64
	// Dialer makes the connections to the server, such as to check the addresses that they are made to using its Control
	// function. Its timeout is not used.
	Dialer *net.Dialer
}

// StatusBedrock is the options used by the status.Bedrock() function. Timeout and ReceiveLimitBytes use their default
// value if they are not set.
type StatusBedrock struct {
	Timeout           time.Duration
	ClientGUID        int64
	ReceiveLimitBytes int64
	// Dialer makes the connections to the server, such as to check the addresses that they are made to using its Control
	// function. Its timeout is not used.
	Dialer *net.Dialer
}

// StatusNetherNet is the options used by the status.NetherNet() function. Timeout and ReceiveLimitBytes use their
// default value if they are not set.
type StatusNetherNet struct {
	Timeout           time.Duration
	ReceiveLimitBytes int64
	// Dialer makes the connections to the server, such as to check the addresses that they are made to using its Control
	// function. Its timeout is not used.
	Dialer *net.Dialer
}
