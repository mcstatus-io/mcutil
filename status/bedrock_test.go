package status_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/status"
	"github.com/mcstatus-io/mcutil/v4/util"
)

// unconnectedPong returns an unconnected pong packet with the server ID, which declares the length for it.
func unconnectedPong(serverID string, length int) []byte {
	packet := &bytes.Buffer{}

	// Type, time, server GUID and magic
	packet.WriteByte(0x1C)
	packet.Write(make([]byte, 32))

	binary.Write(packet, binary.BigEndian, uint16(length))
	packet.WriteString(serverID)

	return packet.Bytes()
}

// serveUDP starts a server that responds to every packet with the response, and returns its port.
func serveUDP(t *testing.T, response []byte) uint16 {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { conn.Close() })

	go func() {
		for {
			_, address, err := conn.ReadFrom(make([]byte, 64))

			if err != nil {
				return
			}

			conn.WriteTo(response, address)
		}
	}()

	return uint16(conn.LocalAddr().(*net.UDPAddr).Port)
}

// serveBedrock starts a Bedrock Edition server with the server ID, and returns its port.
func serveBedrock(t *testing.T, serverID string) uint16 {
	return serveUDP(t, unconnectedPong(serverID, len(serverID)))
}

func TestBedrockLongServerID(t *testing.T) {
	name := strings.Repeat("A", 20000)
	serverID := "MCPE;" + name + ";766;1.21.51;3;20;1;World;Survival;1;19132;19133;"

	// A server can also declare a longer length than what it sends
	for _, length := range []int{len(serverID), len(serverID) + 10} {
		port := serveUDP(t, unconnectedPong(serverID, length))

		resp, err := status.Bedrock(context.Background(), "127.0.0.1", port, options.StatusBedrock{
			Timeout:           time.Second,
			ReceiveLimitBytes: 1 << 20,
		})

		if err != nil {
			t.Fatal(err)
		}

		if expected := name + "\nWorld"; resp.MOTD.Clean != expected {
			t.Errorf("unexpected MOTD (expected=%d bytes, received=%d bytes)", len(expected), len(resp.MOTD.Clean))
		}

		if resp.PortIPv6 == nil || *resp.PortIPv6 != 19133 {
			t.Errorf("expected the values after the MOTD to be read, received %+v", resp)
		}
	}
}

func TestBedrock(t *testing.T) {
	resp, err := status.Bedrock(context.Background(), "lifesteal.net", util.DefaultBedrockPort)

	if err != nil {
		t.Fatal(err)
	}

	t.Logf("%+v\n", resp)
}
