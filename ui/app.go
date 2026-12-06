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

	fps                   = 60
	registerRefreshFrames = fps / 4
	heatDecayFrame        = 12
	runBudget             = 10 * time.Millisecond // max CPU time per frame (plan §6)
	runChunk              = 4096                  // instructions per Run call inside the budget
)

// speeds are the clock steps for +/- (Hz); 0 means MAX (as fast as the budget allows).
var speeds = []int{1, 2, 5, 10, 30, 100, 300, 1_000, 2_000, 3_000, 10_000, 30_000, 100_000, 300_000, 1_000_000, 0}

const defaultSpeed = 12 // 100 kHz: real games need ~40–60 kHz (demo.asm ~620 kHz)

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
	speed   int // index into speeds
	acc     int // instructions owed, in 1/fps units (exact at slow clocks)

	lastTick time.Time     // previous tick, to turn wall time into frames
	frameAcc time.Duration // wall time not yet turned into a frame

	ips      int // measured instructions per second
	ipsFrom  time.Time
	ipsCount uint64

	editorState
	launcherState
	assemble  func(string) asm.Program
	startName string // program to show first (WithStartProgram)

	prof   profile // where the CPU spends its time (activity pane, hot lines)
	srcTop int     // first source line shown (0-based); moves only when needed

	registerSample      registerReadout // held between fast-play refreshes
	registerSampleFrame uint16
	pixel               pixelInspector

	booting   bool // fake BIOS screen before the machine starts
	bootFrame int
	help      bool // keys overlay
	big       bool // big game screen (z): 2× display, compact side panel

	th    Theme
	st    styles
	cache *renderCache
}

// New builds the UI around a machine and the list of bundled programs.
func New(m Machine, progs []Program, opts ...Option) tea.Model {
	md := Model{
		mach:     m,
		progs:    append([]Program(nil), progs...), // edits must not change the caller's list
		running:  true,
		speed:    defaultSpeed,
		assemble: asm.Assemble,
		th:       GiftPhosphor,
		cache:    newRenderCache(),
	}
	md.st = newStyles(md.th)
	md.ed = newEditor(md.th)
	for _, o := range opts {
		o(&md)
	}
	start := 0
	for i, p := range md.progs {
		if p.Name == md.startName {
			start = i
		}
	}
	md.load(start)
	if md.launcher {
		md.setupLauncher()
	}
	return md
}

// speedLabel is the clock as shown in the header: "1 Hz", "2 kHz", "1 MHz", "MAX".
func (m Model) speedLabel() string {
	hz := speeds[m.speed]
	switch {
	case hz == 0:
		return "MAX"
	case hz >= 1_000_000:
		return fmt.Sprintf("%d MHz", hz/1_000_000)
	case hz >= 1_000:
		return fmt.Sprintf("%d kHz", hz/1_000)
	}
	return fmt.Sprintf("%d Hz", hz)
}

// framesDue turns the time since the last tick into whole 1/60 s frames.
// A tick without a timestamp (tests) counts as exactly one frame. After a
// long stall at most maxCatchUp frames are run, the rest is dropped.
func (m *Model) framesDue(now time.Time) int {
	const frame = time.Second / fps
	if now.IsZero() || m.lastTick.IsZero() {
		m.lastTick = now
		return 1
	}
	m.frameAcc += now.Sub(m.lastTick)
	m.lastTick = now
	n := int(m.frameAcc / frame)
	m.frameAcc -= time.Duration(n) * frame
	if n > maxCatchUp {
		n, m.frameAcc = maxCatchUp, 0
	}
	return n
}

// maxCatchUp caps how many frames one tick may run to catch up.
const maxCatchUp = 4

// runFrame runs one frame's worth of instructions, stopping at deadline.
func (m *Model) runFrame(deadline time.Time) {
	hz := speeds[m.speed]
	owed := -1 // MAX: run until the budget is spent
	if hz > 0 {
		m.acc += hz
		owed = m.acc / fps
		m.acc -= owed * fps
	}
	for owed != 0 && !m.mach.State().Halted && time.Now().Before(deadline) {
		n := runChunk
		if hz > 0 {
			n = sampleChunk // small chunks so the profile gets enough PC samples
		}
		if owed > 0 && owed < n {
			n = owed
		}
		ran := m.mach.Run(n)
		m.sample(m.mach.State().PC)
		if owed > 0 {
			owed -= n
		}
		if ran < n {
			break // halted or faulted
		}
	}
}

// measureIPS updates the instructions-per-second readout once a second.
func (m *Model) measureIPS(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	cyc := m.mach.State().Cycles
	if m.ipsFrom.IsZero() || cyc < m.ipsCount {
		m.ipsFrom, m.ipsCount = now, cyc
		return
	}
	if d := now.Sub(m.ipsFrom); d >= time.Second {
		m.ips = int(float64(cyc-m.ipsCount) / d.Seconds())
		m.ipsFrom, m.ipsCount = now, cyc
	}
}

// load assembles program i and loads it into a freshly reset machine.
func (m *Model) load(i int) {
	if i < 0 || i >= len(m.progs) {
		m.mach.Reset()
		return
	}
	m.cur = i
	m.install(m.progs[i].Src, m.assemble(m.progs[i].Src))
}

// install shows src in the source pane and puts the assembled program
// into a freshly reset machine.
func (m *Model) install(src string, p asm.Program) {
	// A carriage return in the source pane moves the terminal cursor mid-row.
	src = strings.ReplaceAll(src, "\r\n", "\n")
	m.srcLine = strings.Split(strings.TrimRight(src, "\n"), "\n")
	m.prog = p
	m.prof = buildProfile(p)
	m.srcTop = 0
	m.acc = 0
	m.registerSample = registerReadout{}
	m.mach.Reset()
	if len(p.Errors) == 0 && len(p.Words) > 0 {
		m.mach.Load(p.Words, 0)
	}
}

func (m Model) Init() tea.Cmd { return tick() }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	if md, ok := next.(Model); ok {
		md.scrollSource()
		if md.scr == scrGame && !md.booting && !md.pixel.active && !md.traceExact() {
			frame := md.mach.State().Frame
			if md.registerSample.location == "" || m.traceExact() || frame-md.registerSampleFrame >= registerRefreshFrames {
				md.registerSample = md.readRegisters()
				md.registerSampleFrame = frame
			}
		}
		next = md
	}
	return next, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.sizeEditor()
	case tea.KeyMsg:
		if msg.Type == tea.KeyRunes && len(msg.Runes) > 1 && !msg.Paste && !m.editing && !(m.scr == scrName && !m.booting) {
			return m.keyBurst(msg.Runes)
		}
		k := msg.String()
		switch {
		case k == "ctrl+c":
			return m, tea.Quit
		case m.booting: // any key skips the boot screen
			m.booting = false
			return m, nil
		case m.help: // any key closes help
			m.help = false
			return m, nil
		case m.scr == scrName:
			return m.updateName(msg)
		case m.scr == scrMenu:
			return m.updateMenu(msg)
		case m.editing:
			return m.updateEditor(msg)
		}
		if m.pixel.active && k != "q" {
			m.pixel.key(k)
			return m, nil
		}
		switch k {
		case "q":
			return m.quit()
		case "m":
			if m.launcher {
				m.leaveGame()
			}
		case "e":
			m.startEditing()
		case "i":
			m.inspectPixel()
		case "?":
			m.help = true
		case "z":
			m.big = !m.big
		case "p":
			if len(m.progs) > 0 {
				m.trackBest()
				m.play((m.cur + 1) % len(m.progs))
			}
		case " ":
			m.running = !m.running
		case "+", "=":
			m.speed = min(m.speed+1, len(speeds)-1)
		case "-", "_":
			m.speed = max(m.speed-1, 0)
		case "r":
			m.load(m.cur)
		case "s":
			// Paused: single-step. Running: it's the WASD "down" key.
			if !m.running {
				m.mach.Step()
			} else {
				m.mach.SetKey(keyDown)
			}
		default:
			if code, ok := gameKeys[k]; ok {
				m.mach.SetKey(code)
			}
		}
	case tickMsg:
		if m.pixel.active {
			m.lastTick = time.Time(msg)
			return m, tick()
		}
		switch {
		case m.booting:
			m.bootStep()
		case m.scr != scrGame:
			m.stepPreview()
		default:
			// The game keeps real time: run as many 1/60 s frames as have
			// passed, even if the terminal redraws less often than that.
			deadline := time.Now().Add(runBudget)
			for n := m.framesDue(time.Time(msg)); n > 0; n-- {
				m.mach.Tick()
				if m.running {
					m.runFrame(deadline)
					m.endFrame()
					m.trackBest()
				}
				m.mach.State().Heat.Decay(heatDecayFrame)
			}
			m.measureIPS(time.Time(msg))
			return m, tick()
		}
		m.mach.State().Heat.Decay(heatDecayFrame)
		m.measureIPS(time.Time(msg))
		return m, tick()
	}
	return m, nil
}

// keyBurst handles several typed keys that arrived in one read (fast typing,
// key mashing, slow links) one at a time. Once the editor opens, the rest of
// the burst is typed into it as text.
func (m Model) keyBurst(runes []rune) (tea.Model, tea.Cmd) {
	var next tea.Model = m
	var cmds []tea.Cmd
	for i, r := range runes {
		cur := next.(Model)
		if cur.editing || (cur.scr == scrName && !cur.booting) {
			var cmd tea.Cmd
			next, cmd = cur.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: runes[i:]})
			return next, tea.Batch(append(cmds, cmd)...)
		}
		if r == 'q' && !cur.booting && !cur.help {
			return cur.quit()
		}
		var cmd tea.Cmd
		next, cmd = cur.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return next, tea.Batch(cmds...)
}

// KEY port codes (ISA §4.4).
const (
	keyUp uint16 = iota + 1
	keyRight
	keyDown
	keyLeft
	keyEnter
)

var gameKeys = map[string]uint16{
	"up": keyUp, "w": keyUp,
	"right": keyRight, "d": keyRight,
	"down": keyDown,
	"left": keyLeft, "a": keyLeft,
	"enter": keyEnter,
}

// ---------------------------------------------------------------- views

func (m Model) View() string {
	switch {
	case m.w <= 0 || m.h <= 0:
		return ""
	case m.w < compactW || m.h < compactH:
		return m.viewResize()
	case m.booting:
		return m.viewBoot()
	case m.help && m.scr != scrGame:
		return m.place(m.paneHelp())
	case m.scr == scrName:
		return m.viewName()
	case m.scr == scrMenu:
		return m.viewMenu()
	}
	full := m.w >= fullW && m.h >= fullH
	bodyH := m.h - 2 // header + footer

	var body string
	if m.help {
		body = lipgloss.Place(m.w, bodyH, lipgloss.Center, lipgloss.Center, m.paneHelp())
	} else if m.big && !m.editing && !m.pixel.active {
		body = m.viewBig(bodyH)
	} else {
		left := m.paneSource(m.leftW(), bodyH)
		if m.editing {
			left = m.paneEditor(m.leftW(), bodyH)
		}
		cols := []string{left, m.columnMiddle(bodyH)}
		if full {
			cols = append(cols, lipgloss.JoinVertical(lipgloss.Left,
				m.paneMemory(rightW, memH),
				m.paneDisasm(rightW, bodyH-memH)))
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, cols...)
	}
	return strings.Join([]string{m.header(), body, m.footer()}, "\n")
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
	case m.pixel.active:
		state = m.st.hi.Render("◈ INSPECTING")
	case s.Fault != "":
		state = m.st.err.Render("■ FAULT " + s.Fault)
	case s.Halted:
		state = m.st.err.Render("■ HALTED")
	case !m.running:
		state = m.st.hi.Render("❚❚ PAUSED")
	}
	left := m.st.title.Render(" ◆ GIFT-16 ") + m.st.dim.Render("│ ") + state
	if m.launcher && m.cur < len(m.progs) {
		left += m.st.dim.Render(" │ player ") + m.st.hi.Render(m.cfg.Name)
		if b, ok := m.cfg.Best[m.progs[m.cur].Name]; ok && !gameInfo(m.progs[m.cur]).NoScore {
			left += m.st.dim.Render("  best ") + m.st.read.Render(fmt.Sprintf("%d", b))
		}
	}
	right := m.st.dim.Render("clock ") + m.st.hi.Render(m.speedLabel()) +
		m.st.dim.Render("   instr ") + m.st.fg.Render(fmt.Sprintf("%d", s.Cycles)) +
		m.st.dim.Render("   ") + m.st.fg.Render(humanIPS(m.ips)) + m.st.dim.Render(" IPS") +
		m.st.dim.Render("   frame ") + m.st.fg.Render(fmt.Sprintf("%d", s.Frame)) + " "
	gap := m.w - ansi.StringWidth(left) - ansi.StringWidth(right)
	if gap < 1 {
		return fit(left, m.w)
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) footer() string {
	if m.pixel.active {
		return fit(" "+m.st.hi.Render("←↑↓→ select pixel")+" · i / esc close inspector · q quit", m.w)
	}
	if m.editing {
		return fit(" "+m.st.hi.Render("EDITING")+m.st.dim.Render(" · ctrl+s / F5 assemble + run · esc cancel · old program keeps running until it assembles"), m.w)
	}
	keys := []string{"i inspect pixel", "z board view", "space run/pause", "s step (paused)", "+/- speed", "←↑↓→/wasd play", "r reset", "p program", "e edit", "? help", "q quit"}
	if m.big {
		keys = []string{"i inspect pixel", "z developer view", "←↑↓→/wasd play", "enter restart", "space pause", "+/- speed", "r reset", "p program", "? help", "q quit"}
	}
	if m.launcher {
		keys = append([]string{"m menu"}, keys...)
	}
	return fit(" "+m.st.dim.Render(strings.Join(keys, " · ")), m.w)
}

// regsH is the registers pane height (5 lines + border); the rest of the
// middle column below it is the activity pane.
const regsH = 7

func (m Model) columnMiddle(h int) string {
	var details string
	if m.pixel.active {
		details = m.panePixel(middleW, regsH)
	} else {
		details = m.paneRegisters(middleW, regsH)
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		m.paneDisplay(middleW, dispH),
		details,
		m.paneActivity(middleW, h-dispH-regsH))
}

func (m Model) paneSource(w, h int) string {
	name := "SOURCE"
	if m.cur < len(m.progs) {
		name = m.progs[m.cur].Name
	}
	exact := m.traceExact()
	pcLine := m.prog.AddrToLine[m.mach.State().PC] // 0 = unknown
	if m.pixel.active {
		exact, pcLine = true, m.focusLine()
	}
	heat := &m.mach.State().Heat.Fetch
	inner := h - 2
	body := make([]string, 0, inner)
	start := min(m.srcTop, max(len(m.srcLine)-(inner-1), 0))
	for i := start; i < len(m.srcLine) && len(body) < inner-1; i++ {
		n := i + 1
		num := fmt.Sprintf("%4d ", n)
		if exact && n == pcLine {
			body = append(body, m.st.hiLine.Render(fit("▶"+num+m.srcLine[i], w-3)))
			continue
		}
		gutter := " "
		if a, ok := m.prof.lineAddr[n]; ok && !exact && heat[a] > 0 {
			gutter = m.hotMark(heat[a])
		}
		body = append(body, gutter+m.st.dim.Render(num)+m.st.fg.Render(m.srcLine[i]))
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

// hotMark is the gutter glow for a line that ran recently: bright when it
// just ran, fading as its fetch heat decays.
func (m Model) hotMark(h uint8) string {
	level := int(h) * (heatLevels - 1) / 255
	c := lerp(parseHex(m.th.Dim), parseHex(m.th.Fetch), float64(level)/float64(heatLevels-1))
	return lipgloss.NewStyle().Foreground(lipgloss.Color(c.hex())).Render("▌")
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
	readout := m.currentRegisterReadout()
	return m.pane("REGISTERS", []string{readout.location, "", readout.low, readout.high, readout.flags}, w, h)
}

type registerReadout struct {
	location, low, high, flags string
}

func (m Model) currentRegisterReadout() registerReadout {
	if m.registerSample.location == "" || m.traceExact() || m.mach.State().Halted {
		return m.readRegisters()
	}
	return m.registerSample
}

func (m Model) readRegisters() registerReadout {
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
	return registerReadout{
		location: m.nowLine(now),
		low:      reg(0) + " " + reg(1) + " " + reg(2) + " " + reg(3),
		high:     reg(4) + " " + reg(5) + " " + reg(6) + " " + reg(7),
		flags: m.st.dim.Render("PC ") + m.st.hi.Render(fmt.Sprintf("%04X", s.PC)) + "  " +
			m.st.dim.Render("SP ") + m.st.fg.Render(fmt.Sprintf("%04X", s.SP)) + "  " +
			m.st.dim.Render("FLAGS ") + flag(s.Z, "Z") + " " + flag(s.N, "N") + " " + flag(s.C, "C"),
	}
}

func (m Model) paneMemory(w, h int) string {
	body := m.memoryRows(m.mach.State())
	legend := m.st.dim.Render("code ") + m.st.dim.Render("ram ") + m.st.dim.Render("i/o ") + m.st.dim.Render("vram   ") +
		m.st.fetch.Render("● fetch ") + m.st.read.Render("● read ") + m.st.write.Render("● write")
	body = append(body, legend)
	return m.pane("MEMORY 4096 words · 64×64", body, w, h)
}

// paneDisasm decodes memory. Paused or slow it follows the exact PC (▶);
// at speed it holds on the routine where most time goes, with the words
// that ran recently glowing in the gutter, so it does not flicker.
func (m Model) paneDisasm(w, h int) string {
	s := m.mach.State()
	exact := m.traceExact()
	title := "DISASSEMBLY around PC"
	addr := disasmStart(s.Mem[:], s.PC, disasmBefore)
	if top := m.topRoutines(1); !exact && len(top) > 0 {
		addr = top[0].addr
		title = "DISASSEMBLY · " + top[0].name
	}
	body := make([]string, 0, h-2)
	for len(body) < h-2 {
		text, size := cpu.Disassemble(s.Mem[:], addr)
		line := fmt.Sprintf("0x%03X  %04X  %s", addr, s.Mem[addr&0xFFF], text)
		switch {
		case exact && addr == s.PC:
			body = append(body, m.st.hi.Render("▶ "+line))
		case !exact && s.Heat.Fetch[addr] > 0:
			body = append(body, m.hotMark(s.Heat.Fetch[addr])+" "+m.st.fg.Render(line))
		default:
			body = append(body, m.st.dim.Render("  "+line))
		}
		addr = (addr + uint16(max(size, 1))) & 0xFFF
	}
	return m.pane(title, body, w, h)
}

const disasmBefore = 3 // instructions shown above the PC line

// disasmStart finds where to begin decoding so that `before` instructions
// come before pc. Instructions are 1–2 words, so it tries start points a few
// words back and keeps the first one whose decoding lands exactly on pc.
func disasmStart(mem []uint16, pc uint16, before int) uint16 {
	for back := 2 * before; back > 0; back-- {
		if int(pc) < back {
			continue
		}
		a := pc - uint16(back)
		var seen []uint16
		for a < pc {
			seen = append(seen, a)
			_, size := cpu.Disassemble(mem, a)
			a += uint16(max(size, 1))
		}
		if a == pc && len(seen) >= before {
			return seen[len(seen)-before]
		}
	}
	return pc
}

// humanIPS formats instructions/second: 950, 1.7k, 2.4M.
func humanIPS(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprintf("%d", n)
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

// nowLine is the register pane's first line: the exact instruction when you
// can follow it, otherwise the routine the CPU is busy in (no flicker).
func (m Model) nowLine(now string) string {
	s := m.mach.State()
	if top := m.topRoutines(1); !m.traceExact() && len(top) > 0 {
		return m.st.hi.Render("IN  ") + m.st.fg.Render(top[0].name) +
			m.st.dim.Render(fmt.Sprintf(" · %.0f%% of the time", top[0].share*100))
	}
	return m.st.hi.Render("NOW ") + m.st.dim.Render(fmt.Sprintf("0x%03X ", s.PC)) + m.st.fg.Render(now)
}
