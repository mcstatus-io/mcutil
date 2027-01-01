package status

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/mcstatus-io/mcutil/v4/proto"
)

// lookupHandshakeHostname returns the hostname to send in the handshake packet. If the hostname is an IPv4 or IPv6
// address, a reverse DNS lookup shall be attempted. The lookup is given up on after the timeout, as the server can
// still be reached without it.
func lookupHandshakeHostname(ctx context.Context, hostname string, timeout time.Duration) string {
	if net.ParseIP(hostname) == nil {
		return hostname
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)

	defer cancel()

	results, err := net.DefaultResolver.LookupAddr(ctx, hostname)

	if err != nil || len(results) < 1 {
		return hostname
	}

	return results[0]
}

func writePacket(w io.Writer, data *bytes.Buffer) error {
	if err := proto.WriteVarInt(int32(data.Len()), w); err != nil {
		return err
	}

	_, err := io.Copy(w, data)

	return err
}

// recoverToError converts a panic in a status goroutine into an error sent on the channel. A panic in a
// goroutine cannot be recovered by the caller, so without this a malformed response would crash the process.
func recoverToError(e chan<- error) {
	if r := recover(); r != nil {
		e <- fmt.Errorf("status: recovered from panic: %v", r)
	}
}

func parsePlayerID(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case []any:
		{
			if len(v) != 4 {
				return "", false
			}

			var a, b uint64

			for i, val := range v {
				parsed, ok := val.(float64)

				if !ok {
					return "", false
				}

				if i < 2 {
					a |= uint64(parsed) << ((i % 2) * 8)
				} else {
					b |= uint64(parsed) << ((i % 2) * 8)
				}
			}

			return fmt.Sprintf("%016x%016x", a, b), true
		}
	default:
		return "", false
	}
}
