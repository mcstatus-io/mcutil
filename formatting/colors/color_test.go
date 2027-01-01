package colors_test

import (
	"testing"

	"github.com/mcstatus-io/mcutil/v4/formatting/colors"
)

func TestHexColor(t *testing.T) {
	tests := []struct {
		value string
		hex   string
		raw   string
	}{
		{"#ff8800", "#ff8800", "\u00A76"},
		{"#FF8800", "#ff8800", "\u00A76"},
		{"#000000", "#000000", "\u00A70"},
		{"#ffffff", "#ffffff", "\u00A7f"},
		{"#ff5555", "#ff5555", "\u00A7c"},
		{"#5555fe", "#5555fe", "\u00A79"},
		{"#12b012", "#12b012", "\u00A72"},
		// The game reads this as a number, so it is not the short form of another color
		{"#abc", "#000abc", "\u00A71"},
	}

	for _, test := range tests {
		color, ok := colors.Parse(test.value)

		if !ok {
			t.Errorf("%s: expected a color", test.value)

			continue
		}

		if hex, raw := color.ToHex(), color.ToRaw(); hex != test.hex || raw != test.raw {
			t.Errorf("%s: unexpected color (expected=%s and %s, received=%s and %s)", test.value, test.hex, test.raw, hex, raw)
		}
	}

	for _, value := range []string{"#", "#gggggg", "#1000000", "#-1", "#+1", "ff8800", "reset", ""} {
		if color, ok := colors.Parse(value); ok {
			t.Errorf("%q: expected no color, received %s", value, color.ToHex())
		}
	}
}
