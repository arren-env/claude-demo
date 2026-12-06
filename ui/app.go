// Package ui is the Bubble Tea terminal app. Owner: P3.
package ui

import "gift16/cpu"

// Machine is what the UI needs; *cpu.CPU and the mock both satisfy it.
type Machine interface {
	Reset()
	Load([]uint16, uint16)
	Step() []cpu.Access
	Run(int) int
	SetKey(uint16)
	Tick()
	State() *cpu.CPU
}

var _ Machine = (*cpu.CPU)(nil)
