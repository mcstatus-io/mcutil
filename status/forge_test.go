package status_test

import (
	"context"
	"slices"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/response"
	"github.com/mcstatus-io/mcutil/v4/status"
)

func TestModernForgeMods(t *testing.T) {
	// The mods below, along with multiple channels that belong to them
	const (
		version3 = `\u00a6\u0000\u0000\u080a\u3424\u734b\u3656\u2e4c\u1998\u033a\u2e31\u6064\u44b8\u2851\u26e7\u6cae\u5a59\u3a39\u7265\u0c08\u3135\u099a\u2080\u6cae\u5a59\u3a39\u7265\u0c08\u3135\u099a\u5040\u6cc0\u5c9b\u32b3\u4103\u329c\u5031\u2b4b\u7726\u6e6b\u1c9b\u34ba\u676e\u0c08\u3135\u018a\u3050\u0e0e\u1a5b\u02ba\u4d46\u6298\u04c4\u5818\u5730\u4e4c\u195d\u2fb9\u6e6f\u72d8\u3411\u4b0b\u66e6\u28c0\u5313\u1819\u0030\u0600\u15a8\u4b4b\u5310\u45c6\u0b8c\u1718\u3732\u0a00\u058c\u1b33\u0a9c\u2020\u1bc3\u343a\u7265\u4674\u05a1\u7373\u4656\u408d\u1351\u1926\u0001`
		version0 = `\u008c\u0000\u0000\u080a\u3424\u734b\u3656\u2e4c\u1998\u033a\u2e31\u6064\u44b8\u2851\u26e7\u6cae\u5a59\u3a39\u7265\u0206\u4820\u3b2b\u3696\u2e8e\u5c99\u0081\u0504\u5ecc\u1dc9\u1b2b\u6410\u0b29\u5d03\u32b4\u5f72\u5ee6\u51c9\u734b\u1676\u2000\u1cc1\u3638\u7469\u0216\u2c0c\u2b98\u6726\u4cae\u57dc\u3737\u796c\u5a08\u2585\u6373\u002a\u6000\u5a80\u34b2\u3109\u5c6a\u38c8\u7181\u7322\u2006\u58c1\u3330\u29c3\u0201\u3c34\u43a3\u2656\u674e\u5a18\u3730\u656e\u04d8\u0004`
	)

	mods := []response.Mod{
		{ID: "minecraft", Version: "1.20.1"},
		{ID: "forge", Version: "ANY"},
		{ID: "server_only", Version: ""},
		{ID: "jei", Version: "15.2.0.27"},
		{ID: "caf\u00E9", Version: ""},
	}

	tests := []struct {
		name      string
		forgeData string
		modType   string
		mods      []response.Mod
	}{
		{"1.13 to 1.17", `{"fmlNetworkVersion":2,"channels":[],"mods":[{"modId":"forge","modmarker":"ANY"}]}`, "FML2", mods[1:2]},
		{"1.18 to 1.20.1", `{"fmlNetworkVersion":3,"channels":[],"mods":[],"truncated":false,"d":"` + version3 + `"}`, "FML3", mods},
		{"1.20.2 and above", `{"fmlNetworkVersion":0,"channels":[],"mods":[],"truncated":false,"d":"` + version0 + `"}`, "FORGE", mods},
		{"missing data", `{"fmlNetworkVersion":3,"channels":[],"mods":[],"d":"` + version3[:6*35] + `"}`, "FML3", mods[:1]},
		{"no data", `{"fmlNetworkVersion":3,"channels":[],"mods":[],"d":"\u0005"}`, "FML3", nil},
		{"invalid data", `{"fmlNetworkVersion":3,"channels":[],"mods":[],"d":"A Minecraft Server"}`, "FML3", nil},
	}

	for _, test := range tests {
		port := serveJava(t, `{"version":{"name":"1.20.1","protocol":763},"forgeData":`+test.forgeData+`}`, true)

		resp, err := status.Modern(context.Background(), "127.0.0.1", port)

		if err != nil {
			t.Errorf("%s: %v", test.name, err)

			continue
		}

		if resp.Mods == nil {
			t.Errorf("%s: expected mods", test.name)

			continue
		}

		if resp.Mods.Type != test.modType || !slices.Equal(resp.Mods.List, test.mods) {
			t.Errorf("%s: unexpected mods\nexpected: %s %+v\nreceived: %s %+v", test.name, test.modType, test.mods, resp.Mods.Type, resp.Mods.List)
		}
	}
}
