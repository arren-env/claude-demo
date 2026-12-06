// Package isa is the single source of truth for the GIFT-16 instruction set
// and memory map (docs/ISA.md). Both the CPU and the assembler import it.
package isa

import "strings"

// Shape describes an instruction's operand form.
type Shape uint8

const (
	None  Shape = iota // nop
	Rd                 // inc rd
	RdRs               // add rd, rs
	RdImm              // ldi rd, imm
	RdAbs              // ld rd, [imm]
	RdIdx              // ld rd, [rs+imm]
	AbsRs              // st [imm], rs
	IdxRs              // st [rd+imm], rs
	RdN                // shl rd, n
	Imm                // jmp imm
	Rs                 // push rs
)

// HasImm reports whether the shape carries a second (immediate) word.
func (s Shape) HasImm() bool {
	switch s {
	case RdImm, RdAbs, RdIdx, AbsRs, IdxRs, Imm:
		return true
	}
	return false
}

// Op is one row of the opcode table.
type Op struct {
	Code  uint8
	Name  string
	Shape Shape
	Size  int
}

// Memory map (§4.4).
const (
	KEY, RAND, FRAME, VRAM uint16 = 0xBF0, 0xBF1, 0xBF2, 0xC00
	MemSize                       = 4096
	SPInit                 uint16 = 0xBF0
)

func op(code uint8, name string, s Shape) Op {
	size := 1
	if s.HasImm() {
		size = 2
	}
	return Op{code, name, s, size}
}

// Ops is the opcode table (§4.3).
var Ops = []Op{
	op(0x00, "nop", None), op(0x01, "halt", None),
	op(0x02, "mov", RdRs), op(0x03, "ldi", RdImm),
	op(0x04, "ld", RdAbs), op(0x05, "ld", RdIdx),
	op(0x06, "st", AbsRs), op(0x07, "st", IdxRs),
	op(0x10, "add", RdRs), op(0x11, "sub", RdRs), op(0x12, "mul", RdRs),
	op(0x13, "div", RdRs), op(0x14, "mod", RdRs), op(0x15, "and", RdRs),
	op(0x16, "or", RdRs), op(0x17, "xor", RdRs),
	op(0x18, "shl", RdN), op(0x19, "shr", RdN), op(0x1A, "cmp", RdRs),
	op(0x1B, "not", Rd), op(0x1C, "inc", Rd), op(0x1D, "dec", Rd),
	op(0x20, "addi", RdImm), op(0x21, "subi", RdImm),
	op(0x25, "andi", RdImm), op(0x2A, "cmpi", RdImm),
	op(0x30, "jmp", Imm), op(0x31, "jz", Imm), op(0x32, "jnz", Imm),
	op(0x33, "jc", Imm), op(0x34, "jnc", Imm), op(0x35, "jn", Imm),
	op(0x36, "jnn", Imm), op(0x38, "call", Imm), op(0x39, "ret", None),
	op(0x3A, "push", Rs), op(0x3B, "pop", Rd),
}

var (
	byCode [256]*Op
	byName = map[string][]Op{}
)

func init() {
	for i := range Ops {
		byCode[Ops[i].Code] = &Ops[i]
		byName[Ops[i].Name] = append(byName[Ops[i].Name], Ops[i])
	}
}

// ByCode returns the op for an opcode byte.
func ByCode(code uint8) (Op, bool) {
	if p := byCode[code]; p != nil {
		return *p, true
	}
	return Op{}, false
}

// ByName returns every op with that mnemonic (case-insensitive); ld/st have two.
func ByName(name string) []Op { return byName[strings.ToLower(name)] }
