package formatting_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mcstatus-io/mcutil/v4/formatting"
)

// receiveLimitBytes is the default limit on the size of a status response.
const receiveLimitBytes = 1 << 20

func TestFormatting(t *testing.T) {
	res, err := formatting.Parse("\u00A7cT\u00A7ce\u00A7cs\u00A7ct")

	if err != nil {
		t.Fatal(err)
	}

	t.Logf("%+v\n", res.Tree)
}

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		input any
		raw   string
		clean string
		html  string
	}{
		{
			name:  "empty string",
			input: "",
			html:  "<span></span>",
		},
		{
			name:  "plain string",
			input: "A <server>",
			raw:   "A <server>",
			clean: "A <server>",
			html:  "<span><span>A &lt;server&gt;</span></span>",
		},
		{
			name:  "only formatting codes",
			input: "\u00A7l\u00A7r\u00A7l\u00A7r",
			html:  "<span></span>",
		},
		{
			name:  "same color",
			input: "\u00A7cT\u00A7ce\u00A7cs\u00A7ct",
			raw:   "\u00A7cTest",
			clean: "Test",
			html:  `<span><span style="color: #ff5555;">Test</span></span>`,
		},
		{
			name:  "reset and new line",
			input: "\u00A7aA\u00A7rB\u00A7lC\nD",
			raw:   "\u00A7aAB\u00A7lC\nD",
			clean: "ABC\nD",
			html:  `<span><span style="color: #55ff55;">A</span><span>B</span><span style="font-weight: bold;">C</span><span>` + "\nD</span></span>",
		},
		{
			name:  "repeated decorator",
			input: "\u00A7m\u00A7mA\u00A7mB",
			raw:   "\u00A7mAB",
			clean: "AB",
			html:  `<span><span style="text-decoration: line-through;">AB</span></span>`,
		},
		{
			name:  "ends with a formatting symbol",
			input: "\u00A7aA server\u00A7",
			raw:   "\u00A7aA server",
			clean: "A server",
			html:  `<span><span style="color: #55ff55;">A server</span></span>`,
		},
		{
			name:  "only a formatting symbol",
			input: "\u00A7",
			html:  "<span></span>",
		},
		{
			name: "child ends with a formatting symbol",
			input: map[string]any{
				"text":  "A\u00A7",
				"extra": []any{"B"},
			},
			raw:   "AB",
			clean: "AB",
			html:  "<span><span>AB</span></span>",
		},
		{
			name: "inherited style",
			input: map[string]any{
				"text":  "A",
				"color": "red",
				"extra": []any{
					"B",
					map[string]any{"text": "C", "color": "green"},
					map[string]any{"text": "D", "color": "unknown"},
				},
			},
			raw:   "\u00A7cAB\u00A7aCD",
			clean: "ABCD",
			html:  `<span><span style="color: #ff5555;">AB</span><span style="color: #55ff55;">C</span><span>D</span></span>`,
		},
		{
			name: "disabled inherited decorator",
			input: map[string]any{
				"text": "A",
				"bold": true,
				"extra": []any{
					map[string]any{"text": "B", "bold": false},
					map[string]any{"text": "C"},
				},
			},
			raw:   "\u00A7lAB\u00A7lC",
			clean: "ABC",
			html:  `<span><span style="font-weight: bold;">A</span><span>B</span><span style="font-weight: bold;">C</span></span>`,
		},
		{
			name:  "missing",
			input: nil,
			html:  "<span></span>",
		},
		{
			name: "list",
			input: []any{
				map[string]any{"text": "A", "color": "red"},
				"B",
				map[string]any{"text": "C", "color": "green"},
			},
			raw:   "\u00A7cAB\u00A7aC",
			clean: "ABC",
			html:  `<span><span style="color: #ff5555;">AB</span><span style="color: #55ff55;">C</span></span>`,
		},
		{
			name: "nested lists",
			input: map[string]any{
				"text": "A",
				"extra": []any{
					[]any{[]any{map[string]any{"text": "B", "color": "red"}, "C"}, "D"},
					[]any{},
					"E",
				},
			},
			raw:   "A\u00A7cBCDE",
			clean: "ABCDE",
			html:  `<span><span>A</span><span style="color: #ff5555;">BCD</span><span>E</span></span>`,
		},
		{
			name: "other values",
			input: map[string]any{
				"text":  "Players: ",
				"extra": []any{float64(1000000), nil, map[string]any{"text": 2.5}, true},
			},
			raw:   "Players: 10000002.5true",
			clean: "Players: 10000002.5true",
			html:  "<span><span>Players: 10000002.5true</span></span>",
		},
		{
			name: "child without text",
			input: map[string]any{
				"text": "A",
				"extra": []any{
					map[string]any{},
					map[string]any{"color": "red", "extra": []any{"B"}},
				},
			},
			raw:   "A\u00A7cB",
			clean: "AB",
			html:  `<span><span>A</span><span style="color: #ff5555;">B</span></span>`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			res, err := formatting.Parse(test.input)

			if err != nil {
				t.Fatal(err)
			}

			if res.Raw != test.raw {
				t.Errorf("unexpected raw (expected=%q, received=%q)", test.raw, res.Raw)
			}

			if res.Clean != test.clean {
				t.Errorf("unexpected clean (expected=%q, received=%q)", test.clean, res.Clean)
			}

			if res.HTML != test.html {
				t.Errorf("unexpected HTML (expected=%q, received=%q)", test.html, res.HTML)
			}
		})
	}
}

// A server fully controls its status, so the time it takes to parse one must not grow faster than its size.
// Each of these takes at most a few seconds, but most would take minutes if it was quadratic.
func TestParseLargeInput(t *testing.T) {
	repeat := func(value string, size int) string {
		return strings.Repeat(value, size/len(value))
	}

	children := func(child any, count int) []any {
		result := make([]any, count)

		for i := range result {
			result[i] = child
		}

		return result
	}

	nested := map[string]any{"extra": children("A", receiveLimitBytes/8)}

	for range 9000 {
		nested = map[string]any{"extra": []any{nested}}
	}

	nestedLists := []any{map[string]any{"text": "A", "bold": true}}

	for range 9000 {
		nestedLists = []any{nestedLists, "A"}
	}

	tests := []struct {
		name  string
		input any
	}{
		{"nested lists", children(nestedLists, 10)},
		{"items without text", repeat("\u00A7l\u00A7r", receiveLimitBytes)},
		{"long text", "\u00A7a" + repeat("A", receiveLimitBytes)},
		{"same color", repeat("\u00A7cA", receiveLimitBytes)},
		{"alternating colors", repeat("\u00A7aA\u00A7bA", receiveLimitBytes)},
		{"repeated decorators", repeat("\u00A7l", receiveLimitBytes/2) + repeat("A\u00A7l", receiveLimitBytes/2)},
		{"children without text", map[string]any{"text": repeat("A", receiveLimitBytes/2), "extra": children(map[string]any{}, receiveLimitBytes/6)}},
		{"long inherited property", map[string]any{"bold": repeat("A", receiveLimitBytes/2), "extra": children("A", receiveLimitBytes/8)}},
		{"nested children", nested},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			done := make(chan error, 1)

			go func() {
				_, err := formatting.Parse(test.input)

				done <- err
			}()

			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second * 10):
				t.Fatal("took too long to parse")
			}
		})
	}
}

func TestParseContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	cancel()

	if _, err := formatting.ParseContext(ctx, "\u00A7aTest"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected the error of the context, got %v", err)
	}
}
