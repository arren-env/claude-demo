package programs

import (
	"testing"

	"gift16/asm"
	"gift16/cpu"
	"gift16/isa"
)

func loadProgram(t *testing.T, src string) *cpu.CPU {
	t.Helper()
	prog := asm.Assemble(src)
	if len(prog.Errors) != 0 {
		t.Fatalf("assemble errors: %v", prog.Errors)
	}
	c := cpu.New()
	c.Load(prog.Words, 0)
	return c
}

func stepFrames(c *cpu.CPU, frames int, instrPerFrame int) {
	for range frames {
		c.Tick()
		c.Run(instrPerFrame)
	}
}

// nextRand mirrors cpu's 16-bit xorshift formula (docs/ISA.md §4.4).
func nextRand(x uint16) uint16 {
	x ^= x << 7
	x ^= x >> 9
	x ^= x << 8
	return x
}

// seedForCell finds a non-zero seed whose first RAND & 0x3FF equals target.
func seedForCell(t *testing.T, target uint16) uint16 {
	t.Helper()
	for s := uint16(1); s != 0; s++ {
		if nextRand(s)&0x3FF == target {
			return s
		}
	}
	t.Fatalf("no seed found for cell %d", target)
	return 0
}

func TestAllProgramsAssemble(t *testing.T) {
	if len(All) < 2 {
		t.Fatalf("expected at least 2 bundled programs, got %d", len(All))
	}
	for _, item := range All {
		p := asm.Assemble(item.Src)
		if len(p.Errors) != 0 {
			t.Errorf("%s failed to assemble: %v", item.Name, p.Errors)
		}
		if len(p.Words) == 0 {
			t.Errorf("%s assembled to 0 words", item.Name)
		}
	}
}

func TestDemoGolden(t *testing.T) {
	c := loadProgram(t, Demo)
	for i := 0; i < 100; i++ {
		c.Tick()
		c.Run(1_000)
	}
	if c.Halted {
		t.Fatalf("demo halted unexpectedly: %s", c.Fault)
	}
	seen := map[uint16]bool{}
	for addr := isa.VRAM; addr < isa.MemSize; addr++ {
		seen[c.Mem[addr]&0x0F] = true
	}
	if len(seen) < 8 {
		t.Fatalf("expected >= 8 distinct colours in VRAM, got %d", len(seen))
	}
}

func snakeHeadPos(c *cpu.CPU) (x, y int) {
	headIdx := c.Mem[0x803] & 0xFF
	pos := int(c.Mem[0x900+headIdx])
	return pos & 31, pos >> 5
}

func TestSnakeMoves(t *testing.T) {
	c := loadProgram(t, Snake)
	c.Run(10_000) // finish init_game
	startX, startY := snakeHeadPos(c)

	// 2 seconds at 60 fps = 120 frames; moves every 6 frames -> +20 right.
	stepFrames(c, 120, 1_000)
	if c.Halted {
		t.Fatalf("snake halted: %s", c.Fault)
	}
	endX, endY := snakeHeadPos(c)
	if endY != startY {
		t.Fatalf("y changed from %d to %d with no key", startY, endY)
	}
	dx := endX - startX
	if dx < 18 || dx > 22 {
		t.Fatalf("moved right by %d, want ~20 (start=%d, end=%d)", dx, startX, endX)
	}
}

func TestSnakeTurns(t *testing.T) {
	c := loadProgram(t, Snake)
	c.Run(10_000) // init_game at (4, 18), facing right

	// Turn down (key 3) and advance 6 frames (1 move down).
	c.SetKey(3)
	stepFrames(c, 6, 1_000)
	_, y1 := snakeHeadPos(c)
	if y1 != 19 {
		t.Fatalf("after SetKey(3): y = %d, want 19", y1)
	}

	// Try 180-degree reversal up (key 1): must be ignored, keeps moving down.
	c.SetKey(1)
	stepFrames(c, 6, 1_000)
	_, y2 := snakeHeadPos(c)
	if y2 != 20 {
		t.Fatalf("after reversal SetKey(1): y = %d, want 20 (still moving down)", y2)
	}
}

func TestSnakeEats(t *testing.T) {
	prog := asm.Assemble(Snake)
	if len(prog.Errors) != 0 {
		t.Fatalf("assemble errors: %v", prog.Errors)
	}
	c := cpu.New()
	// Place first food at (6, 18) = 18*32 + 6 = 582, directly ahead of initial head (4, 18).
	c.SetSeed(seedForCell(t, 18*32+6))
	c.Load(prog.Words, 0)
	c.Run(10_000) // init_game spawns food at (6, 18)

	// Snapshot score digit area (x=9..11, y=0..4) before eating.
	var before [5][3]uint16
	for row := 0; row < 5; row++ {
		for col := 0; col < 3; col++ {
			before[row][col] = c.Mem[isa.VRAM+uint16(row*32+9+col)]
		}
	}
	initLen := c.Mem[0x802]

	// 12 frames = 2 moves right: (4,18) -> (5,18) -> (6,18) food!
	stepFrames(c, 12, 2_000)

	if c.Mem[0x800] != 1 {
		t.Fatalf("SCORE = %d, want 1", c.Mem[0x800])
	}
	if c.Mem[0x802] != initLen+1 {
		t.Fatalf("LEN = %d, want %d", c.Mem[0x802], initLen+1)
	}
	changed := false
	for row := 0; row < 5; row++ {
		for col := 0; col < 3; col++ {
			if c.Mem[isa.VRAM+uint16(row*32+9+col)] != before[row][col] {
				changed = true
			}
		}
	}
	if !changed {
		t.Fatal("score digit pixels at row 0..4 did not change after eating food")
	}
}

func TestSnakeGameOver(t *testing.T) {
	c := loadProgram(t, Snake)
	c.Run(10_000) // head at (4, 18), facing right toward wall at x=31

	// 27 moves * 6 frames = 162 frames hits x=31 wall.
	stepFrames(c, 170, 1_000)
	if c.Mem[0x80A] != 1 {
		t.Fatalf("GAME_OVER flag = %d, want 1", c.Mem[0x80A])
	}
	// Center of game-over banner (15, 17) should be white 'X' pixel (1).
	if got := c.Mem[isa.VRAM+17*32+15]; got != 1 {
		t.Fatalf("game-over banner center pixel = %d, want 1", got)
	}

	// Press Enter (key 5) to restart.
	c.SetKey(5)
	stepFrames(c, 2, 10_000)
	if c.Mem[0x80A] != 0 {
		t.Fatalf("GAME_OVER after Enter = %d, want 0", c.Mem[0x80A])
	}
	if c.Mem[0x800] != 0 || c.Mem[0x802] != 3 {
		t.Fatalf("after restart SCORE=%d LEN=%d, want 0 and 3", c.Mem[0x800], c.Mem[0x802])
	}
	x, y := snakeHeadPos(c)
	if x != 4 || y != 18 {
		t.Fatalf("after restart head = (%d,%d), want (4,18)", x, y)
	}
}
