package ui

import (
	"fmt"
	"sort"
	"strings"

	"gift16/asm"
	"gift16/cpu"
	"gift16/isa"
)

// At game speed the PC changes hundreds of thousands of times a second, so
// showing "the line running now" just flickers. Instead the UI samples the
// PC every few dozen instructions and shows where the CPU spends its time,
// per routine (the nearest label at or before the PC).

const (
	sampleChunk = 8    // instructions between PC samples
	profDecay   = 0.95 // per frame: the profile reflects roughly the last second
	slowHz      = 30   // at or below this clock (or paused) show the exact line
)

// routine is a labelled block of code.
type routine struct {
	name   string
	addr   uint16
	waits  bool    // contains a read of FRAME: this is the "wait for next frame" loop
	share  float64 // fraction of recent samples (topRoutines only)
	perSec float64 // frames per second it ran in (topRoutines only)
}

type profile struct {
	routines []routine // sorted by addr
	counts   []float64 // decayed PC-sample count per routine (time share)
	total    float64
	active   []float64          // decayed count of frames in which the routine ran
	owner    [isa.MemSize]int16 // address → routine index, -1 = none
	lineAddr map[int]uint16     // source line → address of its instruction
}

// buildProfile prepares routines from the assembled program's labels.
func buildProfile(p asm.Program) profile {
	pr := profile{lineAddr: map[int]uint16{}}
	for a, l := range p.AddrToLine {
		pr.lineAddr[l] = a
	}
	for name, a := range p.Labels {
		pr.routines = append(pr.routines, routine{name: name, addr: a})
	}
	sort.Slice(pr.routines, func(i, j int) bool {
		if pr.routines[i].addr != pr.routines[j].addr {
			return pr.routines[i].addr < pr.routines[j].addr
		}
		return pr.routines[i].name < pr.routines[j].name
	})
	// A routine "waits" if one of its instructions reads the FRAME port.
	frame := fmt.Sprintf("[0x%04X]", isa.FRAME)
	for i := range pr.routines {
		end := len(p.Words)
		if i+1 < len(pr.routines) {
			end = int(pr.routines[i+1].addr)
		}
		for a := int(pr.routines[i].addr); a < end && a < len(p.Words); {
			text, size := cpu.Disassemble(p.Words, uint16(a))
			if strings.Contains(text, frame) {
				pr.routines[i].waits = true
				break
			}
			a += max(size, 1)
		}
	}
	pr.counts = make([]float64, len(pr.routines))
	pr.active = make([]float64, len(pr.routines))
	for a := range pr.owner {
		pr.owner[a] = -1
	}
	for a := range p.Words {
		pr.owner[a] = int16(pr.index(uint16(a)))
	}
	return pr
}

func (pr profile) index(pc uint16) int {
	i := sort.Search(len(pr.routines), func(i int) bool { return pr.routines[i].addr > pc })
	return i - 1 // -1: before the first label
}

func (m Model) routineAt(pc uint16) routine {
	if i := m.prof.index(pc); i >= 0 {
		return m.prof.routines[i]
	}
	return routine{name: "(start)"}
}

func (m *Model) sample(pc uint16) {
	if i := m.prof.index(pc); i >= 0 {
		m.prof.counts[i]++
		m.prof.total++
	}
}

// endFrame updates the profile after a frame ran: which routines ran at
// all this frame (any word fetched since the last heat decay is at 255),
// then decays everything so the numbers cover roughly the last second.
func (m *Model) endFrame() {
	heat := &m.mach.State().Heat.Fetch
	ran := make([]bool, len(m.prof.routines))
	for a, h := range heat {
		if h == 255 {
			if i := m.prof.owner[a]; i >= 0 {
				ran[i] = true
			}
		}
	}
	for i := range m.prof.counts {
		m.prof.counts[i] *= profDecay
		m.prof.active[i] *= profDecay
		if ran[i] {
			m.prof.active[i]++
		}
	}
	m.prof.total *= profDecay
}

// runsPerSecond is how many frames per second the routine ran in (≤ 60).
func (m Model) runsPerSecond(name string) float64 {
	for i, r := range m.prof.routines {
		if r.name == name {
			return m.prof.active[i] * (1 - profDecay) * fps
		}
	}
	return 0
}

// topRoutines returns up to n routines by share of recent time, largest first.
func (m Model) topRoutines(n int) []routine {
	if m.prof.total <= 0 {
		return nil
	}
	var out []routine
	for i, c := range m.prof.counts {
		r := m.prof.routines[i]
		r.share = c / m.prof.total
		r.perSec = m.prof.active[i] * (1 - profDecay) * fps
		if r.share >= 0.005 || r.perSec >= 0.5 {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].share != out[j].share && (out[i].share >= 0.05 || out[j].share >= 0.05) {
			return out[i].share > out[j].share // where the time goes first
		}
		return out[i].perSec > out[j].perSec // then what runs most often
	})
	return out[:min(n, len(out))]
}

// traceExact reports whether the UI should follow the PC line by line:
// paused, single-stepping, or a clock slow enough for eyes.
func (m Model) traceExact() bool {
	hz := speeds[m.speed]
	return !m.running || (hz > 0 && hz <= slowHz)
}

// focusLine is the source line the source pane should keep in view:
// the PC line when tracing exactly, otherwise the first line of the
// routine where most time goes (it changes rarely, so the view is steady).
func (m Model) focusLine() int {
	if m.pixel.active {
		if write, ok := m.mach.State().LastPixelWrite(m.pixel.addr()); ok {
			return m.prog.AddrToLine[write.PC]
		}
		return 0
	}
	if m.traceExact() {
		return m.prog.AddrToLine[m.mach.State().PC]
	}
	if top := m.topRoutines(1); len(top) > 0 {
		for a := top[0].addr; int(a) < int(top[0].addr)+64; a++ {
			if l, ok := m.prog.AddrToLine[a]; ok {
				return max(l-1, 1) // include the label line
			}
		}
	}
	return m.prog.AddrToLine[m.mach.State().PC]
}

// scrollSource moves the source view only when the focus line is off screen
// (or about to be), then centres it.
func (m *Model) scrollSource() {
	inner := m.h - 2 - 2 - 1 // body minus pane border minus pane footer
	if inner < 3 {
		return
	}
	line := m.focusLine()
	if line <= 0 {
		return
	}
	const margin = 2
	if line < m.srcTop+1+margin || line > m.srcTop+inner-margin {
		m.srcTop = max(line-inner/3, 0)
	}
}

// paneActivity replaces the disassembly at speed: where the time goes.
func (m Model) paneActivity(w, h int) string {
	if h < 3 {
		return ""
	}
	const head = 3 // summary (2 lines) + column titles
	top := m.topRoutines(max(h-2-head-1, 0))
	waitShare := 0.0
	for _, r := range top {
		if r.waits {
			waitShare += r.share
		}
	}
	hz := float64(speeds[m.speed])
	if hz == 0 {
		hz = float64(m.ips)
	}
	work := (1 - waitShare) * hz / fps

	body := []string{}
	switch {
	case len(top) == 0:
		body = append(body, m.st.dim.Render("collecting samples…"), "")
	case waitShare > 0.05:
		body = append(body,
			m.st.fg.Render(fmt.Sprintf("~%.0f instructions of work each frame,", work)),
			m.st.fg.Render("then it waits for next frame ")+m.st.dim.Render(fmt.Sprintf("(%.0f%% idle)", waitShare*100)))
	default:
		body = append(body,
			m.st.hi.Render("busy every cycle:"),
			m.st.fg.Render("never waits for the next frame"))
	}
	const barW = 8
	body = append(body, m.st.dim.Render(fmt.Sprintf("%-12s %6s %-*s %4s", "routine", "runs", barW, "time", "")))
	for _, r := range top {
		filled := int(r.share*barW + 0.5)
		bar := m.st.fetch.Render(strings.Repeat("█", filled)) + m.st.dim.Render(strings.Repeat("░", barW-filled))
		note := ""
		if r.waits {
			note = m.st.read.Render(" waiting")
		}
		body = append(body, m.st.fg.Render(fmt.Sprintf("%-12.12s", r.name))+
			m.st.dim.Render(fmt.Sprintf(" %3.0f×/s ", r.perSec))+bar+
			m.st.hi.Render(fmt.Sprintf(" %3.0f%%", r.share*100))+note)
	}
	for len(body) < h-3 {
		body = append(body, "")
	}
	body = append(body, m.st.dim.Render("space pause · s step · - slow to follow lines"))
	return m.pane("ACTIVITY · last second", body, w, h)
}
