package rcon_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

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
