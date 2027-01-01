package status_test

import (
	"context"
	"errors"
	"io"
	"net"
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
