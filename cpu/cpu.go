// Package cpu is the GIFT-16 emulator (docs/ISA.md).
package cpu

import (
	"fmt"

	"gift16/isa"
)

// AccessKind says how a memory cell was touched.
type AccessKind uint8

const (
	Fetch AccessKind = iota
	Read
	Write
)

// Access is one memory touch, used by single-step mode and tests.
type Access struct {
	Addr uint16
	Kind AccessKind
}

// PixelWrite records the instruction that most recently stored a VRAM word.
type PixelWrite struct {
	PC    uint16
	Words [2]uint16
	valid bool
}

// Heat holds a 0–255 glow per cell per access kind; the CPU sets 255 on access.
type Heat struct{ Fetch, Read, Write [4096]uint8 }

// Decay fades every cell by `by`, saturating at 0. The UI calls it once per frame.
func (h *Heat) Decay(by uint8) {
	for _, arr := range []*[4096]uint8{&h.Fetch, &h.Read, &h.Write} {
		for i, v := range arr {
			if v > by {
				arr[i] = v - by
			} else {
				arr[i] = 0
			}
		}
	}
}

// CPU is the whole machine state.
type CPU struct {
	Mem     [4096]uint16
	R       [8]uint16
	PC, SP  uint16
	Z, N, C bool
	Halted  bool
	Fault   string
	Cycles  uint64
	Frame   uint16
	Heat    Heat

	key     uint16
	rng     uint16
	tracing bool
	trace   []Access
	pixels  [isa.MemSize - isa.VRAM]PixelWrite
}

const addrMask = isa.MemSize - 1

// New returns a reset CPU.
func New() *CPU {
	c := &CPU{}
	c.Reset()
	return c
}

// Reset clears memory, registers, flags, counters and heat. Call Load afterwards.
func (c *CPU) Reset() {
	*c = CPU{trace: c.trace[:0]}
	c.SP = isa.SPInit
	c.rng = 0xACE1
}

// Load copies words into memory starting at origin (wrapping).
func (c *CPU) Load(words []uint16, origin uint16) {
	for i, v := range words {
		addr := (int(origin) + i) & addrMask
		c.Mem[addr] = v
		if addr >= int(isa.VRAM) {
			c.pixels[addr-int(isa.VRAM)] = PixelWrite{}
		}
	}
}

// LastPixelWrite returns the writer of a memory-mapped pixel, if any.
func (c *CPU) LastPixelWrite(addr uint16) (PixelWrite, bool) {
	if addr < isa.VRAM || addr >= isa.MemSize {
		return PixelWrite{}, false
	}
	write := c.pixels[addr-isa.VRAM]
	return write, write.valid
}

// State returns the CPU itself so the UI can read it without copying.
func (c *CPU) State() *CPU { return c }

func (c *CPU) touch(a uint16, k AccessKind) {
	switch k {
	case Fetch:
		c.Heat.Fetch[a] = 255
	case Read:
		c.Heat.Read[a] = 255
	case Write:
		c.Heat.Write[a] = 255
	}
	if c.tracing {
		c.trace = append(c.trace, Access{a, k})
	}
}

func (c *CPU) fetch() uint16 {
	a := c.PC & addrMask
	c.PC = (a + 1) & addrMask
	c.touch(a, Fetch)
	return c.Mem[a]
}

func (c *CPU) read(a uint16) uint16 {
	a &= addrMask
	c.touch(a, Read)
	switch {
	case a == isa.KEY:
		k := c.key
		c.key = 0
		return k
	case a == isa.RAND:
		c.rng ^= c.rng << 7
		c.rng ^= c.rng >> 9
		c.rng ^= c.rng << 8
		return c.rng
	case a == isa.FRAME:
		return c.Frame
	case a > isa.FRAME && a <= 0xBFF:
		return 0
	}
	return c.Mem[a]
}

func (c *CPU) write(a, v, pc uint16) {
	a &= addrMask
	c.touch(a, Write)
	if a >= isa.KEY && a <= 0xBFF {
		return // I/O page: writes ignored
	}
	if a >= isa.VRAM {
		pc &= addrMask
		c.pixels[a-isa.VRAM] = PixelWrite{
			PC: pc, Words: [2]uint16{c.Mem[pc], c.Mem[(pc+1)&addrMask]}, valid: true,
		}
	}
	c.Mem[a] = v
}

// Step executes one instruction and returns the memory it touched.
func (c *CPU) Step() []Access {
	c.tracing, c.trace = true, c.trace[:0]
	c.exec()
	c.tracing = false
	return append([]Access(nil), c.trace...)
}

// Run executes up to n instructions, stopping when halted. It returns the
// number executed and does not allocate.
func (c *CPU) Run(n int) int {
	i := 0
	for ; i < n && !c.Halted; i++ {
		c.exec()
	}
	return i
}

func (c *CPU) exec() {
	if c.Halted {
		return
	}
	pc := c.PC
	w := c.fetch()
	code := uint8(w >> 8)
	a, b := (w>>4)&7, w&7
	op, ok := isa.ByCode(code)
	if !ok {
		c.fault(code, pc)
		return
	}
	var imm uint16
	if op.Size == 2 {
		imm = c.fetch()
	}
	c.Cycles++
	switch code {
	case 0x00: // nop
	case 0x01:
		c.Halted = true
	case 0x02:
		c.R[a] = c.R[b]
	case 0x03:
		c.R[a] = imm
	case 0x04:
		c.R[a] = c.read(imm)
	case 0x05:
		c.R[a] = c.read(c.R[b] + imm)
	case 0x06:
		c.write(imm, c.R[b], pc)
	case 0x07:
		c.write(c.R[a]+imm, c.R[b], pc)
	case 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x1A:
		c.aluStore(a, code, c.R[b])
	case 0x18, 0x19: // shift count is the raw 4-bit b field
		c.aluStore(a, code, w&0xF)
	case 0x1B, 0x1C, 0x1D:
		c.aluStore(a, code, 0)
	case 0x20, 0x21, 0x25, 0x2A:
		c.aluStore(a, code, imm)
	case 0x30:
		c.PC = imm & addrMask
	case 0x31, 0x32, 0x33, 0x34, 0x35, 0x36:
		if c.cond(code) {
			c.PC = imm & addrMask
		}
	case 0x38: // call
		c.push(c.PC, pc)
		c.PC = imm & addrMask
	case 0x39: // ret
		c.PC = c.pop() & addrMask
	case 0x3A:
		c.push(c.R[b], pc)
	case 0x3B:
		c.R[a] = c.pop()
	default:
		c.fault(code, pc)
	}
}

func (c *CPU) cond(code uint8) bool {
	switch code {
	case 0x31:
		return c.Z
	case 0x32:
		return !c.Z
	case 0x33:
		return c.C
	case 0x34:
		return !c.C
	case 0x35:
		return c.N
	default: // 0x36 jnn
		return !c.N
	}
}

func (c *CPU) push(v, pc uint16) {
	c.SP = (c.SP - 1) & addrMask
	c.write(c.SP, v, pc)
}

func (c *CPU) pop() uint16 {
	v := c.read(c.SP)
	c.SP = (c.SP + 1) & addrMask
	return v
}

// aluStore runs the ALU on R[a] and writes the result back unless it is a compare.
func (c *CPU) aluStore(a uint16, code uint8, y uint16) {
	if res, store := c.alu(code, c.R[a], y); store {
		c.R[a] = res
	}
}

func (c *CPU) fault(code uint8, pc uint16) {
	c.Halted = true
	c.Fault = fmt.Sprintf("illegal opcode 0x%02X at 0x%03X", code, pc)
}

// SetKey latches the last key pressed (0 none, 1 up, 2 right, 3 down, 4 left, 5 enter).
func (c *CPU) SetKey(k uint16) { c.key = k }

// SetSeed seeds RAND; 0 is replaced by the reset seed because xorshift would stick at 0.
func (c *CPU) SetSeed(s uint16) {
	if s == 0 {
		s = 0xACE1
	}
	c.rng = s
}

// Tick advances the FRAME counter; the UI calls it once per frame.
func (c *CPU) Tick() { c.Frame++ }
