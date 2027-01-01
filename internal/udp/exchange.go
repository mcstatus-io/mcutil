package udp

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/mcstatus-io/mcutil/v4/internal/dialer"
)

// maxAttempts is the amount of times that a request is sent for as long as there is no response, which are spread evenly
// over the timeout.
const maxAttempts = 4

// result is the outcome of a single attempt.
type result[T any] struct {
	value T
	err   error
}

// Server is the server that an exchange is made with.
type Server struct {
	Hostname string
	Port     uint16
	Timeout  time.Duration
	Dialer   *net.Dialer
}

// Exchange calls the function with a connection to the server, which should send a request and return the response to
// it. This is attempted multiple times, as any packet could be lost. Connecting over UDP also succeeds on an address that
// the server cannot be reached on, so the attempts alternate between every address of the hostname.
func Exchange[T any](ctx context.Context, server Server, exchange func(conn net.Conn) (T, error)) (value T, err error) {
	lookupCtx, cancel := context.WithTimeout(ctx, server.Timeout)

	defer cancel()

	dialer := dialer.New(server.Dialer, server.Timeout)

	ips, err := cmp.Or(dialer.Resolver, net.DefaultResolver).LookupIPAddr(lookupCtx, server.Hostname)

	if err != nil {
		return value, err
	}

	if len(ips) < 1 {
		return value, fmt.Errorf("udp: %s has no addresses", server.Hostname)
	}

	addresses := make([]string, len(ips))

	for i, ip := range ips {
		addresses[i] = net.JoinHostPort(ip.String(), strconv.Itoa(int(server.Port)))
	}

	return exchangeAny(ctx, dialer, addresses, server.Timeout, exchange)
}

// exchangeAny starts attempts on the addresses, and returns the first response to any of them. The next attempt starts if
// there is no response for a while, but the previous ones keep waiting for theirs until the timeout.
func exchangeAny[T any](ctx context.Context, dialer *net.Dialer, addresses []string, timeout time.Duration, exchange func(conn net.Conn) (T, error)) (value T, err error) {
	attemptCtx, cancel := context.WithCancel(ctx)

	// Stop the attempts that are still waiting for a response
	defer cancel()

	var (
		deadline = time.Now().Add(timeout)
		ticker   = time.NewTicker(max(timeout/maxAttempts, time.Millisecond))
		results  = make(chan result[T], max(maxAttempts, len(addresses)))
		started  = 0
		finished = 0
	)

	defer ticker.Stop()

	start := func() {
		address := addresses[started%len(addresses)]

		started++

		go func() {
			value, err := attempt(attemptCtx, dialer, address, deadline, exchange)

			results <- result[T]{value, err}
		}()
	}

	start()

	for finished < started {
		select {
		case <-ticker.C:
			if started < maxAttempts {
				start()
			}
		case result := <-results:
			if result.err == nil {
				return result.value, nil
			}

			finished++
			err = result.err

			// There is no reason to wait any longer before moving on from an address that does not work
			if started < len(addresses) {
				start()
			}
		}
	}

	if ctx.Err() != nil {
		return value, ctx.Err()
	}

	return value, err
}

// attempt connects to the address and runs the exchange.
func attempt[T any](ctx context.Context, dialer *net.Dialer, address string, deadline time.Time, exchange func(conn net.Conn) (T, error)) (value T, err error) {
	// A panic in a goroutine cannot be recovered by the caller, so without this a malformed response would crash the
	// process.
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("udp: recovered from panic: %v", r)
		}
	}()

	conn, err := dialer.DialContext(ctx, "udp", address)

	if err != nil {
		return value, err
	}

	defer conn.Close()

	// Interrupt any read or write that is still in progress once the context is done
	stop := context.AfterFunc(ctx, func() { conn.Close() })

	defer stop()

	if err := conn.SetDeadline(deadline); err != nil {
		return value, err
	}

	return exchange(conn)
}
