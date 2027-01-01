package formatting

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/mcstatus-io/mcutil/v4/formatting/colors"
	"github.com/mcstatus-io/mcutil/v4/formatting/decorators"
)

// Result is a parsed structure of any Minecraft string encoded with color codes or format codes.
type Result struct {
	Tree  []Item `json:"-"`
	Raw   string `json:"raw"`
	Clean string `json:"clean"`
	HTML  string `json:"html"`
}

// decoratorProperties are the names of the properties for each decorator. They are in a fixed order, as the order of a
// map is random and would make the result different each time.
var decoratorProperties = slices.Sorted(maps.Keys(decorators.PropertyMap))

// style is the formatting of a chat component, which its child components inherit.
type style struct {
	Color      *colors.Color
	Decorators []decorators.Decorator
}

// Parse parses the formatting of any string or Chat object.
func Parse(input any) (*Result, error) {
	return ParseContext(context.Background(), input)
}

// ParseContext parses the formatting of any string or Chat object, and returns the error of the context
// if it is done before all of the input is read.
func ParseContext(ctx context.Context, input any) (*Result, error) {
	tree, _, err := parseAny(ctx, make([]Item, 0), input, style{Decorators: make([]decorators.Decorator, 0)})

	if err != nil {
		return nil, err
	}

	return newResult(tree, false), nil
}

// ParseBedrock parses the formatting of any string from Bedrock Edition. It has more colors than Java Edition, which also
// do not reset any other formatting.
func ParseBedrock(text string) (*Result, error) {
	tree, err := parseString(context.Background(), make([]Item, 0), text, style{Decorators: make([]decorators.Decorator, 0)}, true)

	if err != nil {
		return nil, err
	}

	return newResult(tree, true), nil
}

// newResult returns the result with the items in every format.
func newResult(tree []Item, isBedrock bool) *Result {
	tree = cleanupTree(tree)

	return &Result{
		Tree:  tree,
		Raw:   toRaw(tree, isBedrock),
		Clean: toClean(tree),
		HTML:  toHTML(tree),
	}
}

// parseAny appends the items of a string or chat component to the result, and returns its style as well. Every
// component appends to the same list, as copying the items of each child into its parent is quadratic when they are
// deeply nested.
func parseAny(ctx context.Context, result []Item, input any, parent style) ([]Item, style, error) {
	if err := ctx.Err(); err != nil {
		return nil, style{}, err
	}

	switch value := input.(type) {
	case map[string]any:
		{
			var (
				current style = inheritStyle(parent, value)
				err     error
			)

			// Only add a new item if there is text in this component, since it is useless
			// to push a new item that has no displayable text.
			switch value["text"].(type) {
			case string, bool, float64:
				if result, _, err = parseAny(ctx, result, value["text"], current); err != nil {
					return nil, style{}, err
				}
			}

			// Iterate over the child components and pass the style of the current component to
			// them so they can inherit it.
			if extra, ok := value["extra"].([]any); ok {
				for _, child := range extra {
					if result, _, err = parseAny(ctx, result, child, current); err != nil {
						return nil, style{}, err
					}
				}
			}

			return result, current, nil
		}
	case []any:
		{
			// A list is the same as its first component having the rest of them as its child components, so they
			// all inherit the style of the first one.
			var (
				current style = parent
				err     error
			)

			for i, child := range value {
				if i == 0 {
					result, current, err = parseAny(ctx, result, child, parent)
				} else {
					result, _, err = parseAny(ctx, result, child, current)
				}

				if err != nil {
					return nil, style{}, err
				}
			}

			return result, current, nil
		}
	case string:
		{
			// It is possible that a child value of an "extra" property on a chat component may be a string and
			// not another chat component, so the parents' style must be inherited on this string as well.
			// See: https://github.com/mcstatus-io/mcutil/issues/6
			result, err := parseString(ctx, result, value, parent, false)

			return result, parent, err
		}
	case bool, float64:
		{
			// Any other primitive value is displayed in the same way as it is written in JSON
			text, err := json.Marshal(value)

			if err != nil {
				return nil, style{}, err
			}

			result, err := parseString(ctx, result, string(text), parent, false)

			return result, parent, err
		}
	case nil:
		{
			// The description of a status is optional
			return result, parent, nil
		}
	default:
		return nil, style{}, fmt.Errorf("format: unexpected input type: %+v", input)
	}
}

// parseString appends the items of a string to the result. Items with an empty text are never added, as they
// do not do anything to the result other than just wasting space.
func parseString(ctx context.Context, result []Item, value string, inherited style, isBedrock bool) ([]Item, error) {
	if strings.Contains(value, "\u00A7") {
		// This string uses the old text-based approach to formatting the resulting string, so the
		// text must be 'scanned' over instead. Using a color formatting code resets all formatting
		// and uses the color code for the proceeding text, while using a decorator formatting code
		// (bold, italics, etc.) will apply that property without resetting the proceeding text.
		// Using '§r' will reset the text to the style of the chat component that it belongs to, as
		// well as a new line ('\n').

		var (
			base Item = Item{
				Color: inherited.Color,
				// Items must never append to the decorators of another one
				Decorators: slices.Clip(inherited.Decorators),
			}
			item Item = base
			text strings.Builder
			r    *strings.Reader = strings.NewReader(value)
		)

		// Bedrock Edition uses the codes of some decorators for a color instead, as it does not have
		// those decorators.
		parseColor := colors.Parse

		if isBedrock {
			parseColor = colors.ParseBedrock
		}

		// Adds the current item to the list of items if there is any text on it.
		pushItem := func() {
			if text.Len() < 1 {
				return
			}

			item.Text = text.String()
			result = append(result, item)

			text.Reset()
		}

		// Iterate over the string as long as there still is text to be processed.
		for r.Len() > 0 {
			// Read the next character from the reader.
			char, n, err := r.ReadRune()

			if err != nil {
				return nil, err
			}

			if n < 1 {
				break
			}

			// If the character read is a new-line, push the current item onto the
			// list of items, and set the current one to a new line item with no
			// properties of its own.
			if char == '\n' {
				pushItem()

				item = base

				text.WriteRune(char)

				continue
			}

			// If the current character is also not a formatting code ('§'), add it
			// to the current item text without doing anything else.
			if char != '\u00A7' {
				text.WriteRune(char)

				continue
			}

			if err := ctx.Err(); err != nil {
				return nil, err
			}

			// Ignore a '§' at the very end of the string, as there is no code after it
			// to apply. The game does not display it either.
			if r.Len() < 1 {
				break
			}

			// Since we now know that formatting is being used, read the next character
			// to check what formatting to apply.
			code, _, err := r.ReadRune()

			if err != nil {
				return nil, err
			}

			// The game does not differentiate between lowercase and uppercase codes either
			code = unicode.ToLower(code)

			color, isColor := parseColor(code)
			decorator, isDecorator := decorators.Parse(code)

			switch {
			case isColor:
				{
					// Push the current item into the list of items if there is
					// any text on it, before attempting to apply the color to
					// the remaining text.
					pushItem()

					item.Color = &color

					// A color also resets the decorators, except for in Bedrock Edition.
					if !isBedrock {
						item.Decorators = make([]decorators.Decorator, 0)
					}

					break
				}
			case isDecorator:
				{
					// Repeating a decorator has no effect, and would otherwise let the list
					// of decorators on every item grow without a limit.
					if contains(item.Decorators, decorator) {
						break
					}

					// If the current item has no text, there is no point in doing anything
					// else except just pushing the decorator to the item.
					if text.Len() == 0 {
						item.Decorators = append(item.Decorators, decorator)

						break
					}

					// Push the current item into the list of items before
					// creating another item that uses this decorator.
					pushItem()

					// Reset the current item to use a clone of the current
					// item that has the new decorator.
					item = Item{
						Color:      item.Color,
						Decorators: append(item.Decorators, decorator),
					}

					break
				}
			case code == 'r':
				{
					// Append the current item onto the list of items.
					pushItem()

					// Reset the current item to have no color or decorators of its own.
					item = base

					break
				}
			}
		}

		pushItem()

		return result, nil
	}

	if len(value) < 1 {
		return result, nil
	}

	return append(result, Item{
		Text:       value,
		Color:      inherited.Color,
		Decorators: inherited.Decorators,
	}), nil
}

func parseBool(value any) bool {
	// Although bool is the most common form of a boolean value used in the chat
	// component type, the standard is not properly documented and several types
	// are used out in the wild. We must support them all, even if I have never
	// seen integers used, does not hurt to add them /shrug

	switch v := value.(type) {
	case bool:
		return v
	case string:
		return strings.ToLower(v) == "true"
	case int, uint, int8, uint8, int16, uint16, int32, uint32, int64, uint64, float32, float64, json.Number:
		// Comparing the value itself would only be equal if it has the same type
		return fmt.Sprint(v) == "1"
	default:
		return false
	}
}

// inheritStyle returns the style of a chat component, which is the style of its parent with any formatting
// properties of its own applied on top. Only the parsed style is passed on, as inheriting the properties
// themselves copies and parses everything on the parent again for every child.
func inheritStyle(parent style, component map[string]any) style {
	result := style{
		Color:      parent.Color,
		Decorators: make([]decorators.Decorator, 0),
	}

	// Color
	if rawColor, ok := component["color"]; ok {
		result.Color = nil

		if parsed, ok := colors.Parse(rawColor); ok {
			result.Color = &parsed
		}
	}

	// Decorators
	for _, property := range decoratorProperties {
		decorator := decorators.PropertyMap[property]
		enabled := contains(parent.Decorators, decorator)

		if value, ok := component[property]; ok {
			enabled = parseBool(value)
		}

		if enabled {
			result.Decorators = append(result.Decorators, decorator)
		}
	}

	return result
}

// cleanupTree merges any neighboring items that have the same formatting.
func cleanupTree(result []Item) []Item {
	newResult := make([]Item, 0)

	for i := 0; i < len(result); {
		var (
			item Item = result[i]
			text strings.Builder
		)

		for ; i < len(result) && result[i].IsSameAs(item); i++ {
			text.WriteString(result[i].Text)
		}

		item.Text = text.String()
		newResult = append(newResult, item)
	}

	return newResult
}
