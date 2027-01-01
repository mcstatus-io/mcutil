package rcon_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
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

// The server splits a response into packets of 4096 characters, without any way to tell which one is the last.
func TestExecuteSplitResponse(t *testing.T) {
	responses := map[string]string{
		"short":    "A short response",
		"empty":    "",
		"one":      strings.Repeat("A", 4096),
		"multiple": strings.Repeat("A", 4096) + strings.Repeat("\u00A7", 4096) + "The end",
		"exact":    strings.Repeat("A", 4096*3),
	}

	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		response := []rune(responses[command])

		for {
			length := min(len(response), 4096)

			conn.Write(encodePacket(requestID, 0, string(response[:length])))

			if response = response[length:]; len(response) < 1 {
				return
			}

			time.Sleep(time.Millisecond * 5)
		}
	})

	client := login(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)

	defer cancel()

	for _, command := range []string{"multiple", "short", "exact", "empty", "one", "short"} {
		response, err := client.Execute(ctx, command)

		if err != nil {
			t.Fatalf("%s: %v", command, err)
		}

		if expected := responses[command]; response != expected {
			t.Errorf("unexpected response to %s (expected=%d bytes, received=%d bytes)", command, len(expected), len(response))
		}
	}
}

// The response to a command that was given up on must not be returned for the next one.
func TestExecuteLateResponse(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		if command == "slow" {
			time.Sleep(time.Millisecond * 200)
		}

		conn.Write(encodePacket(requestID, 0, "Response to "+command))
	})

	client := login(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond*50)

	defer cancel()

	if _, err := client.Execute(ctx, "slow"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", context.DeadlineExceeded, err)
	}

	for _, command := range []string{"list", "seed"} {
		response, err := client.Execute(context.Background(), command)

		if err != nil {
			t.Fatal(err)
		}

		if expected := "Response to " + command; response != expected {
			t.Errorf("unexpected response (expected=%q, received=%q)", expected, response)
		}
	}
}

// The server closes the connection if it receives a command before it has responded to the previous one.
func TestRun(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		time.Sleep(time.Millisecond)

		conn.Write(encodePacket(requestID, 0, "Response to "+command))
	})

	client := login(t, port)

	for i := range 50 {
		if err := client.Run(fmt.Sprintf("command %d", i)); err != nil {
			t.Fatal(err)
		}
	}

	// The responses to commands that are run never get in the way of ones that are executed
	response, err := client.Execute(context.Background(), "list")

	if err != nil {
		t.Fatal(err)
	}

	if expected := "Response to list"; response != expected {
		t.Errorf("unexpected response (expected=%q, received=%q)", expected, response)
	}

	for i := range 50 {
		if expected, response := fmt.Sprintf("Response to command %d", i), <-client.Messages; response != expected {
			t.Errorf("unexpected response (expected=%q, received=%q)", expected, response)
		}
	}
}

func TestRunUnreadMessages(t *testing.T) {
	const count = 1100

	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		conn.Write(encodePacket(requestID, 0, command))
	})

	client := login(t, port)

	for i := range count {
		if err := client.Run(strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := client.Execute(context.Background(), "list"); err != nil {
		t.Fatal(err)
	}

	client.Close()

	var messages []string

	for message := range client.Messages {
		messages = append(messages, message)
	}

	if len(messages) < 1000 || messages[len(messages)-1] != strconv.Itoa(count-1) {
		t.Fatalf("expected the latest messages to be kept, received %d", len(messages))
	}
}

func TestExecuteConcurrently(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		time.Sleep(time.Millisecond)

		conn.Write(encodePacket(requestID, 0, "Response to "+command))
	})

	client := login(t, port)

	var wg sync.WaitGroup

	for i := range 20 {
		wg.Go(func() {
			command := fmt.Sprintf("command %d", i)

			response, err := client.Execute(context.Background(), command)

			if expected := "Response to " + command; err != nil || response != expected {
				t.Errorf("unexpected response (expected=%q, received=%q, err=%v)", expected, response, err)
			}
		})
	}

	wg.Wait()
}

// The server might never respond to a command, which must not prevent any others from being sent.
func TestExecuteWithoutResponse(t *testing.T) {
	port := serve(t, func(conn net.Conn, requestID int32, command string) {
		if command != "silent" {
			conn.Write(encodePacket(requestID, 0, "Response to "+command))
		}
	})

	client, err := rcon.Dial("127.0.0.1", port, options.RCON{Timeout: time.Millisecond * 100})

	if err != nil {
		t.Fatal(err)
	}

	defer client.Close()

	if err := client.Login(password); err != nil {
		t.Fatal(err)
	}

	if err := client.Run("silent"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second*5)

	defer cancel()

	if response, err := client.Execute(ctx, "list"); err != nil || response != "Response to list" {
		t.Fatalf("unexpected response (received=%q, err=%v)", response, err)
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
