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
	"github.com/mcstatus-io/mcutil/v4/response"
	"github.com/mcstatus-io/mcutil/v4/status"
	"github.com/mcstatus-io/mcutil/v4/util"
)

// bedrockStatus returns the status of a server that responds with the server ID, and with its length as the length.
func bedrockStatus(t *testing.T, serverID string, length int) (*response.StatusBedrock, error) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close()

	go func() {
		_, address, err := conn.ReadFrom(make([]byte, 64))

		if err != nil {
			return
		}

		// Unconnected pong packet: type, time, server GUID, magic, then the server ID
		packet := &bytes.Buffer{}
		packet.WriteByte(0x1C)
		packet.Write(make([]byte, 32))
		binary.Write(packet, binary.BigEndian, uint16(length))
		packet.WriteString(serverID)

		conn.WriteTo(packet.Bytes(), address)
	}()

	return status.Bedrock(context.Background(), "127.0.0.1", uint16(conn.LocalAddr().(*net.UDPAddr).Port), options.StatusBedrock{
		Timeout:           time.Second,
		ReceiveLimitBytes: 1 << 20,
	})
}

func TestBedrockLongServerID(t *testing.T) {
	name := strings.Repeat("A", 20000)
	serverID := "MCPE;" + name + ";766;1.21.51;3;20;1;World;Survival;1;19132;19133;"

	// A server can also declare a longer length than what it sends
	for _, length := range []int{len(serverID), len(serverID) + 10} {
		resp, err := bedrockStatus(t, serverID, length)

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
