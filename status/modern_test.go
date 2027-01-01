package status_test

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/status"
	"github.com/mcstatus-io/mcutil/v4/util"
)

func TestModern(t *testing.T) {
	resp, err := status.Modern(context.Background(), "demo.mcstatus.io", util.DefaultJavaPort)

	if err != nil {
		t.Fatal(err)
	}

	t.Logf("%+v\n", resp)
}

func TestModernNegativeStringLength(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	defer ln.Close()

	go func() {
		conn, err := ln.Accept()

		if err != nil {
			return
		}

		defer conn.Close()

		// Status response packet whose JSON string length is varint -1
		conn.Write([]byte{0x06, 0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0x0F})

		// Hold the connection open until the client hangs up
		io.Copy(io.Discard, conn)
	}()

	_, err = status.Modern(context.Background(), "127.0.0.1", uint16(ln.Addr().(*net.TCPAddr).Port), options.StatusModern{
		Timeout:           time.Second * 2,
		ProtocolVersion:   -1,
		ReceiveLimitBytes: 1 << 20,
	})

	if err == nil {
		t.Fatal("expected an error for a negative string length")
	}
}

func TestModernIPv6(t *testing.T) {
	ln, err := net.Listen("tcp", "[::1]:0")

	if err != nil {
		t.Skipf("IPv6 loopback is not available: %v", err)
	}

	defer ln.Close()

	go func() {
		conn, err := ln.Accept()

		if err != nil {
			return
		}

		defer conn.Close()

		conn.Write(statusPacket(`{"version":{"name":"1.21.4","protocol":769},"players":{"max":20,"online":3},"description":"An IPv6 server"}`))

		// Hold the connection open until the client hangs up
		io.Copy(io.Discard, conn)
	}()

	resp, err := status.Modern(context.Background(), "::1", uint16(ln.Addr().(*net.TCPAddr).Port), options.StatusModern{
		Timeout:           time.Second * 2,
		ProtocolVersion:   -1,
		ReceiveLimitBytes: 1 << 20,
	})

	if err != nil {
		t.Fatal(err)
	}

	if resp.Players.Online == nil || *resp.Players.Online != 3 {
		t.Fatalf("expected 3 players online, got %+v", resp.Players)
	}
}

func TestModernDescription(t *testing.T) {
	tests := []struct {
		name   string
		status string
		motd   string
	}{
		{"missing", `{"version":{"name":"1.21.4","protocol":769},"players":{"max":20,"online":3}}`, ""},
		{"null", `{"version":{"name":"1.21.4","protocol":769},"description":null}`, ""},
		{"list", `{"version":{"name":"1.21.4","protocol":769},"description":[{"text":"A ","color":"red"},"server"]}`, "A server"},
	}

	for _, test := range tests {
		resp, err := status.Modern(context.Background(), "127.0.0.1", serveJava(t, test.status, true))

		if err != nil {
			t.Errorf("%s: %v", test.name, err)
		} else if resp.MOTD.Clean != test.motd {
			t.Errorf("%s: unexpected MOTD (expected=%q, received=%q)", test.name, test.motd, resp.MOTD.Clean)
		}
	}
}

// The server is still online if a part of its status is malformed, and the rest of it still has to be returned.
func TestModernMalformedFields(t *testing.T) {
	tests := []struct {
		name   string
		fields string
		max    any
		online any
		sample []string
	}{
		{"player without an ID", `"players":{"max":20,"online":3,"sample":[{"name":"PassTheMayo"}]}`, 20, 3, []string{"PassTheMayo"}},
		{"player with an invalid name", `"players":{"max":20,"online":3,"sample":[{"id":"a","name":5},{"id":"b","name":"PassTheMayo"}]}`, 20, 3, []string{"", "PassTheMayo"}},
		{"invalid sample", `"players":{"max":20,"online":3,"sample":"none"}`, 20, 3, nil},
		{"counts with a decimal point", `"players":{"max":20.0,"online":3.0}`, 20, 3, nil},
		{"counts as a string", `"players":{"max":"20","online":"many"}`, 20, nil, nil},
		{"large counts", `"players":{"max":9223372036854775807,"online":1e300}`, math.MaxInt64, nil, nil},
		{"null counts", `"players":{"max":null,"online":3}`, nil, 3, nil},
		{"invalid players", `"players":5`, nil, nil, nil},
		{"invalid favicon", `"players":{"max":20,"online":3},"favicon":5`, 20, 3, nil},
		{"invalid mods", `"players":{"max":20,"online":3},"modinfo":{"type":"FML","modList":"none"},"forgeData":5`, 20, 3, nil},
	}

	count := func(value *int64) any {
		if value == nil {
			return nil
		}

		return int(*value)
	}

	for _, test := range tests {
		port := serveJava(t, `{"version":{"name":"1.21.4","protocol":769},`+test.fields+`,"description":"A server"}`, true)

		resp, err := status.Modern(context.Background(), "127.0.0.1", port)

		if err != nil {
			t.Errorf("%s: %v", test.name, err)

			continue
		}

		if resp.MOTD.Clean != "A server" || resp.Version.Protocol != 769 {
			t.Errorf("%s: unexpected status: %+v", test.name, resp)
		}

		if max, online := count(resp.Players.Max), count(resp.Players.Online); max != test.max || online != test.online {
			t.Errorf("%s: unexpected players (expected=%v/%v, received=%v/%v)", test.name, test.online, test.max, online, max)
		}

		var sample []string

		for _, player := range resp.Players.Sample {
			sample = append(sample, player.Name.Clean)
		}

		if !slices.Equal(sample, test.sample) {
			t.Errorf("%s: unexpected sample (expected=%q, received=%q)", test.name, test.sample, sample)
		}
	}
}

func TestModernPlayerID(t *testing.T) {
	tests := map[string]string{
		`"85e5f06e-ff89-4c11-8050-329e8fdc29de"`:         "85e5f06e-ff89-4c11-8050-329e8fdc29de",
		`[-2048528274,-7779311,-2142227810,-1881396770]`: "85e5f06e-ff89-4c11-8050-329e8fdc29de",
		`[0,1,2,3]`:            "00000000-0000-0001-0000-000200000003",
		`[1,2,3]`:              "",
		`[1,2,3,"4"]`:          "",
		`[1,2,3,4.5]`:          "",
		`[1,2,3,2147483648]`:   "",
		`{"most":1,"least":2}`: "",
		`null`:                 "",
	}

	for id, expected := range tests {
		port := serveJava(t, `{"version":{"name":"1.21.4","protocol":769},"players":{"max":20,"online":1,"sample":[{"id":`+id+`,"name":"PassTheMayo"}]}}`, true)

		resp, err := status.Modern(context.Background(), "127.0.0.1", port)

		if err != nil {
			t.Errorf("%s: %v", id, err)
		} else if received := resp.Players.Sample[0].ID; received != expected {
			t.Errorf("%s: unexpected ID (expected=%q, received=%q)", id, expected, received)
		}
	}
}

func TestModernInvalidStatus(t *testing.T) {
	for _, value := range []string{"null", "[]", "\"status\"", "5", "{", `{"version":}`} {
		if _, err := status.Modern(context.Background(), "127.0.0.1", serveJava(t, value, true)); err == nil {
			t.Errorf("expected an error for the status %q", value)
		}
	}
}

func TestModernUnansweredPing(t *testing.T) {
	const value = `{"version":{"name":"1.21.4","protocol":769},"description":"A server"}`

	ports := map[string]uint16{
		"closes the connection": serveJava(t, value, false),
		"does not respond":      serveTCP(t, statusPacket(value)),
	}

	for name, port := range ports {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)

		resp, err := status.Modern(ctx, "127.0.0.1", port, options.StatusModern{
			Timeout: time.Second,
			Ping:    true,
		})

		if err != nil {
			t.Errorf("server %s: %v", name, err)
		} else if resp.MOTD.Clean != "A server" || resp.Latency <= 0 || resp.Latency > time.Millisecond*250 {
			t.Errorf("server %s: unexpected status: %+v", name, resp)
		}

		cancel()
	}
}

func TestModernSlowReverseDNS(t *testing.T) {
	// An address that is not in the hosts file, so its hostname has to come from the DNS server
	ln, err := net.Listen("tcp", "127.0.0.2:0")

	if err != nil {
		t.Skipf("127.0.0.2 is not available: %v", err)
	}

	defer ln.Close()

	// A DNS server that never answers
	dns, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	defer dns.Close()

	defaultResolver := net.DefaultResolver

	defer func() { net.DefaultResolver = defaultResolver }()

	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "udp", dns.LocalAddr().String())
		},
	}

	go func() {
		conn, err := ln.Accept()

		if err != nil {
			return
		}

		defer conn.Close()

		conn.Write(statusPacket(`{"version":{"name":"1.21.4","protocol":769},"description":"A server"}`))

		// Hold the connection open until the client hangs up
		io.Copy(io.Discard, conn)
	}()

	start := time.Now()

	_, err = status.Modern(context.Background(), "127.0.0.2", uint16(ln.Addr().(*net.TCPAddr).Port), options.StatusModern{
		Timeout:           time.Second,
		ProtocolVersion:   -1,
		ReceiveLimitBytes: 1 << 20,
	})

	if err != nil {
		t.Fatal(err)
	}

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("expected the lookup to take a part of the timeout, but the status took %s", elapsed)
	}
}

func TestModernContextCancelled(t *testing.T) {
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

	_, err = status.Modern(ctx, "127.0.0.1", uint16(ln.Addr().(*net.TCPAddr).Port), options.StatusModern{
		Timeout:           time.Second * 30,
		ProtocolVersion:   -1,
		ReceiveLimitBytes: 1 << 20,
	})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the error of the context, got %v", err)
	}

	select {
	case <-closed:
	case <-time.After(time.Second * 5):
		t.Fatal("the connection is still open after the context was done")
	}
}
