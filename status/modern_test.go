package status_test

import (
	"context"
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
		conn.Read(make([]byte, 1))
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
