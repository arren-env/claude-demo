package ui

import (
	"fmt"
	"strings"
	"testing"

	bt "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"gift16/asm"
)

// fakeAsm stands in for the real assembler (P2): source "bad…" fails on
// line 2, anything else assembles to one word per non-empty line.
func fakeAsm(src string) asm.Program {
	if strings.HasPrefix(src, "bad") {
		return asm.Program{Errors: []asm.Error{{Line: 2, Msg: `unknown instruction "mvo"`}}}
	}
	p := asm.Program{AddrToLine: map[uint16]int{}}
	for i, l := range strings.Split(src, "\n") {
		if strings.TrimSpace(l) != "" {
			p.AddrToLine[uint16(len(p.Words))] = i + 1
			p.Words = append(p.Words, uint16(0x0100+i)) // halt-ish marker words
		}
	}
	return p
}

func editorModel(sp *spy) bt.Model {
	md := New(sp, []Program{{Name: "a.asm", Src: "nop\nnop\n"}, {Name: "b.asm", Src: "nop\n"}},
		WithAssembler(fakeAsm)).(Model)
	m, _ := md.Update(bt.WindowSizeMsg{Width: fullW, Height: fullH})
	return m
}

func typeText(m bt.Model, s string) bt.Model {
	for _, r := range s {
		if r == '\n' {
			m, _ = m.Update(bt.KeyMsg{Type: bt.KeyEnter})
			continue
		}
		m, _ = m.Update(bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func ctrlS(m bt.Model) bt.Model {
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyCtrlS})
	return m
}

func clearEditor(m bt.Model) bt.Model {
	md := m.(Model)
	md.ed.SetValue("")
	return md
}

// ---- P3.6 source pane

func TestSourceFollowsPC(t *testing.T) {
	src := make([]string, 300)
	for i := range src {
		src[i] = fmt.Sprintf("line%d", i+1)
	}
	md := testModel(newMockCPU())
	md.srcLine = src
	md.prog = asm.Program{Words: make([]uint16, 400), AddrToLine: map[uint16]int{0x146: 237}}
	md.mach.State().PC = 0x146
	md.running = false // paused: follow the exact PC line
	md.h = 35          // body 33 → pane 33 rows, like paneSource(40, 33)
	md.scrollSource()
	v := ansi.Strip(md.paneSource(40, 33))
	if !strings.Contains(v, "▶ 237 line237") {
		t.Errorf("line 237 should be marked ▶ and visible:\n%s", v)
	}
	if strings.Contains(v, "line1 ") {
		t.Error("source should scroll so the PC line is in view")
	}
	if !strings.Contains(v, "✓ 400 words") {
		t.Errorf("pane footer should report words:\n%s", v)
	}
}

// ---- P3.7 editor

func TestEditModeSwallowsCommandKeys(t *testing.T) {
	sp := newSpy()
	m := press(editorModel(sp), "e")
	if !m.(Model).editing {
		t.Fatal("e should enter edit mode")
	}
	m, cmd := m.Update(key("q"))
	if cmd != nil {
		if _, quit := cmd().(bt.QuitMsg); quit {
			t.Fatal("typing q in the editor must not quit")
		}
	}
	if !strings.Contains(m.(Model).ed.Value(), "q") {
		t.Error("q should be typed into the editor")
	}
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyEsc})
	if m.(Model).editing {
		t.Error("esc should leave edit mode")
	}
	if strings.Contains(m.(Model).progs[0].Src, "q") {
		t.Error("esc must not assemble or keep the edit")
	}
}

func TestEditorShowsInView(t *testing.T) {
	m := press(editorModel(newSpy()), "e")
	if v := ansi.Strip(m.View()); !strings.Contains(v, "EDIT") || !strings.Contains(v, "ctrl+s") {
		t.Errorf("edit mode should show an EDIT pane with ctrl+s hint")
	}
}

func TestCtrlSAssemblesAndRunsNewProgram(t *testing.T) {
	sp := newSpy()
	m := press(editorModel(sp), "e")
	m = typeText(clearEditor(m), "ldi\nadd\nhalt")
	resets := sp.resets
	m = ctrlS(m)
	md := m.(Model)
	if md.editing {
		t.Error("successful assemble should leave edit mode")
	}
	if sp.resets != resets+1 || sp.State().Mem[2] != 0x0102 {
		t.Errorf("machine should be reset and loaded with the new words (resets %d→%d, mem[2]=%04X)",
			resets, sp.resets, sp.State().Mem[2])
	}
	if !md.running || md.progs[0].Src != "ldi\nadd\nhalt" || len(md.srcLine) != 3 {
		t.Error("new source should be kept, shown and running")
	}
}

func TestF5AlsoAssembles(t *testing.T) {
	m := press(editorModel(newSpy()), "e")
	m = typeText(clearEditor(m), "nop")
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyF5})
	if m.(Model).editing {
		t.Error("F5 should assemble like ctrl+s")
	}
}

func TestTypoKeepsOldProgramRunning(t *testing.T) {
	sp := newSpy()
	m := editorModel(sp)
	before := sp.State().Mem[0]
	resets := sp.resets
	m = press(m, "e")
	m = typeText(clearEditor(m), "bad\nmvo r1")
	m = ctrlS(m)
	md := m.(Model)
	if !md.editing {
		t.Error("a failed assemble should stay in the editor")
	}
	if sp.resets != resets || sp.State().Mem[0] != before || md.progs[0].Src != "nop\nnop\n" {
		t.Error("old program must keep running untouched")
	}
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "✗ line 2") || !strings.Contains(v, `unknown instruction "mvo"`) {
		t.Errorf("errors should be listed with their line:\n%s", v)
	}
}

func TestEmptySourceIsAnError(t *testing.T) {
	sp := newSpy()
	m := press(editorModel(sp), "e")
	resets := sp.resets
	m = ctrlS(clearEditor(m))
	if !strings.Contains(ansi.Strip(m.View()), "program is empty") {
		t.Error(`empty source should report "program is empty"`)
	}
	if sp.resets != resets {
		t.Error("empty source must not reset the running program")
	}
}

// ---- P3.8 boot, status, help, program picker

func TestHaltedAndFaultShowInHeader(t *testing.T) {
	sp := newSpy()
	m := editorModel(sp)
	sp.State().Halted = true
	if !strings.Contains(ansi.Strip(m.View()), "HALTED") {
		t.Error("halted machine should show HALTED")
	}
	sp.State().Fault = "illegal opcode 0xFF at 0x010"
	if !strings.Contains(ansi.Strip(m.View()), "FAULT illegal opcode 0xFF at 0x010") {
		t.Error("fault text should be shown")
	}
}

func TestHelpOverlayToggles(t *testing.T) {
	m := press(editorModel(newSpy()), "?")
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "HELP") || !strings.Contains(v, "single-step") {
		t.Errorf("? should show the help overlay:\n%s", v)
	}
	m = press(m, "x")
	if strings.Contains(ansi.Strip(m.View()), "single-step") {
		t.Error("any key should close help")
	}
}

func TestProgramPickerCyclesAndLoads(t *testing.T) {
	sp := newSpy()
	m := editorModel(sp)
	resets := sp.resets
	m = press(m, "p")
	if m.(Model).cur != 1 || sp.resets != resets+1 {
		t.Errorf("p should load the next program (cur=%d)", m.(Model).cur)
	}
	m = press(m, "p")
	if m.(Model).cur != 0 {
		t.Error("p should wrap around to the first program")
	}
}

func TestBootScreenRunsThenHandsOver(t *testing.T) {
	sp := newSpy()
	md := New(sp, []Program{{Name: "a.asm", Src: "nop\n"}}, WithBoot()).(Model)
	m, _ := md.Update(bt.WindowSizeMsg{Width: fullW, Height: fullH})
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "GIFT-16 BIOS") {
		t.Fatalf("boot screen should show the BIOS:\n%s", v)
	}
	m = ticks(m, bootFrames/2)
	if sp.ran != 0 {
		t.Error("CPU must not run during boot")
	}
	hot := 0
	for _, v := range sp.State().Heat.Write {
		if v > 0 {
			hot++
		}
	}
	if hot == 0 {
		t.Error("memory test should sweep write-heat through memory")
	}
	m = ticks(m, bootFrames)
	if v := ansi.Strip(m.View()); strings.Contains(v, "BIOS") || !strings.Contains(v, "DISPLAY") {
		t.Error("after boot the main screen should appear")
	}
}

func TestAnyKeySkipsBoot(t *testing.T) {
	md := New(newSpy(), []Program{{Name: "a.asm", Src: "nop\n"}}, WithBoot()).(Model)
	m, _ := md.Update(bt.WindowSizeMsg{Width: fullW, Height: fullH})
	m = press(m, "x")
	if strings.Contains(ansi.Strip(m.View()), "BIOS") {
		t.Error("a key should skip the boot screen")
	}
	if !m.(Model).running {
		t.Error("the skipping key must not also pause the machine")
	}
}

func TestOverlaysFitTerminal(t *testing.T) {
	for _, sz := range [][2]int{{fullW, fullH}, {compactW, compactH}, {130, 40}} {
		boot := New(newSpy(), []Program{{Name: "a.asm", Src: "nop\n"}}, WithBoot()).(Model)
		edit := press(editorModel(newSpy()), "e")
		edit = typeText(edit, strings.Repeat("x", 300)) // long line must not widen the pane
		bad := ctrlS(typeText(clearEditor(press(editorModel(newSpy()), "e")), "bad\nmvo"))
		help := press(editorModel(newSpy()), "?")
		for name, m := range map[string]bt.Model{"boot": boot, "edit": edit, "errors": bad, "help": help} {
			m, _ = m.Update(bt.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			lines := strings.Split(ansi.Strip(m.View()), "\n")
			if len(lines) > sz[1] {
				t.Errorf("%s %dx%d: %d lines", name, sz[0], sz[1], len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > sz[0] {
					t.Errorf("%s %dx%d: line %d is %d wide", name, sz[0], sz[1], i, w)
					break
				}
			}
		}
	}
}
