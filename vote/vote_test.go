package vote_test

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/vote"
)

func TestVote(t *testing.T) {
	err := vote.SendVote(context.Background(), "demo.mcstatus.io", 8192, options.Vote{
		ServiceName: "mcutil",
		Username:    "PassTheMayo",
		Token:       "abc123",
		UUID:        "85e5f06e-ff89-4c11-8050-329e8fdc29de",
		IPAddress:   "127.0.0.1",
		Timestamp:   time.Now(),
		Timeout:     time.Second * 5,
	})

	if err != nil {
		t.Fatal(err)
	}
}

// serve starts a server that handles a single connection, and returns its port.
func serve(t *testing.T, handle func(conn net.Conn)) uint16 {
	ln, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { ln.Close() })

	go func() {
		conn, err := ln.Accept()

		if err != nil {
			return
		}

		defer conn.Close()

		handle(conn)
	}()

	return uint16(ln.Addr().(*net.TCPAddr).Port)
}

func TestVoteReceiveLimit(t *testing.T) {
	const totalBytes = 1 << 26 // 64 Megabytes

	sent := make(chan int, 1)

	port := serve(t, func(conn net.Conn) {
		count := 0

		// A handshake that never ends
		for count < totalBytes {
			n, err := conn.Write(bytes.Repeat([]byte{'A'}, 1<<16))
			count += n

			if err != nil {
				break
			}
		}

		sent <- count
	})

	err := vote.SendVote(context.Background(), "127.0.0.1", port, options.Vote{
		Token:     "abc123",
		Timestamp: time.Now(),
		Timeout:   time.Second * 5,
	})

	if err == nil {
		t.Fatal("expected an error for a handshake without an end")
	}

	if count := <-sent; count >= totalBytes {
		t.Fatalf("expected the client to stop reading, but it read all %d bytes", count)
	}
}
