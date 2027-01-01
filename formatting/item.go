package formatting

import (
	"fmt"
	"html"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/mcstatus-io/mcutil/v4/formatting/colors"
	"github.com/mcstatus-io/mcutil/v4/formatting/decorators"
)

// Item is a single formatting item that contains a color and any optional formatting controls.
type Item struct {
	Text       string                 `json:"text"`
	Color      *colors.Color          `json:"color,omitempty"`
	Decorators []decorators.Decorator `json:"decorators"`
}

// Raw returns the Minecraft encoding of the formatting (§ + formatting codes/color + text).
func (i Item) Raw() string {
	codes := ""

	if i.Color != nil {
		codes += i.Color.ToRaw()
	}

	for _, decorator := range i.Decorators {
		codes += decorator.ToRaw()
	}

	// A new line resets the formatting, so the codes have to be repeated on every line.
	return codes + strings.ReplaceAll(i.Text, "\n", "\n"+codes)
}

// Clean returns the text only of the formatting item.
func (i Item) Clean() string {
	return i.Text
}

// HTML returns the HTML representation of the format item.
// A <span> tag is used as well as the style and class attributes.
// Obfuscation is encoded as a class with the name 'minecraft-format-obfuscated'.
func (i Item) HTML() string {
	classes := make([]string, 0)

	styles := map[string]string{}

	if i.Color != nil {
		styles["color"] = i.Color.ToHex()
	}

	for _, decorator := range i.Decorators {
		switch decorator {
		case decorators.Obfuscated:
			{
				classes = append(classes, "minecraft-format-obfuscated")

				break
			}
		case decorators.Bold:
			{
				styles["font-weight"] = "bold"

				break
			}
		case decorators.Strikethrough:
			{
				if _, ok := styles["text-decoration"]; ok {
					styles["text-decoration"] += " "
				}

				styles["text-decoration"] += "line-through"

				break
			}
		case decorators.Underlined:
			{
				if _, ok := styles["text-decoration"]; ok {
					styles["text-decoration"] += " "
				}

				styles["text-decoration"] += "underline"

				break
			}
		case decorators.Italic:
			{
				styles["font-style"] = "italic"

				break
			}
		}
	}

	var (
		rawClass string = ""
		rawStyle string = ""
	)

	if len(classes) > 0 {
		rawClass = fmt.Sprintf(" class=\"%s\"", strings.Join(classes, " "))
	}

	if len(styles) > 0 {
		styleData := ""

		// The order of a map is random, which would make the result different each time
		for _, k := range slices.Sorted(maps.Keys(styles)) {
			styleData += fmt.Sprintf("%s: %s;", k, styles[k])
		}

		rawStyle = fmt.Sprintf(" style=\"%s\"", styleData)
	}

	return fmt.Sprintf("<span%s%s>%s</span>", rawClass, rawStyle, html.EscapeString(i.Text))
}

// IsSameAs returns whether the formatting is identical to another
// item.
func (i Item) IsSameAs(j Item) bool {
	if !reflect.DeepEqual(i.Color, j.Color) || len(i.Decorators) != len(j.Decorators) {
		return false
	}

	for _, a := range i.Decorators {
		if !contains(j.Decorators, a) {
			return false
		}
	}

	for _, a := range j.Decorators {
		if !contains(i.Decorators, a) {
			return false
		}
	}

	return true
}

func toRaw(tree []Item, isBedrock bool) string {
	var result strings.Builder

	for i, v := range tree {
		if i > 0 && needsReset(tree[i-1], v, isBedrock) {
			result.WriteString("\u00A7r")
		}

		result.WriteString(v.Raw())
	}

	return result.String()
}

// needsReset returns whether any formatting of the previous item would also apply to the next one, unless it is reset
// in between them.
func needsReset(previous, next Item, isBedrock bool) bool {
	// A new line already resets everything before it, and so does a color in Java Edition
	if strings.HasPrefix(next.Text, "\n") || (next.Color != nil && !isBedrock) {
		return false
	}

	if previous.Color != nil && next.Color == nil {
		return true
	}

	return slices.ContainsFunc(previous.Decorators, func(decorator decorators.Decorator) bool {
		return !contains(next.Decorators, decorator)
	})
}

func toClean(tree []Item) string {
	var result strings.Builder

	for _, v := range tree {
		result.WriteString(v.Clean())
	}

	return result.String()
}

func toHTML(tree []Item) string {
	var result strings.Builder

	result.WriteString("<span>")

	for _, v := range tree {
		result.WriteString(v.HTML())
	}

	result.WriteString("</span>")

	return result.String()
}

func contains[T comparable](arr []T, v T) bool {
	for _, a := range arr {
		if a == v {
			return true
		}
	}

	return false
}
