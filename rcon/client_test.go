package rcon_test

import (
	"context"
	"errors"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/rcon"
)

func TestLogin(t *testing.T) {
	port := serve(t, nil)

	client, err := rcon.Dial("127.0.0.1", port)

	if err != nil {
		t.Fatal(err)
	}

	defer client.Close()

	if err := client.Login("incorrect"); !errors.Is(err, rcon.ErrInvalidPassword) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", rcon.ErrInvalidPassword, err)
	}

	if err := client.Login(password); err != nil {
		t.Fatal(err)
	}

	if err := client.Login(password); !errors.Is(err, rcon.ErrAlreadyLoggedIn) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", rcon.ErrAlreadyLoggedIn, err)
	}
}

func TestLoginTimeout(t *testing.T) {
	// Connections are accepted by the operating system, but nothing ever responds to them
	ln, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	defer ln.Close()

	client, err := rcon.Dial("127.0.0.1", uint16(ln.Addr().(*net.TCPAddr).Port), options.RCON{Timeout: time.Millisecond * 100})

	if err != nil {
		t.Fatal(err)
	}

	defer client.Close()

	result := make(chan error, 1)

	go func() {
		result <- client.Login(password)
	}()

	select {
	case err := <-result:
		if err == nil {
			t.Fatal("expected an error")
		}
	case <-time.After(time.Second * 5):
		t.Fatal("the login did not time out")
	}
}

func TestExecuteConnectionClosed(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		conn.Close()
	})

	client := login(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)

	defer cancel()

	if _, err := client.Execute(ctx, "stop"); !errors.Is(err, rcon.ErrConnectionClosed) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", rcon.ErrConnectionClosed, err)
	}

	if _, err := client.Execute(ctx, "list"); !errors.Is(err, rcon.ErrNotConnected) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", rcon.ErrNotConnected, err)
	}
}

func TestExecuteContextCancelled(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {})

	client := login(t, port)

	ctx, cancel := context.WithCancel(context.Background())

	time.AfterFunc(time.Millisecond*50, cancel)

	if _, err := client.Execute(ctx, "list"); !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", context.Canceled, err)
	}
}

// The connection can be closed at any point while another goroutine is waiting for messages, or without anything
// ever reading them.
func TestClose(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		conn.Write(encodePacket(requestID, 0, "Response to "+command))
	})

	goroutines := runtime.NumGoroutine()

	for i := range 200 {
		client := login(t, port)
		done := make(chan struct{})

		go func() {
			defer close(done)

			if i%2 == 0 {
				return
			}

			for range client.Messages {
			}
		}()

		if err := client.Run("list"); err != nil {
			t.Fatal(err)
		}

		// Vary how far the response has gotten
		time.Sleep(time.Microsecond * time.Duration(i))

		if err := client.Close(); err != nil {
			t.Fatal(err)
		}

		select {
		case <-done:
		case <-time.After(time.Second * 5):
			t.Fatal("the messages channel was not closed")
		}

		if err := client.Close(); err != nil {
			t.Fatalf("expected closing twice to do nothing, received %v", err)
		}
	}

	// The goroutines end shortly after their connection
	for range 100 {
		if runtime.NumGoroutine() <= goroutines+10 {
			return
		}

		time.Sleep(time.Millisecond * 20)
	}

	t.Fatalf("expected the goroutines of closed clients to end (before=%d, after=%d)", goroutines, runtime.NumGoroutine())
}

func TestCloseWithoutLogin(t *testing.T) {
	client, err := rcon.Dial("127.0.0.1", serve(t, nil))

	if err != nil {
		t.Fatal(err)
	}

	if err := client.Close(); err != nil {
		t.Fatal(err)
	}

	if _, ok := <-client.Messages; ok {
		t.Fatal("expected the messages channel to be closed")
	}

	if err := client.Login(password); !errors.Is(err, rcon.ErrNotConnected) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", rcon.ErrNotConnected, err)
	}
}

func TestExecute(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		packet := encodePacket(requestID, 0, "Response to "+command+": "+strings.Repeat("A", 3000))

		// A packet of this size can arrive in multiple pieces
		for _, part := range [][]byte{packet[:2], packet[2:1000], packet[1000:]} {
			conn.Write(part)
			time.Sleep(time.Millisecond * 10)
		}
	})

	client := login(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)

	defer cancel()

	for _, command := range []string{"list", "seed"} {
		response, err := client.Execute(ctx, command)

		if err != nil {
			t.Fatal(err)
		}

		if expected := "Response to " + command + ": " + strings.Repeat("A", 3000); response != expected {
			t.Errorf("unexpected response to %s (expected=%d bytes, received=%d bytes, null bytes=%d)", command, len(expected), len(response), strings.Count(response, "\x00"))
		}
	}
}
