package options

import (
	"net"
	"time"
)

// Vote is the options used by the vote.SendVote() function. Timeout uses its default value if it is not set.
type Vote struct {
	PublicKey   string
	ServiceName string
	Username    string
	Token       string
	UUID        string
	IPAddress   string
	Timestamp   time.Time
	Timeout     time.Duration
	// Dialer makes the connections to the server, such as to check the addresses that they are made to using its Control
	// function. Its timeout is not used.
	Dialer *net.Dialer
}
