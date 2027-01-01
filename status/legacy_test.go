package status_test

import (
	"context"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/status"
)

func TestLegacyLatency(t *testing.T) {
	for _, response := range []string{"A server\u00A73\u00A720", "\u00A71\x0061\x001.5.2\x00A server\x003\x0020"} {
		resp, err := status.Legacy(context.Background(), "127.0.0.1", serveTCP(t, legacyPacket(response)))

		if err != nil {
			t.Fatal(err)
		}

		if resp.Latency <= 0 {
			t.Errorf("%q: expected a latency, received %s", response, resp.Latency)
		}
	}
}

// Servers before 1.4 separate the values by a section sign, which is also what formatting codes start with.
func TestLegacyFormattedMOTD(t *testing.T) {
	tests := map[string]string{
		"A server\u00A73\u00A720":                           "A server",
		"\u00A7aA \u00A7lserver\u00A7r\u00A73\u00A720":      "\u00A7aA \u00A7a\u00A7lserver",
		"\u00A73\u00A720":                                   "",
		"\u00A76Players:\u00A7f 5\u00A73\u00A720":           "\u00A76Players:\u00A7f 5",
		"\u00A71\x0061\x001.5.2\x00\u00A7aA\x003\x0020":     "\u00A7aA",
		"\u00A71\x0078\x001.6.4\x00A server\x003\x0020\x00": "A server",
	}

	for response, motd := range tests {
		resp, err := status.Legacy(context.Background(), "127.0.0.1", serveTCP(t, legacyPacket(response)))

		if err != nil {
			t.Errorf("%q: %v", response, err)

			continue
		}

		if resp.MOTD.Raw != motd || resp.Players.Online != 3 || resp.Players.Max != 20 {
			t.Errorf("%q: unexpected status (MOTD=%q, players=%d/%d)", response, resp.MOTD.Raw, resp.Players.Online, resp.Players.Max)
		}
	}
}
