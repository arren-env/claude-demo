// Package ui is the Bubble Tea terminal app. Owner: P3.
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"gift16/asm"
	"gift16/cpu"
)

// Machine is what the UI needs; *cpu.CPU and the mock both satisfy it.
type Machine interface {
	Reset()
	Load([]uint16, uint16)
	Step() []cpu.Access
	Run(int) int
	SetKey(uint16)
	Tick()
	State() *cpu.CPU
}

var _ Machine = (*cpu.CPU)(nil)

// Program is one bundled source file the user can pick.
type Program struct{ Name, Src string }

// Layout thresholds (plan §3).
const (
	fullW, fullH       = 160, 45
	compactW, compactH = 100, 36

	middleW = 52 // display + registers column
	rightW  = 68 // memory + disassembly column (64 cells + border + padding)
	dispH   = 18 // 16 half-block rows + border
	memH    = 35 // 32 half-block rows + legend + border

	fps            = 60
	stepsPerFrame  = 34 // ≈ 2 kHz until P3.5 adds the speed control
	heatDecayFrame = 12
)

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(time.Second/fps, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Model is the whole UI state.
type Model struct {
	mach    Machine
	progs   []Program
	cur     int
	prog    asm.Program
	srcLine []string

	w, h    int
	running bool

	th Theme
	st styles
}

// New builds the UI around a machine and the list of bundled programs.
func New(m Machine, progs []Program) tea.Model {
	md := Model{mach: m, progs: progs, running: true, th: GiftPhosphor}
	md.st = newStyles(md.th)
	md.load(0)
	return md
}

// load assembles program i and loads it into a freshly reset machine.
func (m *Model) load(i int) {
	m.mach.Reset()
	if i < 0 || i >= len(m.progs) {
		return
	}
	m.cur = i
	m.srcLine = strings.Split(strings.TrimRight(m.progs[i].Src, "\n"), "\n")
	m.prog = asm.Assemble(m.progs[i].Src)
	if len(m.prog.Errors) == 0 && len(m.prog.Words) > 0 {
		m.mach.Load(m.prog.Words, 0)
	}
}

func (m Model) Init() tea.Cmd { return tick() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case " ":
			m.running = !m.running
		}
	case tickMsg:
		m.mach.Tick()
		if m.running && !m.mach.State().Halted {
			m.mach.Run(stepsPerFrame)
		}
		m.mach.State().Heat.Decay(heatDecayFrame)
		return m, tick()
	}
	return m, nil
}

// ---------------------------------------------------------------- views

func (m Model) View() string {
	switch {
	case m.w <= 0 || m.h <= 0:
		return ""
	case m.w < compactW || m.h < compactH:
		return m.viewResize()
	}
	full := m.w >= fullW && m.h >= fullH
	bodyH := m.h - 2 // header + footer

	var cols []string
	if full {
		leftW := m.w - middleW - rightW
		cols = []string{
			m.paneSource(leftW, bodyH),
			m.columnMiddle(bodyH),
			lipgloss.JoinVertical(lipgloss.Left,
				m.paneMemory(rightW, memH),
				m.paneDisasm(rightW, bodyH-memH)),
		}
	} else {
		cols = []string{m.paneSource(m.w-middleW, bodyH), m.columnMiddle(bodyH)}
	}
	return strings.Join([]string{
		m.header(),
		lipgloss.JoinHorizontal(lipgloss.Top, cols...),
		m.footer(),
	}, "\n")
}

func (m Model) viewResize() string {
	lines := []string{
		m.st.title.Render("GIFT-16"),
		"",
		m.st.hi.Render("Please resize the terminal"),
		m.st.fg.Render(fmt.Sprintf("to at least %d×%d (best %d×%d)", compactW, compactH, fullW, fullH)),
		m.st.dim.Render(fmt.Sprintf("now %d×%d", m.w, m.h)),
	}
	if len(lines) > m.h {
		lines = lines[len(lines)-m.h:] // keep the size line on very short terminals
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.w, "")
	}
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
}

func (m Model) header() string {
	s := m.mach.State()
	state := m.st.ok.Render("▶ RUNNING")
	switch {
	case s.Fault != "":
		state = m.st.err.Render("■ FAULT " + s.Fault)
	case s.Halted:
		state = m.st.err.Render("■ HALTED")
	case !m.running:
		state = m.st.hi.Render("❚❚ PAUSED")
	}
	left := m.st.title.Render(" ◆ GIFT-16 ") + m.st.dim.Render("│ ") + state
	right := m.st.dim.Render("clock ") + m.st.fg.Render(fmt.Sprintf("%d Hz", stepsPerFrame*fps)) +
		m.st.dim.Render("   instr ") + m.st.fg.Render(fmt.Sprintf("%d", s.Cycles)) +
		m.st.dim.Render("   frame ") + m.st.fg.Render(fmt.Sprintf("%d", s.Frame)) + " "
	gap := m.w - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 1 {
		return fit(left, m.w)
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) footer() string {
	keys := []string{"space run/pause", "s step", "+/- speed", "r reset", "p program", "e edit", "? help", "q quit"}
	return fit(" "+m.st.dim.Render(strings.Join(keys, " · ")), m.w)
}

func (m Model) columnMiddle(h int) string {
	return lipgloss.JoinVertical(lipgloss.Left,
		m.paneDisplay(middleW, dispH),
		m.paneRegisters(middleW, h-dispH))
}

func (m Model) paneSource(w, h int) string {
	name := "SOURCE"
	if m.cur < len(m.progs) {
		name = m.progs[m.cur].Name
	}
	pcLine := m.prog.AddrToLine[m.mach.State().PC] // 0 = unknown
	inner := h - 2
	body := make([]string, 0, inner)
	start := 0
	if pcLine > inner/2 {
		start = pcLine - inner/2
	}
	for i := start; i < len(m.srcLine) && len(body) < inner-1; i++ {
		n := i + 1
		num := fmt.Sprintf("%4d ", n)
		if n == pcLine {
			body = append(body, m.st.hiLine.Render(fit("▶"+num+m.srcLine[i], w-3)))
			continue
		}
		body = append(body, m.st.dim.Render(" "+num)+m.st.fg.Render(m.srcLine[i]))
	}
	for len(body) < inner-1 {
		body = append(body, "")
	}
	if n := len(m.prog.Errors); n > 0 {
		body = append(body, m.st.err.Render(fmt.Sprintf("✗ %d errors", n)))
	} else {
		body = append(body, m.st.ok.Render(fmt.Sprintf("✓ %d words · 0 errors", len(m.prog.Words))))
	}
	return m.pane(name, body, w, h)
}

func (m Model) paneDisplay(w, h int) string {
	s := m.mach.State()
	grid := m.vramRows(s)
	side := []string{
		m.st.dim.Render("SCORE"), m.st.hi.Render(fmt.Sprintf("%03d", s.Mem[0x800])), "",
		m.st.dim.Render("HIGH"), m.st.read.Render(fmt.Sprintf("%03d", s.Mem[0x801])), "",
		m.st.dim.Render("LEN"), m.st.fg.Render(fmt.Sprintf("%d", s.Mem[0x802])),
	}
	body := make([]string, len(grid))
	for i, row := range grid {
		extra := ""
		if i < len(side) {
			extra = side[i]
		}
		body[i] = row + "   " + extra
	}
	return m.pane("DISPLAY 32×32 @0xC00", body, w, h)
}

func (m Model) paneRegisters(w, h int) string {
	s := m.mach.State()
	now, _ := cpu.Disassemble(s.Mem[:], s.PC)
	reg := func(i int) string {
		return m.st.dim.Render(fmt.Sprintf("R%d ", i)) + m.st.fg.Render(fmt.Sprintf("%04X", s.R[i]))
	}
	flag := func(on bool, n string) string {
		if on {
			return m.st.hi.Render("●" + n)
		}
		return m.st.dim.Render("○" + n)
	}
	body := []string{
		m.st.hi.Render("NOW ") + m.st.dim.Render(fmt.Sprintf("0x%03X ", s.PC)) + m.st.fg.Render(now),
		"",
		reg(0) + "  " + reg(1) + "  " + reg(2) + "  " + reg(3),
		reg(4) + "  " + reg(5) + "  " + reg(6) + "  " + reg(7),
		m.st.dim.Render("PC ") + m.st.hi.Render(fmt.Sprintf("%04X", s.PC)) + "  " +
			m.st.dim.Render("SP ") + m.st.fg.Render(fmt.Sprintf("%04X", s.SP)) + "  " +
			m.st.dim.Render("FLAGS ") + flag(s.Z, "Z") + " " + flag(s.N, "N") + " " + flag(s.C, "C"),
	}
	return m.pane("REGISTERS", body, w, h)
}

func (m Model) paneMemory(w, h int) string {
	body := m.memoryRows(m.mach.State())
	legend := m.st.dim.Render("code ") + m.st.dim.Render("ram ") + m.st.dim.Render("i/o ") + m.st.dim.Render("vram   ") +
		m.st.fetch.Render("● fetch ") + m.st.read.Render("● read ") + m.st.write.Render("● write")
	body = append(body, legend)
	return m.pane("MEMORY 4096 words · 64×64", body, w, h)
}

func (m Model) paneDisasm(w, h int) string {
	s := m.mach.State()
	addr := s.PC
	body := make([]string, 0, h-2)
	for len(body) < h-2 {
		text, size := cpu.Disassemble(s.Mem[:], addr)
		line := fmt.Sprintf("0x%03X  %04X  %s", addr, s.Mem[addr&0xFFF], text)
		if addr == s.PC {
			body = append(body, m.st.hi.Render("▶ "+line))
		} else {
			body = append(body, m.st.dim.Render("  "+line))
		}
		if size < 1 {
			size = 1
		}
		addr = (addr + uint16(size)) & 0xFFF
	}
	return m.pane("DISASSEMBLY at PC", body, w, h)
}

// pane draws a rounded box exactly w×h cells, title in the top border.
// Every body line is clipped and padded so panes never wrap or overflow.
func (m Model) pane(title string, body []string, w, h int) string {
	if w < 4 || h < 2 {
		return ""
	}
	bar := m.st.border.Render
	t := fit(" "+title+" ", w-4)
	top := bar("╭─") + m.st.title.Render(t) + bar(strings.Repeat("─", w-3-ansi.StringWidth(t))+"╮")
	out := make([]string, 0, h)
	out = append(out, top)
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		out = append(out, bar("│")+fit(" "+line, w-2)+bar("│"))
	}
	out = append(out, bar("╰"+strings.Repeat("─", w-2)+"╯"))
	return strings.Join(out, "\n")
}

// fit clips s to exactly w terminal cells (ANSI-aware), padding with spaces.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "")
	if pad := w - ansi.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}
