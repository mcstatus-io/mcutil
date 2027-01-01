package util_test

import (
	"testing"

	"github.com/mcstatus-io/mcutil/v4/util"
)

func TestParseAddress(t *testing.T) {
	cases := []struct {
		address string
		host    string
		port    uint16
		hasPort bool
		valid   bool
	}{
		{"demo.mcstatus.io", "demo.mcstatus.io", 0, false, true},
		{"demo.mcstatus.io:25566", "demo.mcstatus.io", 25566, true, true},
		{"127.0.0.1", "127.0.0.1", 0, false, true},
		{"127.0.0.1:25566", "127.0.0.1", 25566, true, true},
		{"2001:db8::1", "2001:db8::1", 0, false, true},
		{"::1", "::1", 0, false, true},
		{"[2001:db8::1]", "2001:db8::1", 0, false, true},
		{"[2001:db8::1]:25566", "2001:db8::1", 25566, true, true},
		{"demo.mcstatus.io:99999", "", 0, false, false},
		{"[2001:db8::1]:port", "", 0, false, false},
		{"", "", 0, false, false},
		{":25566", "", 0, false, false},
		{"[]:25566", "", 0, false, false},
		{"demo.mcstatus.io:", "", 0, false, false},
		{"demo:mcstatus:io", "", 0, false, false},
	}

	for _, c := range cases {
		host, port, err := util.ParseAddress(c.address)

		if !c.valid {
			if err == nil {
				t.Errorf("ParseAddress(%q) = %q, %v, want an error", c.address, host, port)
			}

			continue
		}

		if err != nil {
			t.Errorf("ParseAddress(%q) returned an error: %v", c.address, err)

			continue
		}

		if host != c.host || (port != nil) != c.hasPort || (port != nil && *port != c.port) {
			t.Errorf("ParseAddress(%q) = %q, %v, want %q, port %d (has port: %v)", c.address, host, port, c.host, c.port, c.hasPort)
		}
	}
}
