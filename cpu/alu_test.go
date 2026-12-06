package cpu

import "testing"

func TestALU(t *testing.T) {
	type row struct {
		name    string
		prog    []uint16 // operates on r1 (dest) and r2 (source)
		r1, r2  uint16
		want    uint16
		z, n, c bool
	}
	R := func(op uint16) []uint16 { return []uint16{w(op, 1, 2)} }
	I := func(op, imm uint16) []uint16 { return []uint16{w(op, 1, 0), imm} }
	S := func(op, n uint16) []uint16 { return []uint16{w(op, 1, n)} }
	U := func(op uint16) []uint16 { return []uint16{w(op, 1, 0)} }
	rows := []row{
		{"add", R(0x10), 2, 3, 5, false, false, false},
		{"add carry", R(0x10), 0xFFFF, 1, 0, true, false, true},
		{"sub", R(0x11), 5, 3, 2, false, false, false},
		{"sub borrow", R(0x11), 1, 2, 0xFFFF, false, true, true},
		{"mul", R(0x12), 7, 6, 42, false, false, false},
		{"mul overflow", R(0x12), 0x100, 0x100, 0, true, false, true},
		{"div", R(0x13), 7, 2, 3, false, false, false},
		{"div by zero", R(0x13), 7, 0, 0xFFFF, false, true, true},
		{"mod", R(0x14), 7, 4, 3, false, false, false},
		{"mod by zero", R(0x14), 7, 0, 7, false, false, true},
		{"and", R(0x15), 0xF0F0, 0xFF00, 0xF000, false, true, false},
		{"or", R(0x16), 0x00F0, 0x000F, 0x00FF, false, false, false},
		{"xor", R(0x17), 0xFFFF, 0xFFFF, 0, true, false, false},
		{"shl", S(0x18, 1), 0x8001, 0, 0x0002, false, false, true},
		{"shl 5", S(0x18, 5), 3, 0, 96, false, false, false},
		{"shl 0", S(0x18, 0), 0x8000, 0, 0x8000, false, true, false},
		{"shr", S(0x19, 1), 0x0003, 0, 1, false, false, true},
		{"shr logical", S(0x19, 15), 0x8000, 0, 1, false, false, false},
		{"cmp equal", R(0x1A), 4, 4, 4, true, false, false},
		{"cmp less", R(0x1A), 3, 5, 3, false, true, true},
		{"not", U(0x1B), 0x00FF, 0, 0xFF00, false, true, false},
		{"inc", U(0x1C), 1, 0, 2, false, false, false},
		{"inc wrap", U(0x1C), 0xFFFF, 0, 0, true, false, true},
		{"dec", U(0x1D), 0, 0, 0xFFFF, false, true, true},
		{"addi", I(0x20, 0x10), 1, 0, 0x11, false, false, false},
		{"subi", I(0x21, 1), 1, 0, 0, true, false, false},
		{"andi", I(0x25, 0x3FF), 0xFFFF, 0, 0x3FF, false, false, false},
		{"cmpi less", I(0x2A, 5), 3, 0, 3, false, true, true},
		{"cmpi greater", I(0x2A, 5), 9, 0, 9, false, false, false},
	}
	for _, r := range rows {
		for _, startFlag := range []bool{false, true} {
			c := boot(r.prog...)
			c.R[1], c.R[2] = r.r1, r.r2
			c.Z, c.N, c.C = startFlag, startFlag, startFlag
			c.Step()
			if c.Halted {
				t.Fatalf("%s: halted: %s", r.name, c.Fault)
			}
			if c.R[1] != r.want || c.Z != r.z || c.N != r.n || c.C != r.c {
				t.Errorf("%s: r1=%04X Z=%v N=%v C=%v; want %04X Z=%v N=%v C=%v",
					r.name, c.R[1], c.Z, c.N, c.C, r.want, r.z, r.n, r.c)
			}
			if c.R[2] != r.r2 {
				t.Errorf("%s: source register changed", r.name)
			}
		}
	}
}
