package status_test

import (
	"context"
	"io"
	"net"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/status"
)

// Options that are not set have to use their default value, as a timeout or receive limit of zero makes every status fail.
func TestEmptyOptions(t *testing.T) {
	serveStatus := func(response []byte) uint16 {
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

			conn.Write(response)

			// Hold the connection open until the client hangs up
			io.Copy(io.Discard, conn)
		}()

		return uint16(ln.Addr().(*net.TCPAddr).Port)
	}

	t.Run("modern", func(t *testing.T) {
		port := serveStatus(statusPacket(`{"version":{"name":"1.21.4","protocol":769},"description":"A server"}`))

		if _, err := status.Modern(context.Background(), "127.0.0.1", port, options.StatusModern{}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("legacy", func(t *testing.T) {
		port := serveStatus(legacyPacket("\u00A71\x0078\x001.6.4\x00A server\x003\x0020"))

		if _, err := status.Legacy(context.Background(), "127.0.0.1", port, options.StatusLegacy{}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("bedrock", func(t *testing.T) {
		port := serveBedrock(t, "MCPE;A server;766;1.21.51;3;20;1;World;Survival;1;19132;19133;")

		if _, err := status.Bedrock(context.Background(), "127.0.0.1", port, options.StatusBedrock{}); err != nil {
			t.Fatal(err)
		}
	})
}
