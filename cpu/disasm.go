package cpu

import (
	"fmt"

	"gift16/isa"
)

// Disassemble renders the instruction at addr in canonical assembler syntax
// (lowercase mnemonic, rN registers, 0x%04X immediates) and returns its size
// in words. Unknown opcodes render as ".word 0xNNNN" with size 1.
func Disassemble(mem []uint16, addr uint16) (text string, size int) {
	at := func(a int) uint16 { return mem[a%len(mem)] }
	word := at(int(addr))
	op, ok := isa.ByCode(uint8(word >> 8))
	if !ok {
		return fmt.Sprintf(".word 0x%04X", word), 1
	}
	a, b := (word>>4)&7, word&7
	imm := at(int(addr) + 1)
	n := op.Name
	switch op.Shape {
	case isa.None:
		return n, 1
	case isa.Rd:
		return fmt.Sprintf("%s r%d", n, a), 1
	case isa.Rs:
		return fmt.Sprintf("%s r%d", n, b), 1
	case isa.RdRs:
		return fmt.Sprintf("%s r%d, r%d", n, a, b), 1
	case isa.RdN:
		return fmt.Sprintf("%s r%d, %d", n, a, word&0xF), 1
	case isa.RdImm:
		return fmt.Sprintf("%s r%d, 0x%04X", n, a, imm), 2
	case isa.RdAbs:
		return fmt.Sprintf("%s r%d, [0x%04X]", n, a, imm), 2
	case isa.RdIdx:
		return fmt.Sprintf("%s r%d, [r%d+0x%04X]", n, a, b, imm), 2
	case isa.AbsRs:
		return fmt.Sprintf("%s [0x%04X], r%d", n, imm, b), 2
	case isa.IdxRs:
		return fmt.Sprintf("%s [r%d+0x%04X], r%d", n, a, imm, b), 2
	default: // isa.Imm
		return fmt.Sprintf("%s 0x%04X", n, imm), 2
	}
}
