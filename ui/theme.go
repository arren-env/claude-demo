package ui

import (
	"fmt"
	"strconv"

	"github.com/charmbracelet/lipgloss"
)

// Theme holds every colour the UI uses. Add a new theme by filling another
// Theme value; nothing else in the UI hard-codes colours.
type Theme struct {
	Name string

	Fg, Dim, Border, Title, Hi string // text, muted text, pane borders, pane titles, highlight (PC / current line)
	OK, Err                    string

	// Memory heat colours (what the CPU is doing right now).
	Fetch, Read, Write string
	// Memory region base colours (cold cells).
	Code, RAM, IO, VRAM string

	// Palette is the 16-colour VRAM palette, indexed by the low 4 bits of a pixel word
	// (names fixed by ISA §4.4).
	Palette [16]string
}

// GiftPhosphor is our own theme: green phosphor CRT with amber for "now",
// cyan for reads and hot pink for writes.
var GiftPhosphor = Theme{
	Name:   "GIFT phosphor",
	Fg:     "#C8FFE0",
	Dim:    "#3D6B57",
	Border: "#1F4D3C",
	Title:  "#39FF88",
	Hi:     "#FFB000",
	OK:     "#39FF88",
	Err:    "#FF5C5C",

	Fetch: "#39FF88",
	Read:  "#2DE2E6",
	Write: "#FF4FA0",

	Code: "#123326",
	RAM:  "#0E2A30",
	IO:   "#33260A",
	VRAM: "#26132B",

	Palette: [16]string{
		"#050A08", // 0 black
		"#E8FFF2", // 1 white
		"#FF4D4D", // 2 red
		"#FF8C1A", // 3 orange
		"#FFD23F", // 4 yellow
		"#39FF88", // 5 green
		"#9DFFC8", // 6 phosphor
		"#1FBFA0", // 7 teal
		"#2DE2E6", // 8 cyan
		"#3D8BFF", // 9 blue
		"#9B6BFF", // 10 violet
		"#E04FFF", // 11 magenta
		"#FF4FA0", // 12 pink
		"#9A6A3A", // 13 brown
		"#7F8F88", // 14 gray
		"#2F3A36", // 15 dark-gray
	},
}

// styles are the Lip Gloss styles built from a Theme once.
type styles struct {
	fg, dim, border, title, hi, ok, err, fetch, read, write lipgloss.Style
	hiLine                                                  lipgloss.Style // current source line: dark text on amber
}

func newStyles(t Theme) styles {
	c := func(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }
	return styles{
		fg:     c(t.Fg),
		dim:    c(t.Dim),
		border: c(t.Border),
		title:  c(t.Title).Bold(true),
		hi:     c(t.Hi).Bold(true),
		ok:     c(t.OK),
		err:    c(t.Err).Bold(true),
		fetch:  c(t.Fetch),
		read:   c(t.Read),
		write:  c(t.Write),
		hiLine: lipgloss.NewStyle().Foreground(lipgloss.Color(t.Palette[0])).Background(lipgloss.Color(t.Hi)),
	}
}

// rgb is a colour we can blend (for the memory glow fading out).
type rgb struct{ r, g, b float64 }

func parseHex(hex string) rgb {
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil || len(hex) != 7 {
		return rgb{}
	}
	return rgb{float64(v >> 16 & 0xFF), float64(v >> 8 & 0xFF), float64(v & 0xFF)}
}

func (c rgb) hex() string {
	return fmt.Sprintf("#%02X%02X%02X", uint8(c.r+0.5), uint8(c.g+0.5), uint8(c.b+0.5))
}

// lerp blends a toward b; t=0 is a, t=1 is b.
func lerp(a, b rgb, t float64) rgb {
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
