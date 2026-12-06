package isa

import "testing"

// want is §4.3 of plan.md, copied by hand so the table is checked
// against the spec rather than against itself.
var want = []Op{
	{0x00, "nop", None, 1}, {0x01, "halt", None, 1},
	{0x02, "mov", RdRs, 1}, {0x03, "ldi", RdImm, 2},
	{0x04, "ld", RdAbs, 2}, {0x05, "ld", RdIdx, 2},
	{0x06, "st", AbsRs, 2}, {0x07, "st", IdxRs, 2},
	{0x10, "add", RdRs, 1}, {0x11, "sub", RdRs, 1}, {0x12, "mul", RdRs, 1},
	{0x13, "div", RdRs, 1}, {0x14, "mod", RdRs, 1}, {0x15, "and", RdRs, 1},
	{0x16, "or", RdRs, 1}, {0x17, "xor", RdRs, 1},
	{0x18, "shl", RdN, 1}, {0x19, "shr", RdN, 1}, {0x1A, "cmp", RdRs, 1},
	{0x1B, "not", Rd, 1}, {0x1C, "inc", Rd, 1}, {0x1D, "dec", Rd, 1},
	{0x20, "addi", RdImm, 2}, {0x21, "subi", RdImm, 2},
	{0x25, "andi", RdImm, 2}, {0x2A, "cmpi", RdImm, 2},
	{0x30, "jmp", Imm, 2}, {0x31, "jz", Imm, 2}, {0x32, "jnz", Imm, 2},
	{0x33, "jc", Imm, 2}, {0x34, "jnc", Imm, 2}, {0x35, "jn", Imm, 2},
	{0x36, "jnn", Imm, 2}, {0x38, "call", Imm, 2}, {0x39, "ret", None, 1},
	{0x3A, "push", Rs, 1}, {0x3B, "pop", Rd, 1},
}

func TestOpsTable(t *testing.T) {
	if len(Ops) != len(want) {
		t.Fatalf("len(Ops) = %d, want %d", len(Ops), len(want))
	}
	seen := map[uint8]bool{}
	for _, op := range Ops {
		if seen[op.Code] {
			t.Errorf("duplicate code 0x%02X", op.Code)
		}
		seen[op.Code] = true
		if wantSize := map[bool]int{true: 2, false: 1}[op.Shape.HasImm()]; op.Size != wantSize {
			t.Errorf("%s: size %d, shape implies %d", op.Name, op.Size, wantSize)
		}
	}
	for _, w := range want {
		got, ok := ByCode(w.Code)
		if !ok || got != w {
			t.Errorf("ByCode(0x%02X) = %+v, %v; want %+v", w.Code, got, ok, w)
		}
	}
}

func TestByName(t *testing.T) {
	if n := len(ByName("ld")); n != 2 {
		t.Errorf("ByName(ld) returned %d ops, want 2", n)
	}
	if n := len(ByName("ADD")); n != 1 {
		t.Errorf("ByName is case-insensitive: ADD returned %d ops, want 1", n)
	}
	if ops := ByName("mvo"); ops != nil {
		t.Errorf("ByName(mvo) = %v, want nil", ops)
	}
	if _, ok := ByCode(0xFF); ok {
		t.Error("ByCode(0xFF) should be unknown")
	}
}

func TestMemoryMap(t *testing.T) {
	if KEY != 0xBF0 || RAND != 0xBF1 || FRAME != 0xBF2 || VRAM != 0xC00 || MemSize != 4096 || SPInit != 0xBF0 {
		t.Error("memory map constants differ from §4.4")
	}
}
