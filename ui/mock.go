package ui

import (
	"gift16/cpu"
	"gift16/isa"
)

// mockCPU pretends to be a running GIFT-16 so the UI can be built and
// demoed before the assembler and programs exist. It draws a snake-like
// worm in VRAM, ticks registers and lights up memory heat in every region.
type mockCPU struct {
	st   cpu.CPU
	step uint32
	acc  [3]cpu.Access
}

// NewMockMachine returns a fake machine for UI development and tests.
func NewMockMachine() Machine { return newMockCPU() }

func newMockCPU() *mockCPU {
	m := &mockCPU{}
	m.Reset()
	return m
}

func (m *mockCPU) Reset() {
	m.st = cpu.CPU{SP: isa.SPInit}
	m.step = 0
}

func (m *mockCPU) Load(words []uint16, origin uint16) {
	for i, w := range words {
		m.st.Mem[(int(origin)+i)&(isa.MemSize-1)] = w
	}
	m.st.PC = origin
}

func (m *mockCPU) State() *cpu.CPU { return &m.st }
func (m *mockCPU) SetKey(uint16)   {}
func (m *mockCPU) Tick()           { m.st.Frame++ }

func (m *mockCPU) Step() []cpu.Access {
	m.one()
	return m.acc[:]
}

func (m *mockCPU) Run(n int) int {
	for i := 0; i < n; i++ {
		m.one()
	}
	return n
}

// one fakes a single instruction: fetch from a code loop, read RAM,
// and every 40 steps move the worm one pixel along a spiral path.
func (m *mockCPU) one() {
	s := &m.st
	m.step++
	s.Cycles++

	s.PC = uint16(0x040 + m.step%0x60)
	ram := uint16(0x900 + m.step%0x80)
	s.R[0]++
	s.R[1] = uint16(m.step >> 4)
	s.R[2] = ram
	s.Z = s.R[0]&0xFF == 0
	s.N = s.R[0]&0x8000 != 0
	s.C = m.step%7 == 0

	s.Heat.Fetch[s.PC] = 255
	s.Heat.Read[ram] = 255
	m.acc[0] = cpu.Access{Addr: s.PC, Kind: cpu.Fetch}
	m.acc[1] = cpu.Access{Addr: ram, Kind: cpu.Read}

	if m.step%40 == 0 {
		t := m.step / 40
		head := wormPos(t)
		tail := wormPos(t - 12)
		s.Mem[isa.VRAM+tail] = 0
		s.Mem[isa.VRAM+head] = 5 // green
		if t%30 == 0 {
			s.Mem[isa.VRAM+wormPos(t+25)] = 12 // pink "food" ahead of the worm
			s.Mem[0x800]++                     // SCORE
		}
		s.Mem[0x802] = 12 // LEN
		s.Heat.Write[isa.VRAM+head] = 255
		m.acc[2] = cpu.Access{Addr: isa.VRAM + head, Kind: cpu.Write}
	} else {
		m.acc[2] = cpu.Access{Addr: ram, Kind: cpu.Read}
	}
}

// wormPos walks a rectangle around the 32×32 screen, 4 pixels in from the edge.
func wormPos(t uint32) uint16 {
	const lo, side = 4, 24
	p := int(t % (4 * side))
	x, y := lo, lo
	switch {
	case p < side:
		x += p
	case p < 2*side:
		x, y = lo+side, lo+p-side
	case p < 3*side:
		x, y = lo+side-(p-2*side), lo+side
	default:
		y = lo + side - (p - 3*side)
	}
	return uint16(y*32 + x)
}
