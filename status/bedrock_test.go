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

func TestBedrockFormatting(t *testing.T) {
	resp, err := status.Bedrock(context.Background(), "127.0.0.1", serveBedrock(t, "MCPE;\u00A7lA \u00A7mserver;766;1.21.51;3;20;1;;Survival;1;19132;19133;"))

	if err != nil {
		t.Fatal(err)
	}

	if expected := `<span><span style="font-weight: bold;">A </span><span style="color: #ee222c;font-weight: bold;">server</span></span>`; resp.MOTD.HTML != expected {
		t.Errorf("unexpected HTML (expected=%q, received=%q)", expected, resp.MOTD.HTML)
	}
}

func TestBedrockMalformedNumbers(t *testing.T) {
	port := serveBedrock(t, "MCPE;A server;latest;1.21.51;many;20;1;World;Survival;Survival;19132;;")

	resp, err := status.Bedrock(context.Background(), "127.0.0.1", port)

	if err != nil {
		t.Fatal(err)
	}

	if resp.ProtocolVersion != nil || resp.OnlinePlayers != nil || resp.GamemodeID != nil {
		t.Errorf("expected malformed numbers to be left out: %+v", resp)
	}

	if resp.MaxPlayers == nil || *resp.MaxPlayers != 20 || resp.PortIPv4 == nil || *resp.PortIPv4 != 19132 || resp.MOTD.Clean != "A server\nWorld" {
		t.Errorf("expected everything else to be returned: %+v", resp)
	}
}

func TestBedrockInvalidPorts(t *testing.T) {
	for _, value := range []string{"70000", "-1", "port"} {
		port := serveBedrock(t, "MCPE;A server;766;1.21.51;3;20;1;World;Survival;1;"+value+";"+value+";")

		resp, err := status.Bedrock(context.Background(), "127.0.0.1", port)

		if err != nil {
			t.Errorf("%s: %v", value, err)

			continue
		}

		if resp.PortIPv4 != nil || resp.PortIPv6 != nil {
			t.Errorf("%s: expected no ports, received %d and %d", value, *resp.PortIPv4, *resp.PortIPv6)
		}
	}
}

func TestBedrockEscapedSemicolon(t *testing.T) {
	tests := map[string]string{
		`Survival\; PvP\; Creative`: "Survival; PvP; Creative",
		`\;`:                        ";",
		`A \ backslash`:             `A \ backslash`,
		`A \\; backslash`:           `A \; backslash`,
	}

	for name, expected := range tests {
		port := serveBedrock(t, "MCPE;"+name+";766;1.21.51;3;20;1;;Survival;1;19132;19133;")

		resp, err := status.Bedrock(context.Background(), "127.0.0.1", port)

		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		if resp.MOTD.Clean != expected {
			t.Errorf("unexpected MOTD (expected=%q, received=%q)", expected, resp.MOTD.Clean)
		}

		if resp.ProtocolVersion == nil || *resp.ProtocolVersion != 766 || resp.Gamemode == nil || *resp.Gamemode != "Survival" {
			t.Errorf("%s: unexpected values after the MOTD: %+v", name, resp)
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
