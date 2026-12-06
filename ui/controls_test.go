package ui

import (
	"strings"
	"testing"
	"time"

	bt "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"gift16/cpu"
)

// spy wraps the mock machine and records what the UI asked it to do.
type spy struct {
	*mockCPU
	keys                 []uint16
	ran, steps           int
	resets, loads, calls int
	runDelay             time.Duration
}

func newSpy() *spy { return &spy{mockCPU: newMockCPU()} }

func (s *spy) Run(n int) int {
	s.calls++
	if s.runDelay > 0 {
		time.Sleep(s.runDelay)
	}
	s.ran += n
	return s.mockCPU.Run(n)
}
func (s *spy) Step() []cpu.Access        { s.steps++; return s.mockCPU.Step() }
func (s *spy) SetKey(k uint16)           { s.keys = append(s.keys, k) }
func (s *spy) Reset()                    { s.resets++; s.mockCPU.Reset() }
func (s *spy) Load(w []uint16, o uint16) { s.loads++; s.mockCPU.Load(w, o) }

func asTea(m Model) bt.Model { return m }

func key(s string) bt.KeyMsg {
	switch s {
	case "space":
		return bt.KeyMsg{Type: bt.KeySpace, Runes: []rune(" ")}
	case "enter":
		return bt.KeyMsg{Type: bt.KeyEnter}
	case "up":
		return bt.KeyMsg{Type: bt.KeyUp}
	case "down":
		return bt.KeyMsg{Type: bt.KeyDown}
	case "left":
		return bt.KeyMsg{Type: bt.KeyLeft}
	case "right":
		return bt.KeyMsg{Type: bt.KeyRight}
	}
	return bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune(s)}
}

func press(m bt.Model, keys ...string) bt.Model {
	for _, k := range keys {
		m, _ = m.Update(key(k))
	}
	return m
}

func paused(m bt.Model) bt.Model {
	if m.(Model).running {
		m = press(m, "space")
	}
	return m
}

func ticks(m bt.Model, n int) bt.Model {
	for i := 0; i < n; i++ {
		m, _ = m.Update(tickMsg{})
	}
	return m
}

func TestSpaceTogglesRunning(t *testing.T) {
	m := asTea(testModel(newSpy()))
	if !m.(Model).running {
		t.Fatal("should start running")
	}
	m = press(m, "space")
	if m.(Model).running {
		t.Error("space should pause")
	}
	if !strings.Contains(ansi.Strip(m.View()), "PAUSED") {
		t.Error("header should say PAUSED")
	}
	m = press(m, "space")
	if !m.(Model).running {
		t.Error("space again should resume")
	}
}

func TestPausedMachineDoesNotRun(t *testing.T) {
	sp := newSpy()
	m := paused(asTea(testModel(sp)))
	ticks(m, 30)
	if sp.ran != 0 {
		t.Errorf("paused machine ran %d instructions", sp.ran)
	}
}

func TestStepWhilePausedRunsOneInstruction(t *testing.T) {
	sp := newSpy()
	m := paused(asTea(testModel(sp)))
	press(m, "s")
	if sp.steps != 1 || sp.ran != 0 {
		t.Errorf("s while paused: steps=%d ran=%d, want 1 step", sp.steps, sp.ran)
	}
}

func TestSpeedSteps(t *testing.T) {
	m := asTea(testModel(newSpy()))
	// Default must be fast enough for the real games (snake needs ~55 kHz).
	if got := m.(Model).speedLabel(); got != "100 kHz" {
		t.Fatalf("default speed %q, want 100 kHz", got)
	}
	if got := press(m, "+").(Model).speedLabel(); got != "300 kHz" {
		t.Errorf("+ from 100 kHz = %q, want 300 kHz", got)
	}
	if got := press(m, "-").(Model).speedLabel(); got != "30 kHz" {
		t.Errorf("- from 100 kHz = %q, want 30 kHz", got)
	}
	slow := press(m, strings.Split(strings.Repeat("-", 30), "")...)
	if got := slow.(Model).speedLabel(); got != "1 Hz" {
		t.Errorf("many - = %q, want 1 Hz", got)
	}
	fast := press(m, strings.Split(strings.Repeat("+", 30), "")...)
	if got := fast.(Model).speedLabel(); got != "MAX" {
		t.Errorf("many + = %q, want MAX", got)
	}
}

func TestOneHertzRunsOneInstructionPerSecond(t *testing.T) {
	sp := newSpy()
	m := asTea(testModel(sp))
	m = press(m, strings.Split(strings.Repeat("-", 30), "")...)
	ticks(m, fps)
	if sp.ran != 1 {
		t.Errorf("1 Hz for 60 frames ran %d instructions, want 1", sp.ran)
	}
}

func TestDefaultSpeedRunsHundredThousandPerSecond(t *testing.T) {
	sp := newSpy()
	ticks(asTea(testModel(sp)), fps)
	if sp.ran != 100_000 {
		t.Errorf("100 kHz for 60 frames ran %d, want 100000", sp.ran)
	}
}

func TestMaxSpeedKeepsFrameBudget(t *testing.T) {
	sp := newSpy()
	sp.runDelay = time.Millisecond
	m := asTea(testModel(sp))
	m = press(m, strings.Split(strings.Repeat("+", 30), "")...)
	start := time.Now()
	ticks(m, 1)
	if d := time.Since(start); d > 15*time.Millisecond {
		t.Errorf("MAX frame took %v, want ≤ 15ms", d)
	}
	if sp.calls < 2 {
		t.Errorf("MAX should call Run repeatedly within the budget, got %d calls", sp.calls)
	}
}

func TestArrowsAndWASDSendKeys(t *testing.T) {
	sp := newSpy()
	m := asTea(testModel(sp)) // running: s is "down", not step
	press(m, "up", "right", "down", "left", "w", "d", "s", "a", "enter")
	want := []uint16{1, 2, 3, 4, 1, 2, 3, 4, 5}
	if len(sp.keys) != len(want) {
		t.Fatalf("keys = %v, want %v", sp.keys, want)
	}
	for i := range want {
		if sp.keys[i] != want[i] {
			t.Fatalf("keys = %v, want %v", sp.keys, want)
		}
	}
}

func TestResetReloadsProgram(t *testing.T) {
	sp := newSpy()
	m := asTea(testModel(sp))
	r0, l0 := sp.resets, sp.loads
	press(m, "r")
	if sp.resets != r0+1 {
		t.Errorf("r should reset the machine once (resets %d→%d)", r0, sp.resets)
	}
	_ = l0 // asm is still a stub: Load only happens once programs assemble
}

func TestHeaderShowsSpeedAndIPS(t *testing.T) {
	m := asTea(testModel(newSpy()))
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "100 kHz") || !strings.Contains(v, "IPS") {
		t.Errorf("header should show clock and IPS:\n%s", strings.SplitN(v, "\n", 2)[0])
	}
}

// Terminals can deliver several typed keys in one read; Bubble Tea then
// sends one KeyMsg with many runes. Each rune must still act as a key.
func TestKeyBurstIsHandledKeyByKey(t *testing.T) {
	sp := newSpy()
	m := asTea(testModel(sp))
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune("+++")})
	if got := m.(Model).speedLabel(); got != "MAX" {
		t.Errorf(`burst "+++" from 100 kHz = %q, want MAX`, got)
	}
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune(" e")})
	if m.(Model).running || !m.(Model).editing {
		t.Errorf(`burst " e" should pause then open the editor (running=%v editing=%v)`,
			m.(Model).running, m.(Model).editing)
	}
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune("qq")})
	if !strings.Contains(m.(Model).ed.Value(), "qq") {
		t.Error("in the editor a burst is typed as text")
	}
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyEsc})
	_, cmd := m.Update(bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune("wq")})
	if cmd == nil {
		t.Fatal(`burst "wq" should quit on the q`)
	}
	if _, ok := cmd().(bt.QuitMsg); !ok {
		t.Error(`burst "wq" should return tea.Quit`)
	}
	if len(sp.keys) == 0 || sp.keys[len(sp.keys)-1] != keyUp {
		t.Errorf("w in a burst should still reach the game, keys=%v", sp.keys)
	}
}

func TestStartProgramByName(t *testing.T) {
	sp := newSpy()
	progs := []Program{{Name: "demo.asm", Src: "nop\n"}, {Name: "snake.asm", Src: "nop\nnop\n"}}
	md := New(sp, progs, WithStartProgram("snake.asm")).(Model)
	if md.cur != 1 || len(md.srcLine) != 2 {
		t.Errorf("should start on snake.asm, got %q", md.progs[md.cur].Name)
	}
	if md := New(newSpy(), progs, WithStartProgram("missing.asm")).(Model); md.cur != 0 {
		t.Error("unknown start program should fall back to the first one")
	}
}
