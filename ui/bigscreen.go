package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gift16/cpu"
	"gift16/isa"
)

// Big game screen (z): the 32×32 display drawn at twice the size (every
// pixel 2 columns × 1 row, so it stays square) with a slim side panel for
// the score, controls, CPU state, a mini memory map and the busiest code.

const (
	bigGridW = 64           // 32 pixels × 2 columns
	bigGridH = 32           // 32 pixels × 1 row
	bigDispW = bigGridW + 3 // pane border + left padding
)

// bigPixel is one VRAM pixel at 2× size: two full blocks in its colour.
func (m Model) bigPixel(c uint8) string {
	c &= 15
	if s, ok := m.cache.big[c]; ok {
		return s
	}
	s := lipgloss.NewStyle().Foreground(lipgloss.Color(m.th.Palette[c])).Render("██")
	m.cache.big[c] = s
	return s
}

// bigVRAMRows renders VRAM as 32 rows of 64 cells.
func (m Model) bigVRAMRows(s *cpu.CPU) []string {
	rows := make([]string, bigGridH)
	var b strings.Builder
	for y := 0; y < bigGridH; y++ {
		b.Reset()
		for x := 0; x < 32; x++ {
			b.WriteString(m.bigPixel(uint8(s.Mem[int(isa.VRAM)+y*32+x])))
		}
		rows[y] = b.String()
	}
	return rows
}

// hottest summarises the words [from, to) as one memory cell: the region of
// the first word, "used" if any word is non-zero, and the strongest heat.
func hottest(s *cpu.CPU, from, to int) cellLook {
	from, to = max(from, 0), min(to, isa.MemSize)
	if from >= to {
		return cellLook{region: 3}
	}
	best := look(s, from)
	for a := from + 1; a < to; a++ {
		c := look(s, a)
		best.used = best.used || c.used
		if c.level > best.level || (c.level == best.level && c.level > 0 && c.kind > best.kind) {
			best.level, best.kind = c.level, c.kind
		}
	}
	return best
}

// miniMemoryRows squeezes all 4096 words into cols × rows half-block cells
// (each cell shows the hottest of the words it covers).
func (m Model) miniMemoryRows(s *cpu.CPU, cols, rows int) []string {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	cells := cols * rows * 2
	per := (isa.MemSize + cells - 1) / cells
	out := make([]string, rows)
	var b strings.Builder
	for y := 0; y < rows; y++ {
		b.Reset()
		for x := 0; x < cols; x++ {
			top := ((2*y)*cols + x) * per
			bot := ((2*y+1)*cols + x) * per
			b.WriteString(m.memPair(hottest(s, top, top+per), hottest(s, bot, bot+per)))
		}
		out[y] = b.String()
	}
	return out
}

// viewBig is the body of the big game screen.
func (m Model) viewBig(bodyH int) string {
	s := m.mach.State()

	grid := m.bigVRAMRows(s)
	body := make([]string, 0, bodyH-2)
	for i := 0; i < (bodyH-2-bigGridH)/2; i++ { // centre vertically
		body = append(body, "")
	}
	body = append(body, grid...)
	name := ""
	if m.cur < len(m.progs) {
		name = m.progs[m.cur].Name
	}
	screen := m.pane("SCREEN 32×32 · 2× · "+name, body, bigDispW, bodyH)

	sideW := m.w - bigDispW // side panel takes the rest of the width
	gameH, cpuH, actH := 9, 5, 7
	memH := bodyH - gameH - cpuH - actH
	side := lipgloss.JoinVertical(lipgloss.Left,
		m.paneBigGame(sideW, gameH),
		m.paneBigCPU(sideW, cpuH),
		m.paneBigMemory(sideW, memH),
		m.paneBigActivity(sideW, actH))
	return lipgloss.JoinHorizontal(lipgloss.Top, screen, side)
}

func (m Model) paneBigGame(w, h int) string {
	s := m.mach.State()
	score := m.st.dim.Render("SCORE ") + m.st.hi.Render(fmt.Sprintf("%03d", s.Mem[0x800])) +
		m.st.dim.Render("   HIGH ") + m.st.read.Render(fmt.Sprintf("%03d", s.Mem[0x801]))
	if n := s.Mem[0x802]; n > 0 {
		score += m.st.dim.Render("   LEN ") + m.st.fg.Render(fmt.Sprint(n))
	}
	k := func(keys, what string) string {
		return m.st.hi.Render(fmt.Sprintf("%-11s", keys)) + m.st.fg.Render(what)
	}
	body := []string{
		score,
		"",
		k("←↑↓→ wasd", "move"),
		k("enter", "start / restart"),
		k("space", "pause   "+m.st.dim.Render("+/- clock speed")),
		k("z", "full view "+m.st.dim.Render("(source, registers, memory)")),
		k("? q", "help · quit"),
	}
	return m.pane("GAME", body, w, h)
}

func (m Model) paneBigCPU(w, h int) string {
	s := m.mach.State()
	flag := func(on bool, n string) string {
		if on {
			return m.st.hi.Render("●" + n)
		}
		return m.st.dim.Render("○" + n)
	}
	in := m.st.dim.Render("IN ") + m.st.fg.Render("—")
	if top := m.topRoutines(1); len(top) > 0 {
		in = m.st.dim.Render("IN ") + m.st.fg.Render(top[0].name) + m.st.dim.Render(fmt.Sprintf(" · %.0f%% of the time", top[0].share*100))
	}
	body := []string{
		m.st.dim.Render("clock ") + m.st.hi.Render(m.speedLabel()) + m.st.dim.Render("   ") +
			m.st.fg.Render(humanIPS(m.ips)) + m.st.dim.Render(" IPS   instr ") + m.st.fg.Render(fmt.Sprint(s.Cycles)),
		in,
		m.st.dim.Render("PC ") + m.st.hi.Render(fmt.Sprintf("%04X", s.PC)) + m.st.dim.Render("  SP ") +
			m.st.fg.Render(fmt.Sprintf("%04X", s.SP)) + "  " + flag(s.Z, "Z") + " " + flag(s.N, "N") + " " + flag(s.C, "C"),
	}
	return m.pane("CPU", body, w, h)
}

func (m Model) paneBigMemory(w, h int) string {
	cols := min(w-3, 64)
	rows := min(max(h-3, 1), 16)
	body := m.miniMemoryRows(m.mach.State(), cols, rows)
	per := (isa.MemSize + cols*rows*2 - 1) / (cols * rows * 2)
	body = append(body, m.st.fetch.Render("● fetch ")+m.st.read.Render("● read ")+m.st.write.Render("● write")+
		m.st.dim.Render(fmt.Sprintf("  %d words/cell", per)))
	return m.pane("MEMORY 4096 words", body, w, h)
}

func (m Model) paneBigActivity(w, h int) string {
	body := []string{}
	for _, r := range m.topRoutines(h - 2) {
		note := ""
		if r.waits {
			note = m.st.read.Render(" waiting")
		}
		body = append(body, m.st.fg.Render(fmt.Sprintf("%-12.12s", r.name))+
			m.st.dim.Render(fmt.Sprintf(" %3.0f×/s", r.perSec))+m.st.hi.Render(fmt.Sprintf(" %3.0f%%", r.share*100))+note)
	}
	if len(body) == 0 {
		body = append(body, m.st.dim.Render("collecting samples…"))
	}
	return m.pane("BUSIEST CODE · last second", body, w, h)
}
