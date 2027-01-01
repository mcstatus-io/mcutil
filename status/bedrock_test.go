package status_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/status"
	"github.com/mcstatus-io/mcutil/v4/util"
)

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
