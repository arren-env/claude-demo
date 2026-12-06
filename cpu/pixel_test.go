package cpu

import (
	"testing"

	"gift16/isa"
)

func TestLastPixelWriteTracksRunsAndSteps(t *testing.T) {
	c := New()
	c.Load([]uint16{0x0300, 0x0005, 0x0600, isa.VRAM, 0x0600, isa.VRAM}, 0)
	if _, ok := c.LastPixelWrite(isa.VRAM); ok {
		t.Fatal("an untouched pixel should have no writer")
	}
	c.Run(2)
	first, ok := c.LastPixelWrite(isa.VRAM)
	if !ok || first.PC != 2 || first.Words != [2]uint16{0x0600, isa.VRAM} {
		t.Fatalf("Run did not record the store: %+v, %t", first, ok)
	}
	c.Step()
	last, ok := c.LastPixelWrite(isa.VRAM)
	if !ok || last.PC != 4 {
		t.Fatalf("Step did not replace the last writer: %+v, %t", last, ok)
	}
	c.Reset()
	if _, ok := c.LastPixelWrite(isa.VRAM); ok {
		t.Fatal("reset should clear pixel write history")
	}
}

func TestLastPixelWriteKeepsInstructionBeforeSelfOverwrite(t *testing.T) {
	c := New()
	c.Load([]uint16{0x0600, isa.VRAM}, isa.VRAM)
	c.PC = isa.VRAM
	c.Step()
	write, ok := c.LastPixelWrite(isa.VRAM)
	if !ok || write.PC != isa.VRAM || write.Words != [2]uint16{0x0600, isa.VRAM} || c.Mem[isa.VRAM] != 0 {
		t.Fatalf("wanted the original store instruction after it overwrote itself: %+v, %t", write, ok)
	}
	c.Load([]uint16{7}, isa.VRAM)
	if _, ok := c.LastPixelWrite(isa.VRAM); ok {
		t.Fatal("loading a new word should clear the previous writer")
	}
}
