package ui

import (
	"strings"
	"testing"

	bt "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"gift16/asm"
	"gift16/cpu"
	"gift16/programs"
)

// realGame runs one bundled game on the real CPU at the default speed.
func realGame(t *testing.T, name string) bt.Model {
	t.Helper()
	var ps []Program
	for _, p := range programs.All {
		ps = append(ps, Program{Name: p.Name, Src: p.Src})
	}
	md := New(cpu.New(), ps, WithStartProgram(name)).(Model)
	if md.progs[md.cur].Name != name {
		t.Fatalf("program %s not found", name)
	}
	m, _ := md.Update(bt.WindowSizeMsg{Width: fullW, Height: fullH})
	return m
}

// sourceTop is the first source line number visible in the source pane.
func sourceTop(m bt.Model) string {
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	return strings.Fields(strings.Trim(lines[2][:12], "│ ▶▌"))[0]
}

func TestRoutineAt(t *testing.T) {
	md := testModel(newSpy())
	md.install("", asm.Program{Labels: map[string]uint16{"start": 0, "loop": 0x10, "draw": 0x20}})
	for pc, want := range map[uint16]string{0x00: "start", 0x0F: "start", 0x10: "loop", 0x15: "loop", 0x20: "draw", 0x7FF: "draw"} {
		if got := md.routineAt(pc).name; got != want {
			t.Errorf("routineAt(0x%03X) = %q, want %q", pc, got, want)
		}
	}
}

func TestProfileSharesAddUp(t *testing.T) {
	md := testModel(newSpy())
	md.install("", asm.Program{Labels: map[string]uint16{"work": 0, "wait": 0x10}})
	for i := 0; i < 30; i++ {
		md.sample(0x12) // wait
	}
	for i := 0; i < 10; i++ {
		md.sample(0x03) // work
	}
	top := md.topRoutines(5)
	if len(top) != 2 || top[0].name != "wait" || top[0].share < 0.74 || top[0].share > 0.76 {
		t.Errorf("top routines = %+v, want wait 75%% first", top)
	}
}

// The bug the user saw: at game speed the source pane scrolled almost every
// frame. It must hold still while the game runs.
func TestSourceViewHoldsStillWhileGameRuns(t *testing.T) {
	for _, name := range []string{"snake.asm", "blockfall.asm"} {
		t.Run(name, func(t *testing.T) {
			m := ticks(realGame(t, name), 60) // settle
			top, moves := sourceTop(m), 0
			for f := 0; f < 120; f++ {
				m = ticks(m, 1)
				if next := sourceTop(m); next != top {
					moves++
					top = next
				}
			}
			if moves > 1 {
				t.Errorf("source pane scrolled %d times in 2 s, want ≤ 1", moves)
			}
		})
	}
}

func TestWindowsSourceDoesNotMoveTerminalCursor(t *testing.T) {
	md := New(cpu.New(), []Program{{Name: "windows.asm", Src: "; Windows source\r\nstart: nop\r\njmp start\r\n"}}).(Model)
	for _, size := range []bt.WindowSizeMsg{{Width: compactW, Height: compactH}, {Width: fullW, Height: fullH}} {
		model, _ := md.Update(size)
		if strings.ContainsRune(model.View(), '\r') {
			t.Errorf("%d×%d frame contains a carriage return from the source pane", size.Width, size.Height)
		}
	}
}

func TestFastSpeedShowsHotLinesNotJumpingMarker(t *testing.T) {
	m := ticks(realGame(t, "snake.asm"), 90)
	src := strings.Join(strings.Split(ansi.Strip(m.(Model).paneSource(40, 43)), "\n"), "\n")
	if strings.Contains(src, "▶") {
		t.Error("at 100 kHz the source pane should not show the jumping ▶ marker")
	}
	if !strings.Contains(src, "▌") || !strings.Contains(src, "wait_frame") {
		t.Errorf("running lines (the wait_frame loop) should glow in the gutter:\n%s", src)
	}
}

func TestPausedShowsExactLine(t *testing.T) {
	m := ticks(realGame(t, "snake.asm"), 30)
	m = press(m, "space", "s")
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "▶") || !strings.Contains(v, "DISASSEMBLY") {
		t.Error("paused: source ▶ line and disassembly should be shown")
	}

}

func TestRegisterPaneRefreshesAtReadableRate(t *testing.T) {
	m := ticks(realGame(t, "blockfall.asm"), 15)
	registers := func(m bt.Model) string { return m.(Model).paneRegisters(middleW, 10) }
	first := registers(m)
	for frame := 1; frame < 15; frame++ {
		m = ticks(m, 1)
		if registers(m) != first {
			t.Fatalf("register pane changed after just %d frames", frame)
		}
	}
	m = ticks(m, 1)
	if registers(m) == first {
		t.Fatal("register pane should refresh after a quarter second")
	}
}

func TestRegisterPaneShowsPauseAndStepImmediately(t *testing.T) {
	m := ticks(realGame(t, "blockfall.asm"), 2)
	m = press(m, "space")
	md := m.(Model)
	before := md.paneRegisters(middleW, 10)
	if !strings.Contains(ansi.Strip(before), "NOW ") {
		t.Fatal("pausing should immediately show the current instruction")
	}
	md = press(m, "s").(Model)
	if md.paneRegisters(middleW, 10) == before {
		t.Fatal("single-stepping should immediately refresh the registers")
	}
}

func TestActivityExplainsSnake(t *testing.T) {
	m := ticks(realGame(t, "snake.asm"), 120)
	v := ansi.Strip(m.View())
	for _, want := range []string{"ACTIVITY", "wait_frame", "waits for next frame", "idle", "%"} {
		if !strings.Contains(v, want) {
			t.Errorf("activity pane missing %q", want)
		}
	}
	if !strings.Contains(v, "IN  wait_frame") {
		t.Error("registers NOW line should name the routine at speed, not flicker through instructions")
	}
}

func TestActivityShowsBusyDemo(t *testing.T) {
	m := ticks(realGame(t, "demo.asm"), 120)
	act := ansi.Strip(m.(Model).paneActivity(rightW, 10))
	if !strings.Contains(act, "col_loop") || !strings.Contains(act, "never waits") {
		t.Errorf("demo spends its time drawing pixels in col_loop, never waiting:\n%s", act)
	}
}

// Short routines (moving the snake, drawing the score) take <1% of the time
// but are the interesting part: the pane must show that they run, and how often.
func TestActivityShowsWhatRanEachSecond(t *testing.T) {
	// Frame 120: still alive (with no input Snake hits the wall at ~2.7 s).
	m := ticks(realGame(t, "snake.asm"), 120)
	act := ansi.Strip(m.(Model).paneActivity(middleW, fullH-2-dispH-regsH)) // real 160×45 size
	for _, want := range []string{"step_snake", "×/s"} {
		if !strings.Contains(act, want) {
			t.Errorf("activity should list routines that ran, with runs per second; missing %q:\n%s", want, act)
		}
	}
	md := m.(Model)
	if r := md.runsPerSecond("wait_frame"); r < 50 || r > 70 {
		t.Errorf("wait_frame runs every frame: got %.0f×/s, want ~60", r)
	}
	if r := md.runsPerSecond("step_snake"); r < 6 || r > 14 {
		t.Errorf("snake moves every 6 frames: step_snake %.0f×/s, want ~10", r)
	}
}

func disasmTop(m bt.Model) string {
	for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if i := strings.Index(l, "0x"); i > 120 {
			return strings.TrimSpace(l[i : i+5])
		}
	}
	return ""
}

func TestDisassemblyHoldsStillWhileGameRuns(t *testing.T) {
	m := ticks(realGame(t, "snake.asm"), 60)
	prev, moves := disasmTop(m), 0
	for f := 0; f < 60; f++ {
		m = ticks(m, 1)
		if top := disasmTop(m); top != prev {
			moves++
			prev = top
		}
	}
	if moves > 1 {
		t.Errorf("disassembly jumped %d times in 1 s of Snake, want ≤ 1", moves)
	}
	if v := ansi.Strip(m.View()); !strings.Contains(v, "DISASSEMBLY") || !strings.Contains(v, "ACTIVITY") {
		t.Error("full layout at speed should show both ACTIVITY and DISASSEMBLY")
	}
}

// At the real 160×45 size, the activity pane must have room for the
// routines that matter, not just the every-frame helpers.
func TestActivityFitsMovingRoutinesAtRealSize(t *testing.T) {
	m := ticks(realGame(t, "snake.asm"), 120)
	if v := ansi.Strip(m.View()); !strings.Contains(v, "step_snake") {
		t.Errorf("step_snake (moves the snake 10×/s) should be listed at 160×45")
	}
	cm, _ := ticks(realGame(t, "snake.asm"), 120).Update(bt.WindowSizeMsg{Width: compactW, Height: compactH})
	if v := ansi.Strip(cm.View()); !strings.Contains(v, "ACTIVITY") {
		t.Error("compact layout should show ACTIVITY too")
	}
}
