package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gift16/cpu"
	"gift16/isa"
)

// Board view (z): the game board fills the left half of the screen, drawn
// as large as fits with square pixels (s columns × s half-rows per pixel),
// and the right half shows the score, controls, CPU state, a memory map and
// the busiest code. z switches to the full developer view and back.

// WithBigScreen starts games in the board view (cmd/gift16 uses it).
func WithBigScreen() Option { return func(m *Model) { m.big = true } }

// boardW is the width of the board pane: exactly the left half.
func (m Model) boardW() int { return m.w / 2 }

// boardScale is how many columns (and half-rows) each pixel gets: the
// largest that fits inside the board pane, at least 1.
func (m Model) boardScale() int {
	bodyH := m.h - 2
	return max(1, min((m.boardW()-3)/32, 2*(bodyH-2)/32))
}

// bigVRAMRows renders VRAM with each pixel scale columns wide and scale
// half-rows tall, using ▀ (top half fg, bottom half bg) so odd scales work.
func (m Model) bigVRAMRows(s *cpu.CPU, scale int) []string {
	scale = max(scale, 1)
	halfRows := 32 * scale
	rows := make([]string, (halfRows+1)/2)
	var b strings.Builder
	px := func(hr, col int) uint8 {
		if hr >= halfRows {
			return 0
		}
		return uint8(s.Mem[int(isa.VRAM)+(hr/scale)*32+col/scale])
	}
	for r := range rows {
		b.Reset()
		for c := 0; c < 32*scale; c++ {
			b.WriteString(m.pixelPair(px(2*r, c), px(2*r+1, c)))
		}
		rows[r] = b.String()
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

// viewBig is the body of the board view: board left half, panels right half.
func (m Model) viewBig(bodyH int) string {
	s := m.mach.State()
	bw := m.boardW()
	scale := m.boardScale()
	grid := m.bigVRAMRows(s, scale)
	gridW := 32 * scale
	padL := strings.Repeat(" ", max((bw-3-gridW)/2, 0)) // centre horizontally
	body := make([]string, 0, bodyH-2)
	for i := 0; i < (bodyH-2-len(grid))/2; i++ { // centre vertically
		body = append(body, "")
	}
	for _, r := range grid {
		body = append(body, padL+r)
	}
	name := ""
	if m.cur < len(m.progs) {
		name = m.progs[m.cur].Name
	}
	board := m.pane(fmt.Sprintf("BOARD %d× · %s", scale, name), body, bw, bodyH)

	sideW := m.w - bw
	gameH, cpuH := 9, 6
	actH := max(7, bodyH/4)
	memH := bodyH - gameH - cpuH - actH
	side := lipgloss.JoinVertical(lipgloss.Left,
		m.paneBigGame(sideW, gameH),
		m.paneBigCPU(sideW, cpuH),
		m.paneBigMemory(sideW, memH),
		m.paneBigActivity(sideW, actH))
	return lipgloss.JoinHorizontal(lipgloss.Top, board, side)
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
		k("z", "developer view "+m.st.dim.Render("(source, disassembly, full memory)")),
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
		m.bigRegs(),
		m.st.dim.Render("PC ") + m.st.hi.Render(fmt.Sprintf("%04X", s.PC)) + m.st.dim.Render("  SP ") +
			m.st.fg.Render(fmt.Sprintf("%04X", s.SP)) + "  " + flag(s.Z, "Z") + " " + flag(s.N, "N") + " " + flag(s.C, "C"),
	}
	return m.pane("CPU", body, w, h)
}

func (m Model) paneBigMemory(w, h int) string {
	cols := min(w-3, 64)
	rows := min(max(h-3, 1), 32) // up to one word per cell on tall screens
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

// bigRegs is R0–R7 on one line for the board view's CPU pane.
func (m Model) bigRegs() string {
	st := m.mach.State()
	var parts []string
	for i, r := range st.R {
		parts = append(parts, m.st.dim.Render(fmt.Sprintf("R%d ", i))+m.st.fg.Render(fmt.Sprintf("%04X", r)))
	}
	return strings.Join(parts, " ")
}
