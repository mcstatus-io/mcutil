package formatting_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"slices"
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
			raw:   "\u00A7aA\u00A7rB\u00A7lC\nD",
			clean: "ABC\nD",
			html:  `<span><span style="color: #55ff55;">A</span><span>B</span><span style="font-weight: bold;">C</span><span>` + "\nD</span></span>",
		},
		{
			name:  "uppercase codes",
			input: "\u00A7CA\u00A7LB\u00A7RC",
			raw:   "\u00A7cA\u00A7c\u00A7lB\u00A7rC",
			clean: "ABC",
			html:  `<span><span style="color: #ff5555;">A</span><span style="color: #ff5555;font-weight: bold;">B</span><span>C</span></span>`,
		},
		{
			name:  "reset of a decorator",
			input: "\u00A7lA\u00A7r\u00A7oB",
			raw:   "\u00A7lA\u00A7r\u00A7oB",
			clean: "AB",
			html:  `<span><span style="font-weight: bold;">A</span><span style="font-style: italic;">B</span></span>`,
		},
		{
			name:  "multiple lines in a component",
			input: map[string]any{"text": "A\nB", "color": "red", "extra": []any{map[string]any{"text": "\nC", "color": "reset"}}},
			raw:   "\u00A7cA\n\u00A7cB\nC",
			clean: "A\nB\nC",
			html:  `<span><span style="color: #ff5555;">A` + "\nB</span><span>\nC</span></span>",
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
			raw:   "\u00A7cAB\u00A7aC\u00A7rD",
			clean: "ABCD",
			html:  `<span><span style="color: #ff5555;">AB</span><span style="color: #55ff55;">C</span><span>D</span></span>`,
		},
		{
			name: "hex colors",
			input: map[string]any{
				"text":  "",
				"extra": []any{map[string]any{"text": "A", "color": "#ff8800"}, map[string]any{"text": "B", "color": "#FF8800"}, map[string]any{"text": "C", "color": "#5555fe"}},
			},
			raw:   "\u00A76AB\u00A79C",
			clean: "ABC",
			html:  `<span><span style="color: #ff8800;">AB</span><span style="color: #5555fe;">C</span></span>`,
		},
		{
			name: "codes in a component",
			input: map[string]any{
				"text":   "A\u00A7oB\u00A7rC\n\u00A7kD\u00A7aE\u00A7rF",
				"color":  "red",
				"bold":   true,
				"italic": false,
				"extra": []any{
					"\u00A7nG",
					"\u00A7mH",
					map[string]any{"text": "\u00A7nI", "bold": false},
				},
			},
			raw:   "\u00A7c\u00A7lA\u00A7c\u00A7l\u00A7oB\u00A7c\u00A7lC\n\u00A7c\u00A7l\u00A7c\u00A7l\u00A7kD\u00A7aE\u00A7c\u00A7lF\u00A7c\u00A7l\u00A7nG\u00A7c\u00A7l\u00A7mH\u00A7c\u00A7nI",
			clean: "ABC\nDEFGHI",
			html: `<span><span style="color: #ff5555;font-weight: bold;">A</span>` +
				`<span style="color: #ff5555;font-style: italic;font-weight: bold;">B</span>` +
				`<span style="color: #ff5555;font-weight: bold;">C` + "\n" + `</span>` +
				`<span class="minecraft-format-obfuscated" style="color: #ff5555;font-weight: bold;">D</span>` +
				`<span style="color: #55ff55;">E</span>` +
				`<span style="color: #ff5555;font-weight: bold;">F</span>` +
				`<span style="color: #ff5555;font-weight: bold;text-decoration: underline;">G</span>` +
				`<span style="color: #ff5555;font-weight: bold;text-decoration: line-through;">H</span>` +
				`<span style="color: #ff5555;text-decoration: underline;">I</span></span>`,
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
			raw:   "\u00A7lA\u00A7rB\u00A7lC",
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
			raw:   "A\u00A7cBCD\u00A7rE",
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

// The same input must always have the same result, as a different order would look like the server changed its MOTD.
func TestParseOrder(t *testing.T) {
	input := map[string]any{
		"text":          "A",
		"color":         "red",
		"bold":          true,
		"italic":        true,
		"obfuscated":    true,
		"strikethrough": true,
		"underlined":    true,
	}

	expected := formatting.Result{
		Raw:   "\u00A7c\u00A7l\u00A7o\u00A7k\u00A7m\u00A7nA",
		Clean: "A",
		HTML:  `<span><span class="minecraft-format-obfuscated" style="color: #ff5555;font-style: italic;font-weight: bold;text-decoration: line-through underline;">A</span></span>`,
	}

	for range 100 {
		res, err := formatting.Parse(input)

		if err != nil {
			t.Fatal(err)
		}

		if res.Raw != expected.Raw || res.Clean != expected.Clean || res.HTML != expected.HTML {
			t.Fatalf("unexpected result\nexpected: %q, %s\nreceived: %q, %s", expected.Raw, expected.HTML, res.Raw, res.HTML)
		}
	}
}

func TestParseBooleans(t *testing.T) {
	tests := []struct {
		value   any
		enabled bool
	}{
		{true, true},
		{"true", true},
		{"TRUE", true},
		{float64(1), true},
		{1, true},
		{int64(1), true},
		{uint8(1), true},
		{json.Number("1"), true},
		{false, false},
		{"false", false},
		{float64(0), false},
		{float64(2), false},
		{int64(0), false},
		{nil, false},
		{[]any{true}, false},
	}

	for _, test := range tests {
		res, err := formatting.Parse(map[string]any{"text": "A", "bold": test.value})

		if err != nil {
			t.Fatal(err)
		}

		if enabled := len(res.Tree[0].Decorators) > 0; enabled != test.enabled {
			t.Errorf("unexpected value of %T(%v) (expected=%t, received=%t)", test.value, test.value, test.enabled, enabled)
		}
	}
}

func TestParseBedrock(t *testing.T) {
	tests := []struct {
		name  string
		input string
		raw   string
		clean string
		html  string
	}{
		{
			name:  "color after a decorator",
			input: "\u00A7lA\u00A7cB\u00A7rC",
			raw:   "\u00A7lA\u00A7c\u00A7lB\u00A7rC",
			clean: "ABC",
			html:  `<span><span style="font-weight: bold;">A</span><span style="color: #ff5555;font-weight: bold;">B</span><span>C</span></span>`,
		},
		{
			name:  "reset before a color",
			input: "\u00A7lA\u00A7r\u00A7cB",
			raw:   "\u00A7lA\u00A7r\u00A7cB",
			clean: "AB",
			html:  `<span><span style="font-weight: bold;">A</span><span style="color: #ff5555;">B</span></span>`,
		},
		{
			name:  "colors instead of decorators",
			input: "\u00A7mA\u00A7nB",
			raw:   "\u00A7mA\u00A7nB",
			clean: "AB",
			html:  `<span><span style="color: #ee222c;">A</span><span style="color: #c87363;">B</span></span>`,
		},
		{
			name:  "material colors",
			input: "\u00A7hA\u00A7PB\u00A7vC\u00A7gD",
			raw:   "\u00A7hA\u00A7pB\u00A7vC\u00A7gD",
			clean: "ABCD",
			html:  `<span><span style="color: #d9ccb8;">A</span><span style="color: #ffbf1e;">B</span><span style="color: #ff6a00;">C</span><span style="color: #ddd605;">D</span></span>`,
		},
		{
			name:  "unknown code",
			input: "\u00A7xA\u00A7zB\u00A7",
			raw:   "AB",
			clean: "AB",
			html:  "<span><span>AB</span></span>",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			res, err := formatting.ParseBedrock(test.input)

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

			again, err := formatting.ParseBedrock(res.Raw)

			if err != nil {
				t.Fatal(err)
			}

			if again.HTML != test.html {
				t.Errorf("expected the raw text to have the same formatting (expected=%q, received=%q)", test.html, again.HTML)
			}
		})
	}

	// None of these codes exist in Java Edition
	if res, err := formatting.Parse("\u00A7hA\u00A7pB\u00A7vC"); err != nil || res.Raw != "ABC" {
		t.Errorf("expected no formatting in Java Edition, received %+v (err=%v)", res, err)
	}
}

// flatten returns the formatting of every character, except for new lines as they do not have any.
func flatten(tree []formatting.Item) []string {
	var result []string

	for _, item := range tree {
		item.Decorators = slices.Sorted(slices.Values(item.Decorators))

		for _, char := range item.Text {
			if char == '\n' {
				continue
			}

			color := "none"

			if item.Color != nil {
				color = item.Color.ToHex()
			}

			result = append(result, fmt.Sprintf("%c %s %v", char, color, item.Decorators))
		}
	}

	return result
}

// The raw text has to represent the same formatting as everything else, so parsing it again must not change anything.
func TestParseRaw(t *testing.T) {
	var (
		random = rand.New(rand.NewSource(1))
		parts  = []string{"A", "B", "\n", "\u00A7r", "\u00A7c", "\u00A7a", "\u00A7l", "\u00A7o"}
	)

	randomText := func() string {
		result := ""

		for range random.Intn(8) {
			result += parts[random.Intn(len(parts))]
		}

		return result
	}

	for range 5000 {
		inputs := []any{
			randomText(),
			map[string]any{
				"text":  randomText(),
				"color": "gold",
				"bold":  random.Intn(2) == 0,
				"extra": []any{
					map[string]any{"text": "C\nD", "color": "reset", "italic": random.Intn(2) == 0},
					randomText(),
				},
			},
		}

		for _, input := range inputs {
			expected, err := formatting.Parse(input)

			if err != nil {
				t.Fatal(err)
			}

			received, err := formatting.Parse(expected.Raw)

			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(flatten(received.Tree), flatten(expected.Tree)) {
				t.Fatalf("%q: %q has a different formatting\nexpected: %v\nreceived: %v", input, expected.Raw, flatten(expected.Tree), flatten(received.Tree))
			}
		}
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
		{"hex colors", []any{children(map[string]any{"text": "A", "color": "#123456"}, receiveLimitBytes/60), children([]any{map[string]any{"text": "A", "color": "#123456"}, map[string]any{"text": "A", "color": "#654321"}}, receiveLimitBytes/60)}},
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
