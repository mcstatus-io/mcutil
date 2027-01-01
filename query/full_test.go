package query_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/query"
	"github.com/mcstatus-io/mcutil/v4/util"
)

func TestFullManyPlayers(t *testing.T) {
	players := make([]string, 1000)

	for i := range players {
		players[i] = fmt.Sprintf("Player%010d", i)
	}

	port := serve(t, fullStat([]string{"hostname", "A Minecraft Server"}, players))

	resp, err := query.Full(context.Background(), "127.0.0.1", port, options.Query{
		Timeout:           time.Second,
		ReceiveLimitBytes: 1 << 20,
	})

	if err != nil {
		t.Fatal(err)
	}

	if resp.Data["hostname"] != "A Minecraft Server" {
		t.Errorf("unexpected data: %+v", resp.Data)
	}

	if !slices.Equal(resp.Players, players) {
		t.Errorf("expected all %d players, received %d", len(players), len(resp.Players))
	}
}

// The official server sends text as ISO 8859-1, but other server software such as PocketMine-MP sends it as UTF-8.
func TestFullEncoding(t *testing.T) {
	tests := map[string]string{
		"A Minecraft Server":         "A Minecraft Server",
		"\xA7aCaf\xE9":               "\u00A7aCaf\u00E9",
		"\u00A7aCaf\u00E9":           "\u00A7aCaf\u00E9",
		"\u30B5\u30FC\u30D0\u30FC":   "\u30B5\u30FC\u30D0\u30FC",
		"\xA7a\xA7lBold \xBB server": "\u00A7a\u00A7lBold \u00BB server",
	}

	for text, expected := range tests {
		resp, err := query.Full(context.Background(), "127.0.0.1", serve(t, fullStat([]string{"hostname", text}, []string{text})))

		if err != nil {
			t.Errorf("%q: %v", text, err)
		} else if resp.Data["hostname"] != expected || !slices.Equal(resp.Players, []string{expected}) {
			t.Errorf("%q: unexpected text (expected=%q, received=%q and %q)", text, expected, resp.Data["hostname"], resp.Players)
		}
	}
}

func TestFullEmptyOptions(t *testing.T) {
	port := serve(t, fullStat([]string{"hostname", "A Minecraft Server"}, nil))

	if _, err := query.Full(context.Background(), "127.0.0.1", port, options.Query{}); err != nil {
		t.Fatal(err)
	}
}

func TestFull(t *testing.T) {
	resp, err := query.Full(context.Background(), "demo.mcstatus.io", util.DefaultJavaPort)

	if err != nil {
		t.Fatal(err)
	}

	t.Logf("%+v\n", resp)
}
