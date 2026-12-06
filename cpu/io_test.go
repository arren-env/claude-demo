package cpu

import (
	"strings"
	"testing"
)

// ldAbs builds "ld r<rd>, [addr]".
func ldAbs(rd, addr uint16) []uint16 { return []uint16{w(0x04, rd, 0), addr} }

func TestKeyClearsOnRead(t *testing.T) {
	c := boot(append(ldAbs(1, 0xBF0), ldAbs(2, 0xBF0)...)...)
	c.SetKey(3)
	c.Run(2)
	if c.R[1] != 3 || c.R[2] != 0 {
		t.Errorf("KEY reads %d then %d, want 3 then 0", c.R[1], c.R[2])
	}
}

func TestRandSequence(t *testing.T) {
	c := boot(append(append(ldAbs(1, 0xBF1), ldAbs(2, 0xBF1)...), ldAbs(3, 0xBF1)...)...)
	c.Run(3)
	if c.R[1] != 0xD30F || c.R[2] != 0xF1A5 || c.R[3] != 0x1734 {
		t.Errorf("RAND = %04X %04X %04X, want D30F F1A5 1734", c.R[1], c.R[2], c.R[3])
	}
	c = boot(ldAbs(1, 0xBF1)...)
	c.SetSeed(0)
	c.Run(1)
	if c.R[1] == 0 {
		t.Error("SetSeed(0) must not produce a stuck zero generator")
	}
}

func TestFrame(t *testing.T) {
	c := boot(ldAbs(1, 0xBF2)...)
	c.Tick()
	c.Tick()
	c.Run(1)
	if c.R[1] != 2 || c.Frame != 2 {
		t.Errorf("FRAME = %d, want 2", c.R[1])
	}
}

func TestIOWritesIgnoredAndReservedReadsZero(t *testing.T) {
	c := boot(w(0x06, 0, 1), 0xBF2, w(0x04, 2, 0), 0xBF5)
	c.R[1] = 99
	c.Mem[0xBF5] = 7
	c.Run(2)
	if c.Frame != 0 || c.R[2] != 0 || c.Heat.Write[0xBF2] != 255 {
		t.Errorf("Frame=%d reserved=%d writeHeat=%d", c.Frame, c.R[2], c.Heat.Write[0xBF2])
	}
}

func TestHeatDecay(t *testing.T) {
	var h Heat
	h.Write[5], h.Read[6], h.Fetch[7] = 255, 50, 100
	h.Decay(100)
	if h.Write[5] != 155 || h.Read[6] != 0 || h.Fetch[7] != 0 {
		t.Errorf("after Decay(100): %d %d %d, want 155 0 0", h.Write[5], h.Read[6], h.Fetch[7])
	}
}

func TestIllegalOpcode(t *testing.T) {
	c := boot(0xFF00)
	c.Run(10)
	if !c.Halted || !strings.Contains(c.Fault, "0xFF") {
		t.Errorf("Halted=%v Fault=%q", c.Halted, c.Fault)
	}
	if n := c.Run(10); n != 0 {
		t.Errorf("Run after fault executed %d", n)
	}
}

func TestRunStopsAtHalt(t *testing.T) {
	c := boot(0, 0, w(0x01, 0, 0), 0)
	if n := c.Run(100); n != 3 || c.PC != 3 {
		t.Errorf("Run = %d, PC=%03X; want 3, 003", n, c.PC)
	}
}

func TestRunawayPCNoPanic(t *testing.T) {
	c := New() // all nops: PC sweeps through I/O and VRAM and wraps
	c.Run(5000)
	if c.Halted || c.PC != 5000&0xFFF {
		t.Errorf("PC=%03X halted=%v", c.PC, c.Halted)
	}
}

func TestRunNoAlloc(t *testing.T) {
	c := boot(w(0x1C, 1, 0), w(0x30, 0, 0), 0) // inc r1; jmp 0
	if a := testing.AllocsPerRun(10, func() { c.Run(1000) }); a != 0 {
		t.Errorf("Run allocates %v times", a)
	}
}
