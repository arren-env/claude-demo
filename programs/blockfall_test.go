package programs

import (
	"testing"

	"gift16/asm"
	"gift16/cpu"
	"gift16/isa"
)

const (
	blockfallWidth  = 12
	blockfallHeight = 20
	blockfallOrigin = isa.VRAM + 6*32 + 10
)

func blockfallMachine(t *testing.T) *cpu.CPU {
	t.Helper()
	// The initial assembler stub returns an empty Program for every input.
	probe := asm.Assemble("halt")
	if probe.Words == nil && probe.Labels == nil && probe.AddrToLine == nil && probe.Errors == nil {
		t.Skip("team assembler is still a stub")
	}
	for _, bundled := range All {
		if bundled.Name == "blockfall.asm" {
			return bootBlockfall(t, bundled.Src)
		}
	}
	t.Fatal("Blockfall is missing from the bundled programs")
	return nil
}

func bootBlockfall(t *testing.T, src string) *cpu.CPU {
	t.Helper()
	program := asm.Assemble(src)
	if len(program.Errors) != 0 || len(program.Words) == 0 {
		t.Fatalf("assemble Blockfall: %d words, errors %v", len(program.Words), program.Errors)
	}
	m := cpu.New()
	m.Load(program.Words, 0)
	blockfallFrame(t, m, 0)
	return m
}

func blockfallFrame(t *testing.T, m *cpu.CPU, key uint16) {
	t.Helper()
	m.SetKey(key)
	m.Tick()
	m.Run(8000)
	// Between frames the game is parked inside next_frame, one call deep.
	if m.Halted || m.SP != isa.SPInit-1 {
		t.Fatalf("Blockfall halted=%v fault=%q PC=%03X SP=%03X", m.Halted, m.Fault, m.PC, m.SP)
	}
}

func blockfallTiles(m *cpu.CPU) map[int]uint16 {
	tiles := make(map[int]uint16)
	for y := 0; y < blockfallHeight; y++ {
		for x := 0; x < blockfallWidth; x++ {
			offset := y*32 + x
			if color := m.Mem[int(blockfallOrigin)+offset]; color != 0 {
				tiles[offset] = color
			}
		}
	}
	return tiles
}

func TestBlockfallMovesAndRotates(t *testing.T) {
	m := blockfallMachine(t)
	initial := blockfallTiles(m)
	if len(initial) != 3 || m.Mem[blockfallOrigin-1] == 0 {
		t.Fatalf("wanted one three-cell piece and a visible border, got %v", initial)
	}
	blockfallFrame(t, m, 2)
	moved := blockfallTiles(m)
	if len(moved) != 3 {
		t.Fatalf("right left extra or missing tiles: %v", moved)
	}
	for pos, color := range initial {
		if moved[pos+1] != color {
			t.Fatalf("tile %d failed to move right: %v", pos, moved)
		}
	}
	blockfallFrame(t, m, 1)
	turned := blockfallTiles(m)
	changed := false
	for pos := range moved {
		changed = changed || turned[pos] == 0
	}
	if len(turned) != 3 || !changed {
		t.Fatalf("up did not rotate the piece: before %v, after %v", moved, turned)
	}
}

func TestBlockfallHardDropClearsConsecutiveRows(t *testing.T) {
	m := blockfallMachine(t)
	for y := blockfallHeight - 2; y < blockfallHeight; y++ {
		for x := 0; x < blockfallWidth; x++ {
			m.Mem[int(blockfallOrigin)+y*32+x] = 7
		}
	}
	blockfallFrame(t, m, 5)
	if got := m.Mem[0x800]; got != 2 {
		t.Fatalf("clearing two rows scored %d, want 2", got)
	}
	if got := m.Mem[0x801]; got != 2 {
		t.Fatalf("best score is %d, want 2", got)
	}
	if got := len(blockfallTiles(m)); got != 6 {
		t.Fatalf("wanted six tiles after locking and spawning, got %d", got)
	}
}

func TestBlockfallGravityUsesFrames(t *testing.T) {
	m := blockfallMachine(t)
	initial := blockfallTiles(m)
	for i := 0; i < 23; i++ {
		blockfallFrame(t, m, 0)
	}
	beforeDrop := blockfallTiles(m)
	for pos, color := range initial {
		if beforeDrop[pos] != color {
			t.Fatalf("piece fell before frame 24: %v", beforeDrop)
		}
	}
	blockfallFrame(t, m, 0)
	dropped := blockfallTiles(m)
	if len(dropped) != 3 {
		t.Fatalf("gravity left extra or missing tiles: %v", dropped)
	}
	for pos, color := range initial {
		if dropped[pos+32] != color {
			t.Fatalf("tile %d did not fall one row: %v", pos, dropped)
		}
	}
}

func TestBlockfallTopOutAndRestart(t *testing.T) {
	m := blockfallMachine(t)
	for i := 0; i < 15; i++ {
		blockfallFrame(t, m, 4)
	}
	for y := 0; y < 3; y++ {
		for x := 5; x < 8; x++ {
			m.Mem[int(blockfallOrigin)+y*32+x] = 7
		}
	}
	m.Mem[0x800], m.Mem[0x801] = 4, 4
	blockfallFrame(t, m, 5)
	if got := m.Mem[blockfallOrigin-1]; got != 2 {
		t.Fatalf("blocked spawn did not turn the border red: %d", got)
	}
	blockfallFrame(t, m, 5)
	if got := len(blockfallTiles(m)); got != 3 || m.Mem[0x800] != 0 || m.Mem[0x801] != 4 || m.Mem[blockfallOrigin-1] == 2 {
		t.Fatalf("restart: tiles=%d score=%d best=%d border=%d", got, m.Mem[0x800], m.Mem[0x801], m.Mem[blockfallOrigin-1])
	}
}
