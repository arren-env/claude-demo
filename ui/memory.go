package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gift16/cpu"
)

const heatLevels = 8 // glow is quantised so rendered cells can be cached

// cellLook is what one memory word looks like right now.
type cellLook struct {
	region uint8 // 0 code, 1 ram, 2 i/o, 3 vram
	used   bool  // word is non-zero (shows where the program lives)
	kind   uint8 // 0 fetch, 1 read, 2 write (strongest heat wins)
	level  uint8 // 0 = cold … heatLevels-1 = just touched
}

func region(addr int) uint8 {
	switch {
	case addr < 0x800:
		return 0
	case addr < 0xBF0:
		return 1
	case addr < 0xC00:
		return 2
	}
	return 3
}

func look(s *cpu.CPU, addr int) cellLook {
	c := cellLook{region: region(addr), used: s.Mem[addr] != 0}
	f, r, w := s.Heat.Fetch[addr], s.Heat.Read[addr], s.Heat.Write[addr]
	hot := f
	if r > hot {
		hot, c.kind = r, 1
	}
	if w >= hot && w > 0 {
		hot, c.kind = w, 2
	}
	c.level = uint8(int(hot) * (heatLevels - 1) / 255)
	return c
}

// cellColour blends the region's cold colour toward the heat colour.
func (m Model) cellColour(c cellLook) string {
	base := parseHex([4]string{m.th.Code, m.th.RAM, m.th.IO, m.th.VRAM}[c.region])
	if c.used {
		base = lerp(base, parseHex(m.th.Dim), 0.45)
	}
	if c.level == 0 {
		return base.hex()
	}
	heat := parseHex([3]string{m.th.Fetch, m.th.Read, m.th.Write}[c.kind])
	return lerp(base, heat, float64(c.level)/float64(heatLevels-1)).hex()
}

func (m Model) memPair(top, bot cellLook) string {
	key := [2]cellLook{top, bot}
	if s, ok := m.cache.mem[key]; ok {
		return s
	}
	s := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.cellColour(top))).
		Background(lipgloss.Color(m.cellColour(bot))).
		Render("▀")
	m.cache.mem[key] = s
	return s
}

// memoryRows renders 4096 words as 32 rows × 64 half-block cells:
// cell (x, y) shows word (2y)*64+x on top and (2y+1)*64+x below.
func (m Model) memoryRows(s *cpu.CPU) []string {
	rows := make([]string, 32)
	selected := int(m.pixel.addr())
	var b strings.Builder
	for y := 0; y < 32; y++ {
		b.Reset()
		for x := 0; x < 64; x++ {
			top, bottom := (2*y)*64+x, (2*y+1)*64+x
			if m.pixel.active && (selected == top || selected == bottom) {
				topSelected := selected == top
				other := top
				if topSelected {
					other = bottom
				}
				b.WriteString(m.inspectCell(topSelected, m.cellColour(look(s, other))))
				continue
			}
			b.WriteString(m.memPair(look(s, top), look(s, bottom)))
		}
		rows[y] = b.String()
	}
	return rows
}
