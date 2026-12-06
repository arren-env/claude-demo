package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"gift16/cpu"
)

func TestInspectPixelShowsWriterAndFreezesGame(t *testing.T) {
	machine := cpu.New()
	m := New(machine, []Program{{Name: "pixel.asm", Src: "ldi r0, 5\nst [VRAM], r0\nloop: jmp loop\n"}})
	m, _ = m.Update(tea.WindowSizeMsg{Width: fullW, Height: fullH})
	m = ticks(m, 1)
	m = press(m, "i")
	frame, cycles := machine.Frame, machine.Cycles
	m = ticks(m, 4)
	if machine.Frame != frame || machine.Cycles != cycles {
		t.Fatal("inspect should freeze the frame counter and CPU")
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"INSPECT PIXEL", "0xC00", "0x0005", "0x002", "st [0x0C00], r0", "▶   2", "◈"} {
		if !strings.Contains(view, want) {
			t.Errorf("inspector did not show %q", want)
		}
	}
	if strings.Count(view, "▔") != 2 {
		t.Error("full inspection should mark the pixel on both the display and memory map")
	}
	m = press(m, "right")
	view = ansi.Strip(m.View())
	if !strings.Contains(view, "0xC01") || !strings.Contains(view, "No write yet") {
		t.Fatal("moving to an untouched pixel should show its address and empty history")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = ticks(m, 1)
	if machine.Cycles <= cycles {
		t.Fatal("leaving inspect should resume a previously running game")
	}
}

func TestInspectPixelReturnsToPausedBigScreen(t *testing.T) {
	m := press(realGame(t, "blockfall.asm"), "space", "z", "i")
	if !strings.Contains(ansi.Strip(m.View()), "INSPECT PIXEL") {
		t.Fatal("inspecting from big screen should show the inspection panes")
	}
	m = press(m, "i")
	md := m.(Model)
	if md.running || !md.big || md.pixel.active {
		t.Fatal("closing inspection should restore the paused big-screen view")
	}
}
