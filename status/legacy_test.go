package status_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/status"
)

func TestLegacyProtocolVersion(t *testing.T) {
	short := "FE01"
	full := "FE01" + "FA" + "000B" + "004D0043007C00500069006E00670048006F00730074" + "0019" + "4E" + "0009" + "003100320037002E0030002E0030002E0031"

	tests := map[int]string{
		0:   short,
		-1:  short,
		47:  short,
		72:  short,
		78:  full,
		769: short,
	}

	for protocolVersion, expected := range tests {
		ln, err := net.Listen("tcp", "127.0.0.1:0")

		if err != nil {
			t.Fatal(err)
		}

		port := uint16(ln.Addr().(*net.TCPAddr).Port)
		request := make(chan string, 1)

		go func() {
			defer ln.Close()

			conn, err := ln.Accept()

			if err != nil {
				return
			}

			defer conn.Close()

			data := make([]byte, 256)

			n, _ := conn.Read(data)

			request <- fmt.Sprintf("%X", data[:n])

			conn.Write(legacyPacket("\u00A71\x0078\x001.6.4\x00A server\x003\x0020"))
			io.Copy(io.Discard, conn)
		}()

		if _, err := status.Legacy(context.Background(), "127.0.0.1", port, options.StatusLegacy{ProtocolVersion: protocolVersion}); err != nil {
			t.Fatal(err)
		}

		if expected != short {
			expected += fmt.Sprintf("%08X", port)
		}

		if value := <-request; value != expected {
			t.Errorf("unexpected request with protocol version %d (expected=%s, received=%s)", protocolVersion, expected, value)
		}
	}
}

func TestLegacyContextCancelled(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	defer ln.Close()

	closed := make(chan struct{})

	go func() {
		conn, err := ln.Accept()

		if err != nil {
			return
		}

		defer conn.Close()

		// Never answer, and read until the client hangs up
		io.Copy(io.Discard, conn)
		close(closed)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond*100)

	defer cancel()

	if _, err := status.Legacy(ctx, "127.0.0.1", uint16(ln.Addr().(*net.TCPAddr).Port), options.StatusLegacy{Timeout: time.Second * 30}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", context.DeadlineExceeded, err)
	}

	select {
	case <-closed:
	case <-time.After(time.Second * 2):
		t.Fatal("the connection is still open after the context was done")
	}
}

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
