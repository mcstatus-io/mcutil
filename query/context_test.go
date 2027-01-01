package query_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/query"
)

func TestContextCancelled(t *testing.T) {
	// A server that never responds
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close()

	port := uint16(conn.LocalAddr().(*net.UDPAddr).Port)

	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond*50)

	defer cancel()

	if _, err := query.Full(ctx, "127.0.0.1", port); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("unexpected error (expected=%v, received=%v)", context.DeadlineExceeded, err)
	}

	if _, err := query.Basic(ctx, "127.0.0.1", port); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("unexpected error (expected=%v, received=%v)", context.DeadlineExceeded, err)
	}
}
