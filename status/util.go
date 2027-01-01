package status

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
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

// parsePlayerCount returns the amount of players, or nil if the value is not a number. Some servers send the amount
// with a decimal point or as a string.
func parsePlayerCount(value json.RawMessage) *int64 {
	text := strings.Trim(string(value), `"`)

	if count, err := strconv.ParseInt(text, 10, 64); err == nil {
		return &count
	}

	if count, err := strconv.ParseFloat(text, 64); err == nil && math.Abs(count) < 1<<53 {
		return new(int64(count))
	}

	return nil
}

// parsePlayerID returns the UUID of a player, or an empty string if it is missing or malformed.
func parsePlayerID(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []any:
		{
			if len(v) != 4 {
				return ""
			}

			var a, b uint64

			for i, val := range v {
				parsed, ok := val.(float64)

				if !ok {
					return ""
				}

				if i < 2 {
					a |= uint64(parsed) << ((i % 2) * 8)
				} else {
					b |= uint64(parsed) << ((i % 2) * 8)
				}
			}

			return fmt.Sprintf("%016x%016x", a, b)
		}
	default:
		return ""
	}
}
