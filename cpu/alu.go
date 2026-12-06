package cpu

// alu computes rd op y for opcodes 0x10–0x2A, sets Z/N/C per docs/ISA.md §4.3,
// and reports whether the result is written back (false for cmp/cmpi).
func (c *CPU) alu(code uint8, x, y uint16) (res uint16, store bool) {
	carry := false
	switch code {
	case 0x10, 0x20: // add, addi
		s := uint32(x) + uint32(y)
		res, carry = uint16(s), s > 0xFFFF
	case 0x11, 0x21, 0x1A, 0x2A: // sub, subi, cmp, cmpi
		res, carry = x-y, x < y
	case 0x12: // mul
		p := uint32(x) * uint32(y)
		res, carry = uint16(p), p>>16 != 0
	case 0x13: // div
		if y == 0 {
			res, carry = 0xFFFF, true
		} else {
			res = x / y
		}
	case 0x14: // mod
		if y == 0 {
			res, carry = x, true
		} else {
			res = x % y
		}
	case 0x15, 0x25: // and, andi
		res = x & y
	case 0x16:
		res = x | y
	case 0x17:
		res = x ^ y
	case 0x18: // shl rd, n
		res = x << y
		carry = y > 0 && x>>(16-y)&1 == 1
	case 0x19: // shr rd, n
		res = x >> y
		carry = y > 0 && x>>(y-1)&1 == 1
	case 0x1B: // not
		res = ^x
	case 0x1C: // inc
		res, carry = x+1, x == 0xFFFF
	case 0x1D: // dec
		res, carry = x-1, x == 0
	}
	c.Z, c.N, c.C = res == 0, res&0x8000 != 0, carry
	return res, code != 0x1A && code != 0x2A
}
