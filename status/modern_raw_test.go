package status_test

import (
	"context"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/status"
	"github.com/mcstatus-io/mcutil/v4/util"
)

func TestModernRawInvalidStatus(t *testing.T) {
	for _, value := range []string{"null", " null\n", "[]", "\"status\"", "1"} {
		port := serveJava(t, value, true)

		ctx, cancel := context.WithTimeout(context.Background(), time.Second*2)

		_, err := status.ModernRaw(ctx, "127.0.0.1", port, options.StatusModern{Timeout: time.Second})

		if err == nil {
			t.Errorf("expected an error for the status %q", value)
		} else if ctx.Err() != nil {
			t.Errorf("expected an error for the status %q right away, but it took until the context was done", value)
		}

		cancel()
	}
}

func TestModernRawUnansweredPing(t *testing.T) {
	port := serveJava(t, `{"version":{"name":"1.21.4","protocol":769},"description":"A server"}`, false)

	resp, err := status.ModernRaw(context.Background(), "127.0.0.1", port)

	if err != nil {
		t.Fatal(err)
	}

	if resp["description"] != "A server" {
		t.Fatalf("unexpected status: %+v", resp)
	}
}

func TestModernRaw(t *testing.T) {
	resp, err := status.ModernRaw(context.Background(), "demo.mcstatus.io", util.DefaultJavaPort)

	if err != nil {
		t.Fatal(err)
	}

	t.Logf("%+v\n", resp)
}
