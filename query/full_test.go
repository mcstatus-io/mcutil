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
