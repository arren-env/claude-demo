package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gift16/isa"
)

const (
	bootFrames = 120                // 2 s at 60 fps
	bootSweep  = bootFrames * 3 / 4 // memory test finishes at 1.5 s
	bootBarW   = 24                 // progress bar cells
)

// bootStep advances the fake POST: the memory test lights every word as it
// "checks" it, so the heatmap sweeps 0x000 → 0xFFF. The CPU does not run.
func (m *Model) bootStep() {
	from := m.bootFrame * isa.MemSize / bootSweep
	m.bootFrame++
	to := min(m.bootFrame*isa.MemSize/bootSweep, isa.MemSize)
	h := &m.mach.State().Heat
	for a := from; a < to; a++ {
		h.Write[a] = 255
	}
	if m.bootFrame >= bootFrames {
		m.booting = false
	}
}

func (m Model) viewBoot() string {
	tested := min(m.bootFrame*isa.MemSize/bootSweep, isa.MemSize)
	done := tested >= isa.MemSize
	ok := func(s string) string { return m.st.ok.Render(s) }
	row := func(label, value string, pass bool) string {
		v := m.st.fg.Render(value)
		if pass {
			v += "  " + ok("OK")
		}
		return m.st.dim.Render(label) + v
	}

	filled := tested * bootBarW / isa.MemSize
	bar := m.st.write.Render(strings.Repeat("█", filled)) + m.st.dim.Render(strings.Repeat("░", bootBarW-filled))

	name := ""
	if m.cur < len(m.progs) {
		name = m.progs[m.cur].Name
	}
	lines := []string{
		m.st.title.Render("GIFT-16 BIOS v1.0"),
		m.st.dim.Render("Claude Code Build Day · GIFT City 2026"),
		"",
		row("CPU ........ ", "GIFT-16 16-bit", true),
		row("REGISTERS .. ", "R0–R7 PC SP ZNC", true),
		row("MEMORY TEST  ", fmt.Sprintf("0x%03X / 0xFFF", max(tested-1, 0)), done),
		"             " + bar,
	}
	if done {
		lines = append(lines,
			row("VRAM ....... ", "32×32 · 16 colours", true),
			row("KEYBOARD ... ", "arrows · WASD", true),
			"",
			m.st.hi.Render("Booting "+name+"…"),
		)
	}
	lines = append(lines, "", m.st.dim.Render("press any key to skip"))

	postW := min(max(m.w-rightW-2, 30), 46) // keep text next to the heatmap on wide screens
	post := make([]string, len(lines))
	for i, l := range lines {
		post[i] = fit(l, postW)
	}
	screen := lipgloss.JoinHorizontal(lipgloss.Center,
		strings.Join(post, "\n"),
		m.paneMemory(rightW, memH))
	return lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, screen)
}

// paneHelp is the "?" overlay.
func (m Model) paneHelp() string {
	k := func(keys, what string) string {
		return m.st.hi.Render(fmt.Sprintf("%-14s", keys)) + m.st.fg.Render(what)
	}
	body := []string{
		k("space", "run / pause"),
		k("s", "single-step one instruction (paused)"),
		k("+  -", "clock speed: 1 Hz … 1 MHz, MAX"),
		k("r", "reset and reload the program"),
		k("p", "next program"),
		k("m", "back to the game launcher"),
		k("e", "edit source · ctrl+s / F5 assemble · esc cancel"),
		k("i", "inspect a pixel and find its last writer"),
		k("z", "board view (game left half) ↔ full developer view"),
		k("←↑↓→  wasd", "game input (KEY port 1–4)"),
		k("enter", "game input (KEY 5: start / restart)"),
		k("?", "this help"),
		k("q  ctrl+c", "quit"),
		"",
		m.st.fetch.Render("● fetch ") + m.st.read.Render("● read ") + m.st.write.Render("● write") +
			m.st.dim.Render("  memory glow · amber = running now"),
		"",
		m.st.dim.Render("press any key to close"),
	}
	return m.pane("HELP", body, 64, len(body)+2)
}
