package status_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"syscall"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/status"
)

func TestDialer(t *testing.T) {
	errBlocked := errors.New("blocked address")
	addresses := make(chan string, 16)

	dialer := &net.Dialer{
		Control: func(network, address string, _ syscall.RawConn) error {
			addresses <- address

			return errBlocked
		},
	}

	tests := map[string]func() error{
		"modern": func() error {
			_, err := status.Modern(context.Background(), "localhost", 1234, options.StatusModern{Dialer: dialer})

			return err
		},
		"modern raw": func() error {
			_, err := status.ModernRaw(context.Background(), "localhost", 1234, options.StatusModern{Dialer: dialer})

			return err
		},
		"legacy": func() error {
			_, err := status.Legacy(context.Background(), "localhost", 1234, options.StatusLegacy{Dialer: dialer})

			return err
		},
		"bedrock": func() error {
			_, err := status.Bedrock(context.Background(), "localhost", 1234, options.StatusBedrock{Dialer: dialer})

			return err
		},
		"nethernet": func() error {
			_, err := status.NetherNet(context.Background(), "localhost", 1234, options.StatusNetherNet{Dialer: dialer})

			return err
		},
	}

	for name, run := range tests {
		if err := run(); !errors.Is(err, errBlocked) {
			t.Errorf("%s: unexpected error (expected=%v, received=%v)", name, errBlocked, err)
		}

		// The address is the one that the hostname resolves to
		if address := <-addresses; !slices.Contains([]string{"127.0.0.1:1234", "[::1]:1234"}, address) {
			t.Errorf("%s: unexpected address: %s", name, address)
		}

		for len(addresses) > 0 {
			<-addresses
		}
	}
}
