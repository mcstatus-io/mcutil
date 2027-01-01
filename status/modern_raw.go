package status

import (
	"context"
	"io"
	"math/rand"
	"net"
	"strconv"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/util"
)

// ModernRaw returns the raw status data of any 1.7+ Java Edition Minecraft server.
func ModernRaw(ctx context.Context, hostname string, port uint16, options ...options.StatusModern) (map[string]any, error) {
	r := make(chan map[string]any, 1)
	e := make(chan error, 1)

	go func() {
		defer recoverToError(e)

		result, err := getStatusRaw(ctx, hostname, port, options...)

		if err != nil {
			e <- err
		} else if result != nil {
			r <- result
		}
	}()

	select {
	case <-ctx.Done():
		if v := ctx.Err(); v != nil {
			return nil, v
		}

		return nil, context.DeadlineExceeded
	case v := <-r:
		return v, nil
	case v := <-e:
		// The worker also fails when the context is done, but with a less useful error
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		return nil, v
	}
}

func getStatusRaw(ctx context.Context, hostname string, port uint16, options ...options.StatusModern) (map[string]any, error) {
	var (
		opts                              = parseJavaStatusOptions(options...)
		connectionHostname                = hostname
		connectionPort     uint16         = port
		result             map[string]any = make(map[string]any)
		payload            int64          = rand.Int63()
	)

	if opts.EnableSRV && port == util.DefaultJavaPort && net.ParseIP(connectionHostname) == nil {
		record, err := util.LookupSRVContext(ctx, hostname)

		if err == nil && record != nil {
			connectionHostname = record.Target
			connectionPort = record.Port
		}
	}

	dialer := &net.Dialer{Timeout: opts.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(connectionHostname, strconv.Itoa(int(connectionPort))))

	if err != nil {
		return nil, err
	}

	defer conn.Close()

	// Interrupt any read or write that is still in progress once the context is done
	stop := context.AfterFunc(ctx, func() { conn.Close() })

	defer stop()

	r := io.LimitReader(conn, opts.ReceiveLimitBytes)

	// This happens before the deadline is set, as a slow DNS server would otherwise use up the time that the server
	// has to respond.
	handshakeHostname := lookupHandshakeHostname(ctx, connectionHostname, opts.Timeout/4)

	if err = conn.SetDeadline(time.Now().Add(opts.Timeout)); err != nil {
		return nil, err
	}

	if err = writeJavaStatusHandshakePacket(conn, int32(opts.ProtocolVersion), handshakeHostname, connectionPort); err != nil {
		return nil, err
	}

	if err = writeJavaStatusStatusRequestPacket(conn); err != nil {
		return nil, err
	}

	if err = readJavaStatusStatusResponsePacket(r, &result); err != nil {
		return nil, err
	}

	if err = writeJavaStatusPingPacket(conn, payload); err != nil {
		return nil, err
	}

	if err = readJavaStatusPongPacket(r, payload); err != nil {
		return nil, err
	}

	return result, nil
}
