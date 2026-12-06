// Package asm is the GIFT-16 assembler (docs/ISA.md §4.5). Owner: P2.
package asm

// Error is one assembly error; Line is 1-based.
type Error struct {
	Line int
	Msg  string
}

// Program is the result of assembling one source file.
type Program struct {
	Words      []uint16
	Labels     map[string]uint16
	AddrToLine map[uint16]int
	Errors     []Error
}

// Assemble turns source text into a memory image starting at 0x000.
func Assemble(src string) Program { return Program{} }
