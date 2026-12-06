package ui

import (
	"strings"
	"testing"

	bt "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"gift16/cpu"
	"gift16/isa"
)

func TestZTogglesBigScreen(t *testing.T) {
	m := ticks(realGame(t, "snake.asm"), 30)
	m = press(m, "z")
	if !m.(Model).big {
		t.Fatal("z should switch to the big game screen")
	}
	v := ansi.Strip(m.View())
	for _, want := range []string{"GAME", "SCORE", "MEMORY", "z full view"} {
		if !strings.Contains(v, want) {
			t.Errorf("big screen missing %q", want)
		}
	}
	if strings.Contains(v, "DISASSEMBLY") || strings.Contains(v, "snake.asm  ") && strings.Contains(v, "wait_frame:") {
		t.Error("big screen should drop the source and disassembly panes")
	}
	m = press(m, "z")
	if m.(Model).big || !strings.Contains(ansi.Strip(m.View()), "DISASSEMBLY") {
		t.Error("z again should return to the full developer view")
	}
}

// The game picture is twice as big: every VRAM pixel is 2 columns × 1 row.
func TestBigDisplayIsTwiceTheSize(t *testing.T) {
	md := testModel(newMockCPU())
	rows := md.bigVRAMRows(md.mach.State())
	if len(rows) != 32 {
		t.Fatalf("big display has %d rows, want 32", len(rows))
	}
	for i, r := range rows {
		if w := ansi.StringWidth(r); w != 64 {
			t.Fatalf("row %d is %d cells wide, want 64", i, w)
		}
	}
}

func TestBigDisplayDrawsPixelsInPlace(t *testing.T) {
	md := testModel(newMockCPU())
	s := md.mach.State()
	s.Mem[int(isa.VRAM)+5*32+7] = 5 // pixel (7,5) green
	row := ansi.Strip(md.bigVRAMRows(s)[5])
	if got := []rune(row)[14:16]; string(got) != "██" {
		t.Errorf("pixel (7,5) should be 2 full blocks at columns 14–15, got %q", string(got))
	}
}

func TestMiniMemoryShowsHottestWordInEachCell(t *testing.T) {
	var s cpu.CPU
	s.Heat.Write[0xC10] = 255 // one hot VRAM word
	c := hottest(&s, 0xC10-3, 0xC10+5)
	if c.kind != 2 || c.level != heatLevels-1 || c.region != 3 {
		t.Errorf("cell covering 0xC10 = %+v, want full write heat in VRAM", c)
	}
	md := testModel(newMockCPU())
	rows := md.miniMemoryRows(&s, 32, 8)
	if len(rows) != 8 || ansi.StringWidth(rows[0]) != 32 {
		t.Errorf("mini memory = %d rows × %d cols, want 8 × 32", len(rows), ansi.StringWidth(rows[0]))
	}
}

func TestBigScreenFitsTerminal(t *testing.T) {
	for _, sz := range [][2]int{{fullW, fullH}, {compactW, compactH}, {130, 40}, {220, 60}} {
		m := press(ticks(realGame(t, "snake.asm"), 30), "z")
		m, _ = m.Update(bt.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > sz[0] {
				t.Errorf("%dx%d: line %d is %d wide", sz[0], sz[1], i, w)
				break
			}
		}
		if !strings.Contains(strings.Join(lines, "\n"), "SCORE") {
			t.Errorf("%dx%d: big screen lost the score", sz[0], sz[1])
		}
	}
}

// Game keys still reach the game in big-screen mode.
func TestBigScreenStillPlays(t *testing.T) {
	sp := newSpy()
	press(asTea(testModel(sp)), "z", "up", "left", "enter")
	want := []uint16{keyUp, keyLeft, keyEnter}
	if len(sp.keys) != len(want) {
		t.Fatalf("keys = %v, want %v", sp.keys, want)
	}
}

func TestHelpMentionsBigScreen(t *testing.T) {
	m := press(asTea(testModel(newSpy())), "?")
	if !strings.Contains(ansi.Strip(m.View()), "big game screen") {
		t.Error("help should explain z")
	}
}
