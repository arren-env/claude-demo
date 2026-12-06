package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"gift16/cpu"
)

// screenID is which full screen the app shows (the boot screen and the help
// overlay sit on top of these).
type screenID int

const (
	scrGame screenID = iota // the computer: source, display, registers, memory
	scrName                 // "who is playing?"
	scrMenu                 // the launcher: pick a game
)

const (
	scoreAddr       = 0x800
	menuListW       = 46
	previewBudget   = 4 * time.Millisecond
	previewRestart  = 60 * 15 // restart the attract-mode preview every 15 s
	previewKeyEvery = 40      // frames between fake inputs in the preview
	maxNameLen      = 24
)

type launcherState struct {
	launcher bool
	cfgPath  string
	cfg      Config
	scr      screenID
	sel      int // highlighted game in the launcher
	nameIn   textinput.Model

	preview      *cpu.CPU // attract-mode machine for the highlighted game
	previewAcc   int
	previewFrame int

	returning bool // name came from a saved config

	flagSkip bool
	flagGame string
	flagName string
}

// WithLauncher turns on the name prompt, launcher and saved settings.
// path "" uses DefaultConfigPath().
func WithLauncher(path string) Option {
	return func(m *Model) {
		m.launcher = true
		m.cfgPath = path
		if path == "" {
			m.cfgPath = DefaultConfigPath()
		}
	}
}

// WithSkipIntro skips the boot screen and launcher (the --skip flag).
func WithSkipIntro() Option { return func(m *Model) { m.flagSkip = true } }

// WithStartGame preselects a game by file name or title (the --game flag).
func WithStartGame(name string) Option { return func(m *Model) { m.flagGame = name } }

// WithPlayer sets the player name (the --name flag).
func WithPlayer(name string) Option { return func(m *Model) { m.flagName = name } }

// ---------------------------------------------------------------- game info

// GameInfo is what the launcher shows about a program.
type GameInfo struct {
	Title, About, Controls string
	Hz                     int  // recommended clock
	NoScore                bool // the program doesn't keep a score at 0x800
}

var knownGames = map[string]GameInfo{
	"snake":     {Controls: "←↑↓→ / WASD steer · enter restarts", Hz: 100_000},
	"blockfall": {Controls: "← → move · ↑ rotate · ↓ drop · enter hard drop / restart", Hz: 100_000},
	"demo":      {Controls: "just watch · +/- changes the clock", Hz: 1_000_000, NoScore: true},
}

// gameInfo describes a program: title from the file name, the first real
// comment line as the description, plus controls and speed for games we know.
// New games added by teammates work without touching the UI.
func gameInfo(p Program) GameInfo {
	base := strings.TrimSuffix(filepath.Base(p.Name), filepath.Ext(p.Name))
	g, ok := knownGames[strings.ToLower(base)]
	if !ok {
		g = GameInfo{Controls: "←↑↓→ / WASD · enter", Hz: 100_000}
	}
	words := strings.FieldsFunc(base, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	g.Title = strings.Join(words, " ")
	for _, line := range strings.Split(p.Src, "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, ";") {
			if t != "" {
				break // code started: no description
			}
			continue
		}
		t = strings.TrimSpace(strings.TrimLeft(t, ";"))
		if strings.IndexFunc(t, unicode.IsLetter) >= 0 {
			g.About = t
			break
		}
	}
	return g
}

func speedIndexFor(hz int) int {
	for i, s := range speeds {
		if s == hz {
			return i
		}
	}
	return defaultSpeed
}

// ---------------------------------------------------------------- state changes

func (m *Model) findGame(name string) int {
	want := strings.ToLower(strings.TrimSuffix(name, ".asm"))
	for i, p := range m.progs {
		base := strings.ToLower(strings.TrimSuffix(p.Name, ".asm"))
		if base == want || strings.ToLower(gameInfo(p).Title) == want {
			return i
		}
	}
	return -1
}

// setupLauncher runs once in New, after the options.
func (m *Model) setupLauncher() {
	m.cfg = loadConfig(m.cfgPath)
	m.returning = m.cfg.Name != ""
	m.nameIn = newNameInput(m.th)
	if m.flagName != "" {
		m.cfg.Name = clipName(m.flagName)
		m.cfg.save(m.cfgPath)
	}
	start := m.findGame(m.flagGame)
	if start < 0 {
		start = m.findGame(m.cfg.LastGame)
	}
	if start < 0 {
		start = m.cur // WithStartProgram, else the first program
	}
	m.sel = start
	switch {
	case m.flagSkip || m.cfg.SkipIntro:
		m.booting = false
		m.play(start)
	case m.cfg.Name == "":
		m.askName()
	default:
		m.openMenu()
	}
}

func newNameInput(t Theme) textinput.Model {
	in := textinput.New()
	in.Prompt = "▸ "
	in.Placeholder = "your name"
	in.CharLimit = maxNameLen
	in.Width = maxNameLen + 1
	in.PromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Hi))
	in.TextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Fg)).Bold(true)
	in.PlaceholderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Dim))
	in.Cursor.Style = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Hi))
	return in
}

func clipName(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxNameLen {
		s = string(r[:maxNameLen])
	}
	return s
}

func (m *Model) askName() {
	m.scr = scrName
	m.nameIn.SetValue(m.cfg.Name)
	m.nameIn.CursorEnd()
	m.nameIn.Focus()
}

func (m *Model) openMenu() {
	m.scr = scrMenu
	m.running = false
	if m.sel < 0 || m.sel >= len(m.progs) {
		m.sel = 0
	}
	m.startPreview()
}

// play starts game i on the main machine at its recommended clock.
func (m *Model) play(i int) {
	if i < 0 || i >= len(m.progs) {
		return
	}
	m.load(i)
	m.speed = speedIndexFor(gameInfo(m.progs[i]).Hz)
	m.running = true
	m.scr = scrGame
	m.preview = nil
	if m.launcher {
		m.cfg.LastGame = m.progs[i].Name
		m.cfg.save(m.cfgPath)
	}
}

// trackBest notes a new best score for the current game (saved on leaving).
func (m *Model) trackBest() {
	if !m.launcher || m.cur >= len(m.progs) {
		return
	}
	p := m.progs[m.cur]
	if gameInfo(p).NoScore {
		return
	}
	if s := int(m.mach.State().Mem[scoreAddr]); s > m.cfg.Best[p.Name] {
		m.cfg.Best[p.Name] = s
	}
}

// quit saves what's worth keeping, then exits.
func (m Model) quit() (tea.Model, tea.Cmd) {
	if m.launcher {
		m.trackBest()
		m.cfg.save(m.cfgPath)
	}
	return m, tea.Quit
}

func (m *Model) startPreview() {
	if m.sel >= len(m.progs) {
		m.preview = nil
		return
	}
	p := cpu.New()
	prog := m.assemble(m.progs[m.sel].Src)
	if len(prog.Errors) == 0 && len(prog.Words) > 0 {
		p.Load(prog.Words, 0)
	}
	m.preview, m.previewAcc, m.previewFrame = p, 0, 0
}

// stepPreview runs one frame of the attract-mode preview, with fake input
// (turning clockwise, pressing enter now and then) so it keeps moving.
func (m *Model) stepPreview() {
	if m.preview == nil {
		return
	}
	m.previewFrame++
	if m.previewFrame > previewRestart {
		m.startPreview()
		return
	}
	p := m.preview
	p.Tick()
	if m.previewFrame%previewKeyEvery == 0 {
		turns := []uint16{keyDown, keyLeft, keyUp, keyRight}
		p.SetKey(turns[(m.previewFrame/previewKeyEvery)%4])
	}
	if m.previewFrame%300 == 150 {
		p.SetKey(keyEnter)
	}
	m.previewAcc += gameInfo(m.progs[m.sel]).Hz
	owed := m.previewAcc / fps
	m.previewAcc -= owed * fps
	start := time.Now()
	for owed > 0 && !p.Halted && time.Since(start) < previewBudget {
		n := min(owed, runChunk)
		p.Run(n)
		owed -= n
	}
}

// ---------------------------------------------------------------- keys

func (m Model) updateName(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		name := clipName(m.nameIn.Value())
		if name == "" {
			name = "guest"
		}
		m.cfg.Name = name
	case "esc":
		if m.cfg.Name == "" {
			m.cfg.Name = "guest"
		}
	default:
		var cmd tea.Cmd
		m.nameIn, cmd = m.nameIn.Update(msg)
		return m, cmd
	}
	m.nameIn.Blur()
	m.cfg.save(m.cfgPath)
	m.openMenu()
	return m, nil
}

func (m Model) updateMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := len(m.progs)
	switch k := msg.String(); k {
	case "q", "esc":
		return m.quit()
	case "up", "k", "w":
		if n > 0 {
			m.sel = (m.sel + n - 1) % n
			m.startPreview()
		}
	case "down", "j", "s", "tab":
		if n > 0 {
			m.sel = (m.sel + 1) % n
			m.startPreview()
		}
	case "enter", " ":
		m.play(m.sel)
	case "i":
		m.cfg.SkipIntro = !m.cfg.SkipIntro
		m.cfg.save(m.cfgPath)
	case "n":
		m.askName()
	case "?":
		m.help = true
	default:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '9' && int(k[0]-'1') < n {
			m.play(int(k[0] - '1'))
		}
	}
	return m, nil
}

// leaveGame goes from a game back to the launcher.
func (m *Model) leaveGame() {
	m.trackBest()
	m.cfg.save(m.cfgPath)
	m.sel = m.cur
	m.openMenu()
}

// ---------------------------------------------------------------- views

// logo is GIFT-16 in our own 5-row block letters.
var logo = []string{
	" ████  ███ ████ █████       █   ███ ",
	"█       █  █      █        ██  █    ",
	"█  ██   █  ███    █   ███   █  ████ ",
	"█   █   █  █      █         █  █   █",
	" ████  ███ █      █        ███  ███ ",
}

func (m Model) logoLines() []string {
	a, b := parseHex(m.th.Fetch), parseHex(m.th.Read)
	out := make([]string, len(logo))
	for i, l := range logo {
		c := lerp(a, b, float64(i)/float64(len(logo)-1)).hex()
		out[i] = lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Bold(true).Render(l)
	}
	return out
}

func (m Model) brand() []string {
	return append(m.logoLines(), "",
		m.st.dim.Render("a tiny computer built from scratch · our own CPU, assembler and games"))
}

func (m Model) viewName() string {
	box := m.pane("WHO IS PLAYING?", []string{
		"",
		m.st.fg.Render("Type your name for the hall of fame."),
		"",
		m.nameIn.View(),
		"",
		m.st.dim.Render("enter continue · esc play as guest"),
	}, 46, 8)
	block := lipgloss.JoinVertical(lipgloss.Center, append(m.brand(), "", "", box)...)
	return m.place(block)
}

func (m Model) viewMenu() string {
	bodyH := m.h - 2
	logoH := len(m.brand()) + 1
	paneH := min(max(bodyH-logoH, 20), 28)
	rightW := min(max(m.w-menuListW-2, 36), 72)

	block := lipgloss.JoinVertical(lipgloss.Center, append(m.brand(), "",
		lipgloss.JoinHorizontal(lipgloss.Top, m.paneGames(menuListW, paneH), m.panePreview(rightW, paneH)))...)
	if lipgloss.Height(block) > bodyH { // short terminal: drop the logo
		block = lipgloss.JoinHorizontal(lipgloss.Top, m.paneGames(menuListW, min(paneH, bodyH)), m.panePreview(rightW, min(paneH, bodyH)))
	}

	greet := "Welcome, "
	if m.returning {
		greet = "Welcome back, "
	}
	head := m.st.title.Render(" ◆ GIFT-16 ") + m.st.dim.Render("│ ") + m.st.fg.Render(greet) + m.st.hi.Render(m.cfg.Name)
	keys := []string{"↑↓ choose", "enter play", "1-9 quick play", "n change player", "i skip intro", "? help", "q quit"}
	foot := " " + m.st.dim.Render(strings.Join(keys, " · "))
	return strings.Join([]string{fit(head, m.w), m.placeIn(block, bodyH), fit(foot, m.w)}, "\n")
}

func (m Model) paneGames(w, h int) string {
	var body []string
	for i, p := range m.progs {
		g := gameInfo(p)
		best := ""
		if b, ok := m.cfg.Best[p.Name]; ok && !g.NoScore {
			best = fmt.Sprintf("best %d", b)
		}
		title := fmt.Sprintf("%d  %s", i+1, g.Title)
		gap := max(w-6-ansi.StringWidth(title)-ansi.StringWidth(best), 1)
		about := ansi.Truncate(g.About, w-9, "…")
		if i == m.sel {
			body = append(body,
				m.st.hiLine.Render(fit("▶ "+title+strings.Repeat(" ", gap)+best, w-3)),
				m.st.fg.Render("    "+about))
		} else {
			body = append(body,
				"  "+m.st.fg.Render(title)+strings.Repeat(" ", gap)+m.st.read.Render(best),
				m.st.dim.Render("    "+about))
		}
		body = append(body, "")
	}
	for len(body) < h-6 {
		body = append(body, "")
	}
	check := "[ ]"
	if m.cfg.SkipIntro {
		check = m.st.ok.Render("[x]")
	}
	body = append(body,
		m.st.border.Render(strings.Repeat("─", w-4)),
		check+m.st.fg.Render(" skip intro next time ")+m.st.dim.Render("(i)"),
		m.st.dim.Render("player ")+m.st.hi.Render(m.cfg.Name)+m.st.dim.Render("  (n to change)"),
	)
	return m.pane("GAMES", body, w, h)
}

func (m Model) panePreview(w, h int) string {
	if m.sel >= len(m.progs) {
		return m.pane("PREVIEW", nil, w, h)
	}
	p := m.progs[m.sel]
	g := gameInfo(p)
	var body []string
	if m.preview != nil {
		body = append(body, m.vramRows(m.preview)...)
	}
	text := lipgloss.NewStyle().Width(w - 4)
	body = append(body, "")
	if g.About != "" {
		body = append(body, strings.Split(text.Render(m.st.fg.Render(g.About)), "\n")...)
	}
	body = append(body,
		m.st.dim.Render("controls ")+m.st.fg.Render(g.Controls),
		m.st.dim.Render("clock    ")+m.st.hi.Render(m.labelFor(g.Hz))+m.st.dim.Render("   file ")+m.st.fg.Render(p.Name),
	)
	if b, ok := m.cfg.Best[p.Name]; ok && !g.NoScore {
		body = append(body, m.st.dim.Render("best     ")+m.st.read.Render(fmt.Sprintf("%d", b)))
	}
	return m.pane("PREVIEW · "+g.Title, body, w, h)
}

func (m Model) labelFor(hz int) string {
	c := m
	c.speed = speedIndexFor(hz)
	return c.speedLabel()
}

// place centres block on the whole screen, clipped to fit.
func (m Model) place(block string) string { return m.placeIn(block, m.h) }

func (m Model) placeIn(block string, h int) string {
	lines := strings.Split(block, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.w, "")
	}
	return lipgloss.Place(m.w, h, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
}
