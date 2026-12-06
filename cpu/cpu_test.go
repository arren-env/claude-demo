package cpu

import (
	"reflect"
	"testing"
)

// w encodes word 0 of an instruction: op<<8 | a<<4 | b.
func w(op, a, b uint16) uint16 { return op<<8 | a<<4 | b }

// boot returns a CPU with prog loaded at 0x000.
func boot(prog ...uint16) *CPU {
	c := New()
	c.Load(prog, 0)
	return c
}

func steps(c *CPU, n int) {
	for i := 0; i < n; i++ {
		c.Step()
	}
}

func TestReset(t *testing.T) {
	c := boot(w(0x03, 1, 0), 0x1234)
	c.Step()
	c.Mem[0x900] = 7
	c.Z, c.Halted, c.Fault, c.Cycles = true, true, "x", 9
	c.Reset()
	if c.SP != 0xBF0 || c.PC != 0 || c.R != [8]uint16{} || c.Z || c.Halted || c.Fault != "" || c.Cycles != 0 {
		t.Errorf("registers not reset: %+v", c.R)
	}
	if c.Mem != [4096]uint16{} {
		t.Error("memory not zeroed")
	}
	if New().SP != 0xBF0 {
		t.Error("New() must return a reset CPU")
	}
}

func TestLdiMov(t *testing.T) {
	c := boot(w(0x03, 1, 0), 0x1234, w(0x02, 2, 1))
	steps(c, 2)
	if c.R[2] != 0x1234 || c.PC != 3 || c.Cycles != 2 {
		t.Errorf("R2=%04X PC=%d Cycles=%d, want 1234, 3, 2", c.R[2], c.PC, c.Cycles)
	}
}

func TestLdiMovKeepFlags(t *testing.T) {
	c := boot(w(0x03, 1, 0), 0, w(0x02, 2, 1))
	c.C, c.N = true, true
	steps(c, 2)
	if c.Z || !c.C || !c.N {
		t.Error("ldi/mov must not change flags")
	}
}

func TestLdSt(t *testing.T) {
	c := boot(
		w(0x03, 1, 0), 0xBEEF, // ldi r1, 0xBEEF
		w(0x06, 0, 1), 0x900, // st [0x900], r1
		w(0x04, 3, 0), 0x900, // ld r3, [0x900]
		w(0x03, 5, 0), 0x10, //  ldi r5, 0x10
		w(0x07, 5, 1), 0xC00, // st [r5+0xC00], r1
		w(0x05, 4, 5), 0xC00, // ld r4, [r5+0xC00]
	)
	steps(c, 6)
	if c.Mem[0x900] != 0xBEEF || c.R[3] != 0xBEEF {
		t.Errorf("absolute: M[900]=%04X R3=%04X", c.Mem[0x900], c.R[3])
	}
	if c.Mem[0xC10] != 0xBEEF || c.R[4] != 0xBEEF {
		t.Errorf("indexed: M[C10]=%04X R4=%04X", c.Mem[0xC10], c.R[4])
	}
}

func TestAddressWrap(t *testing.T) {
	c := boot(w(0x03, 5, 0), 0xFFF, w(0x03, 1, 0), 42, w(0x07, 5, 1), 2)
	steps(c, 3)
	if c.Mem[0x001] != 42 {
		t.Errorf("M[001]=%d, want 42 (0xFFF+2 wraps)", c.Mem[0x001])
	}
	c = New()
	c.PC = 0xFFF
	c.Step() // nop at 0xFFF
	if c.PC != 0 {
		t.Errorf("PC=%03X, want wrap to 000", c.PC)
	}
}

func TestStepAccesses(t *testing.T) {
	c := boot(w(0x04, 0, 0), 0x900)
	got := c.Step()
	want := []Access{{0x000, Fetch}, {0x001, Fetch}, {0x900, Read}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("accesses %v, want %v", got, want)
	}
	if c.Heat.Read[0x900] != 255 || c.Heat.Fetch[0x001] != 255 {
		t.Error("heat not set on access")
	}
}

func TestHalt(t *testing.T) {
	c := boot(w(0x01, 0, 0))
	c.Step()
	if !c.Halted {
		t.Error("halt did not halt")
	}
}
