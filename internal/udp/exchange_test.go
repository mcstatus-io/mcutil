package udp

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// listen starts a server that responds to the packets after it has ignored some of them, and returns its address and
// how many packets it has received.
func listen(t *testing.T, ignoredPackets int32) (string, *atomic.Int32) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { conn.Close() })

	received := &atomic.Int32{}

	go func() {
		for {
			_, address, err := conn.ReadFrom(make([]byte, 64))

			if err != nil {
				return
			}

			if received.Add(1) > ignoredPackets {
				conn.WriteTo([]byte(conn.LocalAddr().String()), address)
			}
		}
	}()

	return conn.LocalAddr().String(), received
}

// request sends a packet and returns the response, which is the address of the server.
func request(conn net.Conn) (string, error) {
	if _, err := conn.Write([]byte("request")); err != nil {
		return "", err
	}

	data := make([]byte, 64)

	n, err := conn.Read(data)

	return string(data[:n]), err
}

const never = 1 << 30

func TestExchangeAddresses(t *testing.T) {
	working, _ := listen(t, 0)
	silent, _ := listen(t, never)

	// Nothing listens on this address anymore
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	closed := conn.LocalAddr().String()

	conn.Close()

	tests := []struct {
		name      string
		addresses []string
		maximum   time.Duration
	}{
		{"first address", []string{working, silent}, time.Millisecond * 200},
		{"silent address", []string{silent, working}, time.Millisecond * 700},
		{"closed addresses", []string{closed, closed, closed, closed, closed, working}, time.Millisecond * 200},
	}

	for _, test := range tests {
		start := time.Now()

		value, err := exchangeAny(context.Background(), &net.Dialer{}, test.addresses, time.Second*2, request)

		if err != nil {
			t.Errorf("%s: %v", test.name, err)

			continue
		}

		if value != working {
			t.Errorf("%s: unexpected response: %q", test.name, value)
		}

		if elapsed := time.Since(start); elapsed > test.maximum {
			t.Errorf("%s: took %s", test.name, elapsed)
		}
	}

	if _, err := exchangeAny(context.Background(), &net.Dialer{}, []string{closed, closed}, time.Second*2, request); err == nil {
		t.Error("expected an error without any working address")
	}
}

func TestExchangeLostPackets(t *testing.T) {
	// Each attempt sends a single packet, so the first ones are never responded to
	for lost := range int32(maxAttempts) {
		address, received := listen(t, lost)

		value, err := exchangeAny(context.Background(), &net.Dialer{}, []string{address}, time.Millisecond*800, request)

		if err != nil {
			t.Errorf("%d lost packets: %v", lost, err)
		} else if value != address || received.Load() != lost+1 {
			t.Errorf("%d lost packets: unexpected response %q after %d packets", lost, value, received.Load())
		}
	}

	// Every address gets another attempt
	silent, _ := listen(t, never)
	lossy, _ := listen(t, 1)

	if value, err := exchangeAny(context.Background(), &net.Dialer{}, []string{silent, lossy}, time.Millisecond*800, request); err != nil || value != lossy {
		t.Errorf("unexpected response (expected=%q, received=%q, err=%v)", lossy, value, err)
	}
}

func TestExchangeTimeout(t *testing.T) {
	silent, _ := listen(t, never)

	start := time.Now()

	_, err := exchangeAny(context.Background(), &net.Dialer{}, []string{silent}, time.Millisecond*200, request)

	if netError, ok := errors.AsType[net.Error](err); !ok || !netError.Timeout() {
		t.Errorf("expected a timeout, received %v", err)
	}

	if elapsed := time.Since(start); elapsed < time.Millisecond*200 || elapsed > time.Second {
		t.Errorf("expected the timeout to pass, but it took %s", elapsed)
	}
}

func TestExchangeContextCancelled(t *testing.T) {
	silent, _ := listen(t, never)

	ctx, cancel := context.WithCancel(context.Background())

	time.AfterFunc(time.Millisecond*50, cancel)

	start := time.Now()

	if _, err := exchangeAny(ctx, &net.Dialer{}, []string{silent, silent}, time.Second*5, request); !errors.Is(err, context.Canceled) {
		t.Errorf("unexpected error (expected=%v, received=%v)", context.Canceled, err)
	}

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("expected it to stop right away, but it took %s", elapsed)
	}
}

func TestExchangePanic(t *testing.T) {
	working, _ := listen(t, 0)

	_, err := exchangeAny(context.Background(), &net.Dialer{}, []string{working}, time.Second, func(conn net.Conn) (string, error) {
		panic("malformed response")
	})

	if err == nil {
		t.Error("expected an error")
	}
}

func TestExchange(t *testing.T) {
	working, _ := listen(t, 0)

	address, err := net.ResolveUDPAddr("udp", working)

	if err != nil {
		t.Fatal(err)
	}

	value, err := Exchange(context.Background(), Server{Hostname: "127.0.0.1", Port: uint16(address.Port), Timeout: time.Second}, request)

	if err != nil || value != working {
		t.Errorf("unexpected response (expected=%q, received=%q, err=%v)", working, value, err)
	}

	if _, err := Exchange(context.Background(), Server{Hostname: "", Port: uint16(address.Port), Timeout: time.Second}, request); err == nil {
		t.Error("expected an error for an empty hostname")
	}

	// This must not do anything worse than time out
	if _, err := Exchange(context.Background(), Server{Hostname: "127.0.0.1", Port: uint16(address.Port), Timeout: -1}, request); err == nil {
		t.Error("expected an error for a negative timeout")
	}
}
