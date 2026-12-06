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
	for _, want := range []string{"GAME", "SCORE", "MEMORY", "z developer view"} {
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

// The board scales with the space it gets: s columns and s half-rows per
// pixel, so pixels stay square.
func TestBoardScales(t *testing.T) {
	md := testModel(newMockCPU())
	for _, c := range []struct{ scale, rows, cols int }{{1, 16, 32}, {2, 32, 64}, {3, 48, 96}} {
		rows := md.bigVRAMRows(md.mach.State(), c.scale)
		if len(rows) != c.rows {
			t.Fatalf("scale %d: %d rows, want %d", c.scale, len(rows), c.rows)
		}
		for i, r := range rows {
			if w := ansi.StringWidth(r); w != c.cols {
				t.Fatalf("scale %d: row %d is %d wide, want %d", c.scale, i, w, c.cols)
			}
		}
	}
}

func TestBoardDrawsPixelsInPlace(t *testing.T) {
	md := testModel(newMockCPU())
	s := md.mach.State()
	s.Mem[int(isa.VRAM)+5*32+7] = 5 // pixel (7,5) green
	row := []rune(ansi.Strip(md.bigVRAMRows(s, 2)[5]))
	if string(row[14:16]) != "██" {
		t.Errorf("scale 2: pixel (7,5) should fill columns 14–15 of row 5, got %q", string(row[14:16]))
	}
	row = []rune(ansi.Strip(md.bigVRAMRows(s, 3)[8])) // half-rows 16,17 → both pixel row 5
	if string(row[21:24]) != "███" {
		t.Errorf("scale 3: pixel (7,5) should fill columns 21–23 of row 8, got %q", string(row[21:24]))
	}
}

// The user's ask: the board takes the left half of the screen, everything
// else the right half, and the board grows on bigger terminals.
func TestBoardTakesLeftHalf(t *testing.T) {
	for _, c := range []struct{ w, h, scale int }{{160, 45, 2}, {220, 60, 3}, {280, 75, 4}, {120, 40, 1}} {
		m := press(ticks(realGame(t, "snake.asm"), 10), "z")
		m, _ = m.Update(bt.WindowSizeMsg{Width: c.w, Height: c.h})
		md := m.(Model)
		if got := md.boardScale(); got != c.scale {
			t.Errorf("%dx%d: board scale %d, want %d", c.w, c.h, got, c.scale)
		}
		line := []rune(ansi.Strip(strings.Split(m.View(), "\n")[1]))
		if line[c.w/2-1] != '╮' || line[c.w/2] != '╭' {
			t.Errorf("%dx%d: board pane should end at column %d and the side panel start right after", c.w, c.h, c.w/2)
		}
	}
}

func TestWithBigScreenStartsInBoardView(t *testing.T) {
	md := New(newSpy(), []Program{{Name: "a.asm", Src: "nop\n"}}, WithBigScreen()).(Model)
	if !md.big {
		t.Error("WithBigScreen should start in the board view")
	}
}

func TestBoardRegistersUseReadableRefreshRate(t *testing.T) {
	m := press(ticks(realGame(t, "blockfall.asm"), 15), "z")
	rows := func(m bt.Model) string {
		lines := strings.Split(m.(Model).paneBigCPU(80, 6), "\n")
		return strings.Join(lines[2:5], "\n") // omit the live clock and instruction count
	}
	first := rows(m)
	m = ticks(m, 1)
	if rows(m) != first {
		t.Fatal("board registers changed before the next readout refresh")
	}
	m = ticks(m, 14)
	if rows(m) == first {
		t.Fatal("board registers did not refresh after 15 frames")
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
	if !strings.Contains(ansi.Strip(m.View()), "board view") {
		t.Error("help should explain z")
	}
}
