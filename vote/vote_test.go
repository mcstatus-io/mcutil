package vote_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"syscall"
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

// serveVotifier2 starts a Votifier 2 server that accepts any vote, and returns its port and the payload of the vote. It
// waits for the delay before it sends the handshake.
func serveVotifier2(t *testing.T, delay time.Duration) (uint16, <-chan map[string]any) {
	votes := make(chan map[string]any, 1)

	port := serve(t, func(conn net.Conn) {
		time.Sleep(delay)

		conn.Write([]byte("VOTIFIER 2 challenge\n"))

		header := make([]byte, 4)

		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}

		data := make([]byte, binary.BigEndian.Uint16(header[2:]))

		if _, err := io.ReadFull(conn, data); err != nil {
			return
		}

		var (
			message struct {
				Payload string `json:"payload"`
			}
			payload map[string]any
		)

		json.Unmarshal(data, &message)
		json.Unmarshal([]byte(message.Payload), &payload)

		votes <- payload

		conn.Write([]byte("{\"status\":\"ok\"}\r\n"))
	})

	return port, votes
}

func TestVoteAddress(t *testing.T) {
	tests := []struct {
		ipAddress string
		expected  string
	}{
		{"203.0.113.7", "203.0.113.7"},
		{"", "127.0.0.1"},
	}

	for _, test := range tests {
		port, votes := serveVotifier2(t, 0)

		err := vote.SendVote(context.Background(), "127.0.0.1", port, options.Vote{
			ServiceName: "mcutil",
			Username:    "PassTheMayo",
			Token:       "abc123",
			IPAddress:   test.ipAddress,
			Timestamp:   time.Now(),
			Timeout:     time.Second * 5,
		})

		if err != nil {
			t.Fatal(err)
		}

		if payload := <-votes; payload["address"] != test.expected {
			t.Errorf("unexpected address (expected=%s, received=%v)", test.expected, payload["address"])
		}
	}
}

func TestVoteWithoutTimeout(t *testing.T) {
	port, _ := serveVotifier2(t, 0)

	err := vote.SendVote(context.Background(), "127.0.0.1", port, options.Vote{
		ServiceName: "mcutil",
		Username:    "PassTheMayo",
		Token:       "abc123",
		Timestamp:   time.Now(),
	})

	if err != nil {
		t.Fatal(err)
	}
}

func TestVoteMissingOptions(t *testing.T) {
	tests := []struct {
		handshake string
		opts      options.Vote
		expected  error
	}{
		{"VOTIFIER 2 challenge\n", options.Vote{}, vote.ErrTokenRequired},
		{"VOTIFIER 1.9\n", options.Vote{Token: "abc123"}, vote.ErrPublicKeyRequired},
		{"VOTIFIER 1.9\n", options.Vote{PublicKey: "invalid"}, vote.ErrInvalidPublicKey},
	}

	for _, test := range tests {
		port := serve(t, func(conn net.Conn) {
			conn.Write([]byte(test.handshake))
			io.Copy(io.Discard, conn)
		})

		if err := vote.SendVote(context.Background(), "127.0.0.1", port, test.opts); !errors.Is(err, test.expected) {
			t.Errorf("unexpected error (expected=%v, received=%v)", test.expected, err)
		}
	}
}

func TestVoteDialer(t *testing.T) {
	errBlocked := errors.New("blocked address")

	err := vote.SendVote(context.Background(), "127.0.0.1", 1234, options.Vote{
		Token: "abc123",
		Dialer: &net.Dialer{
			Control: func(network, address string, _ syscall.RawConn) error {
				return errBlocked
			},
		},
	})

	if !errors.Is(err, errBlocked) {
		t.Errorf("unexpected error (expected=%v, received=%v)", errBlocked, err)
	}
}

// A vote that is sent after it has failed would be counted twice if it is attempted again.
func TestVoteContextDone(t *testing.T) {
	port, votes := serveVotifier2(t, time.Millisecond*200)

	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond*50)

	defer cancel()

	start := time.Now()

	err := vote.SendVote(ctx, "127.0.0.1", port, options.Vote{
		ServiceName: "mcutil",
		Username:    "PassTheMayo",
		Token:       "abc123",
		Timestamp:   time.Now(),
		Timeout:     time.Second * 5,
	})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("unexpected error (expected=%v, received=%v)", context.DeadlineExceeded, err)
	}

	if elapsed := time.Since(start); elapsed > time.Millisecond*150 {
		t.Errorf("expected it to stop right away, but it took %s", elapsed)
	}

	select {
	case <-votes:
		t.Error("the vote was sent after the context was done")
	case <-time.After(time.Millisecond * 400):
	}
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
