// Package cpu is the GIFT-16 emulator (docs/ISA.md).
package cpu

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

// Heat holds a 0–255 glow per cell per access kind; the CPU sets 255 on access.
type Heat struct{ Fetch, Read, Write [4096]uint8 }

// Decay fades every cell by `by`, saturating at 0. The UI calls it once per frame.
func (h *Heat) Decay(by uint8) {}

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
}

func New() *CPU                                   { return &CPU{} }
func (c *CPU) Reset()                             {}
func (c *CPU) Load(words []uint16, origin uint16) {}
func (c *CPU) Step() []Access                     { return nil }
func (c *CPU) Run(n int) int                      { return 0 }
func (c *CPU) SetKey(k uint16)                    {}
func (c *CPU) SetSeed(s uint16)                   {}
func (c *CPU) Tick()                              {}
func (c *CPU) State() *CPU                        { return c }
