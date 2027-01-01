package query_test

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/query"
)

func TestDialer(t *testing.T) {
	errBlocked := errors.New("blocked address")

	opts := options.Query{
		Dialer: &net.Dialer{
			Control: func(network, address string, _ syscall.RawConn) error {
				return errBlocked
			},
		},
	}

	if _, err := query.Basic(context.Background(), "127.0.0.1", 1234, opts); !errors.Is(err, errBlocked) {
		t.Errorf("unexpected error (expected=%v, received=%v)", errBlocked, err)
	}

	if _, err := query.Full(context.Background(), "127.0.0.1", 1234, opts); !errors.Is(err, errBlocked) {
		t.Errorf("unexpected error (expected=%v, received=%v)", errBlocked, err)
	}
}
