package cpu

import "testing"

func TestJumps(t *testing.T) {
	cases := []struct {
		op      uint16
		name    string
		z, n, c bool // flags that make the jump taken
	}{
		{0x31, "jz", true, false, false},
		{0x32, "jnz", false, false, false},
		{0x33, "jc", false, false, true},
		{0x34, "jnc", false, false, false},
		{0x35, "jn", false, true, false},
		{0x36, "jnn", false, false, false},
	}
	for _, tc := range cases {
		c := boot(w(tc.op, 0, 0), 0x123)
		c.Z, c.N, c.C = tc.z, tc.n, tc.c
		c.Step()
		if c.PC != 0x123 {
			t.Errorf("%s taken: PC=%03X, want 123", tc.name, c.PC)
		}
		c = boot(w(tc.op, 0, 0), 0x123)
		c.Z, c.N, c.C = !tc.z, !tc.n, !tc.c
		c.Step()
		if c.PC != 2 {
			t.Errorf("%s not taken: PC=%03X, want 002", tc.name, c.PC)
		}
	}
	c := boot(w(0x30, 0, 0), 0x456)
	c.Step()
	if c.PC != 0x456 {
		t.Errorf("jmp: PC=%03X", c.PC)
	}
}

func TestPushPop(t *testing.T) {
	c := boot(w(0x3A, 0, 1), w(0x3B, 2, 0))
	c.R[1] = 0xCAFE
	c.Step()
	if c.SP != 0xBEF || c.Mem[0xBEF] != 0xCAFE {
		t.Errorf("push: SP=%03X M[BEF]=%04X", c.SP, c.Mem[0xBEF])
	}
	c.Step()
	if c.R[2] != 0xCAFE || c.SP != 0xBF0 {
		t.Errorf("pop: R2=%04X SP=%03X", c.R[2], c.SP)
	}
}

func TestCallRet(t *testing.T) {
	c := New()
	c.Load([]uint16{w(0x38, 0, 0), 0x020}, 0x010) // call 0x020 at 0x010
	c.Load([]uint16{w(0x39, 0, 0)}, 0x020)         // ret
	c.PC = 0x010
	c.Step()
	if c.PC != 0x020 || c.Mem[0xBEF] != 0x012 || c.SP != 0xBEF {
		t.Errorf("call: PC=%03X ret addr=%03X SP=%03X", c.PC, c.Mem[0xBEF], c.SP)
	}
	c.Step()
	if c.PC != 0x012 || c.SP != 0xBF0 {
		t.Errorf("ret: PC=%03X SP=%03X", c.PC, c.SP)
	}
}

func TestStackWrap(t *testing.T) {
	c := boot(w(0x3B, 1, 0))
	c.SP = 0xFFF
	c.Step()
	if c.SP != 0x000 || c.Halted {
		t.Errorf("pop at FFF: SP=%03X halted=%v", c.SP, c.Halted)
	}
	c = boot(w(0x3A, 0, 1))
	c.SP = 0x000
	c.Step()
	if c.SP != 0xFFF {
		t.Errorf("push at 000: SP=%03X, want FFF", c.SP)
	}
}
