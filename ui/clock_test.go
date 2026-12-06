package ui

import (
	"testing"
	"time"

	bt "github.com/charmbracelet/bubbletea"
)

// tickAt sends n UI ticks spaced `every` apart, starting at t0.
func tickAt(m bt.Model, t0 time.Time, every time.Duration, n int) bt.Model {
	for i := 0; i < n; i++ {
		m, _ = m.Update(tickMsg(t0.Add(time.Duration(i) * every)))
	}
	return m
}

// A slow terminal may only redraw ~30 times a second. The clock and the
// games' 60 Hz FRAME timer must still keep real time.
func TestClockKeepsRealTimeWhenScreenIsSlow(t *testing.T) {
	sp := newSpy()
	m := asTea(testModel(sp))
	t0 := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	tickAt(m, t0, time.Second/30, 31) // 1 s of wall time at 30 fps
	if sp.ran < 98_000 || sp.ran > 102_000 {
		t.Errorf("100 kHz for 1 s at 30 fps ran %d instructions, want ~100000", sp.ran)
	}
	if f := sp.State().Frame; f < 58 || f > 62 {
		t.Errorf("FRAME advanced %d times in 1 s, want ~60", f)
	}
}

func TestClockKeepsRealTimeAt60fps(t *testing.T) {
	sp := newSpy()
	m := asTea(testModel(sp))
	t0 := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	tickAt(m, t0, time.Second/60, 61)
	if sp.ran < 98_000 || sp.ran > 102_000 {
		t.Errorf("100 kHz for 1 s at 60 fps ran %d, want ~100000", sp.ran)
	}
}

// After a long stall (laptop asleep, window dragged) don't try to run
// seconds of backlog in one go: catch up a few frames at most.
func TestLongStallDoesNotSpiral(t *testing.T) {
	sp := newSpy()
	m := asTea(testModel(sp))
	t0 := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	m, _ = m.Update(tickMsg(t0))
	before := sp.ran
	m.Update(tickMsg(t0.Add(5 * time.Second)))
	if got := sp.ran - before; got > maxCatchUp*2000 {
		t.Errorf("after a 5 s stall one tick ran %d instructions, want ≤ %d", got, maxCatchUp*2000)
	}
}

func TestPausedClockStillTicksFrameButRunsNothing(t *testing.T) {
	sp := newSpy()
	m := paused(asTea(testModel(sp)))
	t0 := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	tickAt(m, t0, time.Second/30, 31)
	if sp.ran != 0 {
		t.Errorf("paused machine ran %d", sp.ran)
	}
}
