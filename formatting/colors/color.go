package colors

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// rgbFlag is set on every RGB color. It is larger than any character, so it can never be a part of a color code.
const rgbFlag Color = 1 << 24

// Color is a Minecraft color code type. It is either the character of a color code, or an RGB color.
type Color rune

var (
	// Black is Minecraft color code §0 (#000000).
	Black Color = '0'
	// DarkBlue is Minecraft color code §1 (#0000aa).
	DarkBlue Color = '1'
	// DarkGreen is Minecraft color code §2 (#00aa00).
	DarkGreen Color = '2'
	// DarkAqua is Minecraft color code §3 (#00aaaa).
	DarkAqua Color = '3'
	// DarkRed is Minecraft color code §4 (#aa0000).
	DarkRed Color = '4'
	// DarkPurple is Minecraft color code §5 (#aa00aa).
	DarkPurple Color = '5'
	// Gold is Minecraft color code §6 (#ffaa00).
	Gold Color = '6'
	// Gray is Minecraft color code §7 (#aaaaaa).
	Gray Color = '7'
	// DarkGray is Minecraft color code §8 (#555555).
	DarkGray Color = '8'
	// Blue is Minecraft color code §9 (#5555ff).
	Blue Color = '9'
	// Green is Minecraft color code §a (#55ff55).
	Green Color = 'a'
	// Aqua is Minecraft color code §b (#55ffff).
	Aqua Color = 'b'
	// Red is Minecraft color code §c (#ff5555).
	Red Color = 'c'
	// LightPurple is Minecraft color code §d (#ff55ff).
	LightPurple Color = 'd'
	// Yellow is Minecraft color code §e (#ffff55).
	Yellow Color = 'e'
	// White is Minecraft color code §f (#ffffff).
	White Color = 'f'
	// MinecoinGold is Minecraft color code §g (#ddd605).
	MinecoinGold Color = 'g'
	// MaterialQuartz is Bedrock Edition color code §h (#d9ccb8).
	MaterialQuartz Color = 'h'
	// MaterialIron is Bedrock Edition color code §i (#a9b4b7).
	MaterialIron Color = 'i'
	// MaterialNetherite is Bedrock Edition color code §j (#8f727d).
	MaterialNetherite Color = 'j'
	// MaterialRedstone is Bedrock Edition color code §m (#ee222c).
	MaterialRedstone Color = 'm'
	// MaterialCopper is Bedrock Edition color code §n (#c87363).
	MaterialCopper Color = 'n'
	// MaterialGold is Bedrock Edition color code §p (#ffbf1e).
	MaterialGold Color = 'p'
	// MaterialEmerald is Bedrock Edition color code §q (#13a045).
	MaterialEmerald Color = 'q'
	// MaterialDiamond is Bedrock Edition color code §s (#5fecff).
	MaterialDiamond Color = 's'
	// MaterialLapis is Bedrock Edition color code §t (#577bff).
	MaterialLapis Color = 't'
	// MaterialAmethyst is Bedrock Edition color code §u (#b66cdd).
	MaterialAmethyst Color = 'u'
	// MaterialResin is Bedrock Edition color code §v (#ff6a00).
	MaterialResin Color = 'v'
	// PartyBlue is Bedrock Edition color code §w (#8bb3ff).
	PartyBlue Color = 'w'
	// Unknown is an unknown parsed color.
	Unknown Color = '-'
)

// javaColors are the colors that have a code in Java Edition.
var javaColors = []Color{Black, DarkBlue, DarkGreen, DarkAqua, DarkRed, DarkPurple, Gold, Gray, DarkGray, Blue, Green, Aqua, Red, LightPurple, Yellow, White}

// Parse attempts to return a Color type based on a color code string, color name string, or a Color type itself.
func Parse(value any) (Color, bool) {
	switch value {
	case '0', "0", "black", Black:
		return Black, true
	case '1', "1", "dark_blue", DarkBlue:
		return DarkBlue, true
	case '2', "2", "dark_green", DarkGreen:
		return DarkGreen, true
	case '3', "3", "dark_aqua", DarkAqua:
		return DarkAqua, true
	case '4', "4", "dark_red", DarkRed:
		return DarkRed, true
	case '5', "5", "dark_purple", DarkPurple:
		return DarkPurple, true
	case '6', "6", "gold", Gold:
		return Gold, true
	case '7', "7", "gray", Gray:
		return Gray, true
	case '8', "8", "dark_gray", DarkGray:
		return DarkGray, true
	case '9', "9", "blue", Blue:
		return Blue, true
	case 'a', "a", "green", Green:
		return Green, true
	case 'b', "b", "aqua", Aqua:
		return Aqua, true
	case 'c', "c", "red", Red:
		return Red, true
	case 'd', "d", "light_purple", LightPurple:
		return LightPurple, true
	case 'e', "e", "yellow", Yellow:
		return Yellow, true
	case 'f', "f", "white", White:
		return White, true
	case 'g', "g", "minecoin_gold", MinecoinGold:
		return MinecoinGold, true
	default:
		// Any RGB color, which chat components support since Minecraft 1.16
		if text, ok := value.(string); ok && strings.HasPrefix(text, "#") {
			if rgb, err := strconv.ParseUint(text[1:], 16, 24); err == nil {
				return rgbFlag | Color(rgb), true
			}
		}

		return Unknown, false
	}
}

// ParseBedrock attempts to return a Color type in the same way as Parse(), but includes the colors that only exist in
// Bedrock Edition.
func ParseBedrock(value any) (Color, bool) {
	switch value {
	case 'h', "h", "material_quartz", MaterialQuartz:
		return MaterialQuartz, true
	case 'i', "i", "material_iron", MaterialIron:
		return MaterialIron, true
	case 'j', "j", "material_netherite", MaterialNetherite:
		return MaterialNetherite, true
	case 'm', "m", "material_redstone", MaterialRedstone:
		return MaterialRedstone, true
	case 'n', "n", "material_copper", MaterialCopper:
		return MaterialCopper, true
	case 'p', "p", "material_gold", MaterialGold:
		return MaterialGold, true
	case 'q', "q", "material_emerald", MaterialEmerald:
		return MaterialEmerald, true
	case 's', "s", "material_diamond", MaterialDiamond:
		return MaterialDiamond, true
	case 't', "t", "material_lapis", MaterialLapis:
		return MaterialLapis, true
	case 'u', "u", "material_amethyst", MaterialAmethyst:
		return MaterialAmethyst, true
	case 'v', "v", "material_resin", MaterialResin:
		return MaterialResin, true
	case 'w', "w", "party_blue", PartyBlue:
		return PartyBlue, true
	default:
		return Parse(value)
	}
}

// ToRaw returns the encoded Minecraft formatting of the color (§ + code). There are no codes for RGB colors, so this
// uses the one that looks the most like it instead.
func (c Color) ToRaw() string {
	if c&rgbFlag != 0 {
		c = slices.MinFunc(javaColors, func(a, b Color) int {
			return c.distance(a) - c.distance(b)
		})
	}

	return "\u00A7" + string(c)
}

// distance returns how different the color is from another one.
func (c Color) distance(other Color) int {
	r1, g1, b1 := c.rgb()
	r2, g2, b2 := other.rgb()

	return (r1-r2)*(r1-r2) + (g1-g2)*(g1-g2) + (b1-b2)*(b1-b2)
}

// rgb returns the red, green and blue values of the color.
func (c Color) rgb() (int, int, int) {
	value, _ := strconv.ParseInt(c.ToHex()[1:], 16, 32)

	return int(value >> 16), int(value >> 8 & 0xFF), int(value & 0xFF)
}

// ToHex returns the hex string of the color prefixed with a # symbol.
func (c Color) ToHex() string {
	if c&rgbFlag != 0 {
		return fmt.Sprintf("#%06x", int32(c&^rgbFlag))
	}

	switch c {
	case Black:
		return "#000000"
	case DarkBlue:
		return "#0000aa"
	case DarkGreen:
		return "#00aa00"
	case DarkAqua:
		return "#00aaaa"
	case DarkRed:
		return "#aa0000"
	case DarkPurple:
		return "#aa00aa"
	case Gold:
		return "#ffaa00"
	case Gray:
		return "#aaaaaa"
	case DarkGray:
		return "#555555"
	case Blue:
		return "#5555ff"
	case Green:
		return "#55ff55"
	case Aqua:
		return "#55ffff"
	case Red:
		return "#ff5555"
	case LightPurple:
		return "#ff55ff"
	case Yellow:
		return "#ffff55"
	case White:
		return "#ffffff"
	case MinecoinGold:
		return "#ddd605"
	case MaterialQuartz:
		return "#d9ccb8"
	case MaterialIron:
		return "#a9b4b7"
	case MaterialNetherite:
		return "#8f727d"
	case MaterialRedstone:
		return "#ee222c"
	case MaterialCopper:
		return "#c87363"
	case MaterialGold:
		return "#ffbf1e"
	case MaterialEmerald:
		return "#13a045"
	case MaterialDiamond:
		return "#5fecff"
	case MaterialLapis:
		return "#577bff"
	case MaterialAmethyst:
		return "#b66cdd"
	case MaterialResin:
		return "#ff6a00"
	case PartyBlue:
		return "#8bb3ff"
	default:
		return "#ffffff"
	}
}
