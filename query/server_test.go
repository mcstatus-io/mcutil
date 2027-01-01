package query_test

import (
	"net"
	"strings"
	"testing"
)

// serve starts a query server that responds to every stat request with the payload, and returns its port.
func serve(t *testing.T, payload string) uint16 {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { conn.Close() })

	go func() {
		data := make([]byte, 64)

		for {
			n, address, err := conn.ReadFrom(data)

			if err != nil {
				return
			}

			if n < 7 {
				continue
			}

			// Type and session ID of the request
			response := string(data[2:7])

			if data[2] == 0x09 {
				response += "9513307\x00"
			} else {
				response += payload
			}

			conn.WriteTo([]byte(response), address)
		}
	}()

	return uint16(conn.LocalAddr().(*net.UDPAddr).Port)
}

// fullStat returns the payload of a full stat response with the values, which are alternating keys and values, and players.
func fullStat(values []string, players []string) string {
	payload := "splitnum\x00\x80\x00"

	for _, value := range values {
		payload += value + "\x00"
	}

	payload += "\x00\x01player_\x00\x00"

	if len(players) > 0 {
		payload += strings.Join(players, "\x00") + "\x00"
	}

	return payload + "\x00"
}
