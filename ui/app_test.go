package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func newTestModel() tea.Model {
	return New(newMockCPU(), []Program{{Name: "demo.asm", Src: "nop\nnop\n"}})
}

func resize(m tea.Model, w, h int) tea.Model {
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

// view returns the rendered screen without colour codes.
func view(m tea.Model) string { return ansi.Strip(m.View()) }

func TestFullLayoutShowsMemory(t *testing.T) {
	v := view(resize(newTestModel(), 160, 45))
	// Running at full speed the right column explains activity; paused it disassembles.
	for _, want := range []string{"GIFT-16", "DISPLAY", "MEMORY", "ACTIVITY", "DISASSEMBLY", "REGISTERS"} {
		if !strings.Contains(v, want) {
			t.Errorf("160x45 view missing %q", want)
		}
	}
}

func TestCompactLayoutHidesMemory(t *testing.T) {
	v := view(resize(newTestModel(), 120, 40))
	if strings.Contains(v, "MEMORY") {
		t.Error("120x40 should use compact layout without MEMORY")
	}
	if !strings.Contains(v, "DISPLAY") {
		t.Error("120x40 view missing DISPLAY")
	}
}

func TestTinyTerminalAsksToResize(t *testing.T) {
	v := view(resize(newTestModel(), 40, 10))
	if !strings.Contains(v, "Please resize") {
		t.Errorf("40x10 view should ask to resize, got:\n%s", v)
	}
	if !strings.Contains(v, "40×10") {
		t.Error("resize screen should show the current size")
	}
}

// The rendered frame must never be wider or taller than the terminal,
// otherwise the terminal scrolls and the whole UI tears.
func TestViewFitsTerminal(t *testing.T) {
	for _, sz := range [][2]int{{160, 45}, {200, 60}, {120, 40}, {100, 36}, {99, 36}, {40, 10}, {1, 1}} {
		v := view(resize(newTestModel(), sz[0], sz[1]))
		lines := strings.Split(v, "\n")
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: %d lines, want ≤ %d", sz[0], sz[1], len(lines), sz[1])
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > sz[0] {
				t.Errorf("%dx%d: line %d is %d cells wide", sz[0], sz[1], i, w)
				break
			}
		}
	}
}

func TestResizeRoundTripDoesNotPanic(t *testing.T) {
	m := newTestModel()
	for _, sz := range [][2]int{{160, 45}, {40, 10}, {0, 0}, {160, 45}, {100, 36}, {3, 2}, {160, 45}} {
		m = resize(m, sz[0], sz[1])
		_ = m.View()
	}
	if !strings.Contains(view(m), "MEMORY") {
		t.Error("after shrinking and growing back, full layout should return")
	}
}

func TestQuitKeys(t *testing.T) {
	for _, k := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("q")},
		{Type: tea.KeyCtrlC},
	} {
		m := resize(newTestModel(), 160, 45)
		_, cmd := m.Update(k)
		if cmd == nil {
			t.Fatalf("%v should quit", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%v should return tea.Quit", k)
		}
	}
}

func TestMockSatisfiesMachine(t *testing.T) {
	var m Machine = newMockCPU()
	m.Reset()
	m.Load([]uint16{0, 0}, 0)
	if n := m.Run(10); n != 10 {
		t.Errorf("mock Run(10) = %d", n)
	}
	m.Tick()
	if m.State() == nil {
		t.Fatal("mock State() is nil")
	}
}
