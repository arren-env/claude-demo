package ui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"gift16/cpu"
	"gift16/isa"
)

const pixelSide = 32

type pixelInspector struct {
	active bool
	x, y   int
}

func (p pixelInspector) addr() uint16 {
	return isa.VRAM + uint16(p.y*pixelSide+p.x)
}

// A terminal cell holds two pixels or two memory words. Mark the selected half.
func (m Model) inspectCell(top bool, otherColor string) string {
	mark := "▁"
	if top {
		mark = "▔"
	}
	return m.st.hi.Background(lipgloss.Color(otherColor)).Render(mark)
}

func (m *Model) inspectPixel() {
	const center = pixelSide / 2
	m.pixel = pixelInspector{active: true, x: center, y: center}
	mem := &m.mach.State().Mem
	best := pixelSide * 2
	for y := range pixelSide {
		for x := range pixelSide {
			if mem[int(isa.VRAM)+y*pixelSide+x]&15 == 0 {
				continue
			}
			dx, dy := x-center, y-center
			if distance := max(dx, -dx) + max(dy, -dy); distance < best {
				best, m.pixel.x, m.pixel.y = distance, x, y
			}
		}
	}
}

func (p *pixelInspector) key(key string) {
	switch key {
	case "i", "esc":
		p.active = false
	case "up", "w":
		p.y = max(p.y-1, 0)
	case "down", "s":
		p.y = min(p.y+1, pixelSide-1)
	case "left", "a":
		p.x = max(p.x-1, 0)
	case "right", "d":
		p.x = min(p.x+1, pixelSide-1)
	}
}

func (m Model) panePixel(w, h int) string {
	addr := m.pixel.addr()
	state := m.mach.State()
	value := state.Mem[addr]
	body := []string{
		m.st.hi.Render(fmt.Sprintf("◈ (%02d, %02d)   VRAM 0x%03X", m.pixel.x, m.pixel.y, addr)),
		m.st.fg.Render(fmt.Sprintf("Value 0x%04X   palette %d", value, value&15)),
		"",
	}
	if write, ok := state.LastPixelWrite(addr); ok {
		from := fmt.Sprintf("Last writer 0x%03X", write.PC)
		if line := m.prog.AddrToLine[write.PC]; line > 0 {
			from += fmt.Sprintf(" · source line %d", line)
		}
		text, _ := cpu.Disassemble(write.Words[:], 0)
		body = append(body, m.st.hi.Render(from), m.st.fg.Render(text))
	} else {
		body = append(body, m.st.dim.Render("No write yet"))
	}
	return m.pane("INSPECT PIXEL", body, w, h)
}
