package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"gift16/cpu"
)

// withProfile renders with the given colour profile for one test.
func withProfile(t *testing.T, p termenv.Profile) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(p)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

func testModel(mach Machine) Model {
	md := New(mach, []Program{{Name: "t.asm", Src: "nop\n"}}).(Model)
	md.w, md.h = fullW, fullH
	return md
}

// ---- P3.2 display

func TestPixelPairTwoColours(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	m := testModel(newMockCPU())
	got := m.pixelPair(2, 5)
	want := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.th.Palette[2])).
		Background(lipgloss.Color(m.th.Palette[5])).Render("▀")
	if got != want {
		t.Errorf("pixelPair(2,5) = %q, want %q", got, want)
	}
}

func TestPixelPairSameColourIsFullBlock(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	m := testModel(newMockCPU())
	want := lipgloss.NewStyle().Foreground(lipgloss.Color(m.th.Palette[7])).Render("█")
	if got := m.pixelPair(7, 7); got != want {
		t.Errorf("pixelPair(7,7) = %q, want %q", got, want)
	}
}

// A model built while colours were off must not leak colourless cells
// into a model rendering in colour (and vice versa).
func TestRenderCacheFollowsColourProfile(t *testing.T) {
	withProfile(t, termenv.Ascii)
	_ = testModel(newMockCPU()).pixelPair(2, 5)
	_ = testModel(newMockCPU()).memPair(cellLook{}, cellLook{})

	lipgloss.SetColorProfile(termenv.TrueColor)
	m := testModel(newMockCPU())
	if s := m.pixelPair(2, 5); !strings.Contains(s, "\x1b[") {
		t.Errorf("pixel rendered without colour after profile switch: %q", s)
	}
	if s := m.memPair(cellLook{}, cellLook{}); !strings.Contains(s, "\x1b[") {
		t.Errorf("memory cell rendered without colour after profile switch: %q", s)
	}
}

func TestDisplayShowsScoreboard(t *testing.T) {
	mach := newMockCPU()
	md := testModel(mach) // New resets the machine, so set state afterwards
	mach.State().Mem[0x800] = 61
	mach.State().Mem[0x801] = 99
	mach.State().Mem[0x802] = 64
	v := ansi.Strip(md.paneDisplay(middleW, dispH))
	for _, want := range []string{"SCORE", "061", "HIGH", "099", "LEN", "64"} {
		if !strings.Contains(v, want) {
			t.Errorf("display pane missing %q", want)
		}
	}
}

// ---- P3.3 memory heatmap

func TestCellRegionByAddress(t *testing.T) {
	for _, c := range []struct {
		addr int
		want uint8
	}{{0x000, 0}, {0x7FF, 0}, {0x800, 1}, {0xBEF, 1}, {0xBF0, 2}, {0xBFF, 2}, {0xC00, 3}, {0xFFF, 3}} {
		if got := region(c.addr); got != c.want {
			t.Errorf("region(0x%03X) = %d, want %d", c.addr, got, c.want)
		}
	}
}

func TestCellColourColdIsRegionBase(t *testing.T) {
	m := testModel(newMockCPU())
	if got := m.cellColour(cellLook{region: 1}); got != m.th.RAM {
		t.Errorf("cold RAM cell = %s, want %s", got, m.th.RAM)
	}
}

func TestCellColourHotWriteIsWriteColour(t *testing.T) {
	m := testModel(newMockCPU())
	if got := m.cellColour(cellLook{region: 3, kind: 2, level: heatLevels - 1}); got != m.th.Write {
		t.Errorf("hot write cell = %s, want %s", got, m.th.Write)
	}
}

func TestCellColourHalfHeatBlends(t *testing.T) {
	m := testModel(newMockCPU())
	mid := m.cellColour(cellLook{region: 0, kind: 1, level: heatLevels / 2})
	if mid == m.th.Code || mid == m.th.Read {
		t.Errorf("half-hot cell %s should be between base and read colour", mid)
	}
}

func TestLookStrongestHeatWins(t *testing.T) {
	var s cpu.CPU
	s.Heat.Fetch[5], s.Heat.Read[5], s.Heat.Write[5] = 100, 200, 50
	if c := look(&s, 5); c.kind != 1 || c.level == 0 {
		t.Errorf("look = %+v, want read heat", c)
	}
	s.Heat.Write[5] = 255
	if c := look(&s, 5); c.kind != 2 || c.level != heatLevels-1 {
		t.Errorf("look = %+v, want full write heat", c)
	}
}

func TestHeatDecaysEachFrame(t *testing.T) {
	mach := newMockCPU()
	m := paused(asTea(testModel(mach)))
	mach.State().Heat.Write[0x900] = 255
	m, _ = m.Update(tickMsg{})
	if got := mach.State().Heat.Write[0x900]; got != 255-heatDecayFrame {
		t.Errorf("heat after one frame = %d, want %d", got, 255-heatDecayFrame)
	}
}

// ---- P3.4 registers, flags, disassembly

func TestRegistersShowHex(t *testing.T) {
	mach := newMockCPU()
	md := testModel(mach)
	mach.State().R[3] = 0x0186
	mach.State().Z = true
	v := ansi.Strip(md.paneRegisters(middleW, 10))
	if !strings.Contains(v, "R3 0186") {
		t.Errorf("registers pane missing R3 0186:\n%s", v)
	}
	if !strings.Contains(v, "●Z ○N ○C") {
		t.Errorf("flags should read ●Z ○N ○C:\n%s", v)
	}
}

func TestDisassemblyAroundPC(t *testing.T) {
	mach := newMockCPU()
	md := testModel(mach)
	md.running = false      // paused: disassemble around the exact PC
	mach.State().PC = 0x010 // memory is all nop (size 1)
	v := ansi.Strip(md.paneDisasm(rightW, 10))
	lines := strings.Split(v, "\n")
	var pcRow, firstRow = -1, -1
	for i, l := range lines {
		if strings.Contains(l, "0x00D") && firstRow < 0 {
			firstRow = i
		}
		if strings.Contains(l, "▶") {
			pcRow = i
			if !strings.Contains(l, "0x010") {
				t.Errorf("▶ line is not PC: %q", l)
			}
		}
	}
	if pcRow < 0 {
		t.Fatalf("no ▶ PC line:\n%s", v)
	}
	if firstRow < 0 || firstRow >= pcRow {
		t.Errorf("want lines before PC (0x00D above 0x010):\n%s", v)
	}
	if n := strings.Count(v, "nop"); n != 8 {
		t.Errorf("want 8 instruction lines, got %d:\n%s", n, v)
	}
}
