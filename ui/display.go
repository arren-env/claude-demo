package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gift16/cpu"
	"gift16/isa"
)

// pixelPair draws two stacked VRAM pixels in one terminal cell:
// "▀" with the top colour as foreground and the bottom colour as background.
// Rendered cells are cached, since only 16×16 combinations exist.
func (m Model) pixelPair(top, bottom uint8) string {
	key := [2]uint8{top & 15, bottom & 15}
	if s, ok := pixelCache[key]; ok {
		return s
	}
	p := m.th.Palette
	st := lipgloss.NewStyle().Foreground(lipgloss.Color(p[key[0]]))
	ch := "█"
	if key[0] != key[1] {
		st = st.Background(lipgloss.Color(p[key[1]]))
		ch = "▀"
	}
	s := st.Render(ch)
	pixelCache[key] = s
	return s
}

var pixelCache = map[[2]uint8]string{}

// vramRows renders the 32×32 VRAM as 16 rows of 32 half-block cells.
func (m Model) vramRows(s *cpu.CPU) []string {
	rows := make([]string, 16)
	var b strings.Builder
	for y := 0; y < 16; y++ {
		b.Reset()
		for x := 0; x < 32; x++ {
			top := s.Mem[int(isa.VRAM)+(2*y)*32+x]
			bot := s.Mem[int(isa.VRAM)+(2*y+1)*32+x]
			b.WriteString(m.pixelPair(uint8(top), uint8(bot)))
		}
		rows[y] = b.String()
	}
	return rows
}
