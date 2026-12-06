package cpu

import "testing"

func TestDisassemble(t *testing.T) {
	cases := []struct {
		words []uint16
		text  string
		size  int
	}{
		{[]uint16{0x0750, 0x0C00}, "st [r5+0x0C00], r0", 2},
		{[]uint16{0x1841}, "shl r4, 1", 1},
		{[]uint16{0xFF00}, ".word 0xFF00", 1},
		{[]uint16{0x0000}, "nop", 1},
		{[]uint16{0x0213}, "mov r1, r3", 1},
		{[]uint16{0x0320, 0x1234}, "ldi r2, 0x1234", 2},
		{[]uint16{0x0420, 0x0900}, "ld r2, [0x0900]", 2},
		{[]uint16{0x0525, 0x0C00}, "ld r2, [r5+0x0C00]", 2},
		{[]uint16{0x0601, 0x0900}, "st [0x0900], r1", 2},
		{[]uint16{0x1C30}, "inc r3", 1},
		{[]uint16{0x3100, 0x0146}, "jz 0x0146", 2},
		{[]uint16{0x3A07}, "push r7", 1},
		{[]uint16{0x3B60}, "pop r6", 1},
		{[]uint16{0x3900}, "ret", 1},
	}
	for _, tc := range cases {
		text, size := Disassemble(tc.words, 0)
		if text != tc.text || size != tc.size {
			t.Errorf("%04X: got %q/%d, want %q/%d", tc.words, text, size, tc.text, tc.size)
		}
	}
	// immediate wraps to the start of memory
	mem := make([]uint16, 4096)
	mem[0xFFF], mem[0] = 0x3000, 0x0010
	if text, _ := Disassemble(mem, 0xFFF); text != "jmp 0x0010" {
		t.Errorf("wrapped immediate: %q", text)
	}
}
