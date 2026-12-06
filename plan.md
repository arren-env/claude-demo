# GIFT-16 — a tiny computer built from scratch, running in your terminal

Claude Code Build Day · GIFT City, Gandhinagar · 6 Dec 2026 · Track: ✨ **Delight**

## 1. The definition (what we are building)

We invent a **16-bit CPU and our own instruction set**, write an **assembler** for it, write **Snake in our own assembly language**, and run it on an **emulator** — all inside a **full-screen terminal app** that looks like a 1980s hacker's workstation:

- the game screen drawn with coloured half-block characters (`▀▄█`),
- CPU registers and flags updating live,
- a memory map where each cell **glows** when it is fetched, read or written, then fades,
- the assembly source with the **line running right now** highlighted,
- a built-in **editor**: change the program, reassemble, run again,
- **Pause / Step / Speed** controls, all by keyboard.

**Why the terminal:** the organisers allow it and the main judging point is a great visual experience. A terminal app that feels like old-school hacker software stands out more than another web page. The bar: someone watching should say "that's all *text*?"

Rules we follow:
- The **CPU, instruction set, assembler and game are 100% ours** — no emulator or assembler libraries.
- A terminal UI library is allowed for drawing (organisers gave us full authority on language/tools).
- Original name and design (we do not copy the TINY-16 demo, we only take the idea).

## 2. Language: **Go** (recommended)

| | Go + Bubble Tea / Lip Gloss | Rust + ratatui | Python + Textual |
|---|---|---|---|
| Terminal visuals | Excellent (Charm libraries are the prettiest TUI stack) | Excellent | Very good |
| Emulator speed | Fast (millions of instr/sec) | Fastest | Slow-ish, OK for a few kHz |
| Learn/use in one day | Easy, 3 people can read each other's code | Hard: borrow checker slows the team | Easiest |
| Build & share | One binary, `go run .`, cross-compiles for Mac/Win/Linux | One binary, slow compiles | Needs Python + pip install on the judge's machine |
| Parallel work | Packages = clean ownership | Crates = clean | Modules = OK |

**Pick Go.** It hits the sweet spot: beautiful TUI, fast enough to show real clock speeds, simple enough that three people in different countries can merge each other's code without fights, and judges can run it with one command. Rust is the runner-up if the whole team already knows it well.

Setup for everyone (Mac): `brew install go` (Go 1.23+). Windows: installer from go.dev. Then `go run ./cmd/gift16`.

Libraries (only for drawing/input): `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss`, `github.com/charmbracelet/bubbles` (textarea for the editor). Everything else is the Go standard library.

## 3. Screen layout (target, ~160×45 terminal, truecolor)

```
┌ GIFT-16 ─────────────── ▶ RUNNING  clock ▮▮▮▮▮▯▯ 2 kHz   instr 157,014   1.7k IPS   frame 4,272 ┐
│ snake.asm          │  DISPLAY 32×32 (VRAM 0xC00)            │ MEMORY 4096 words (64×64)          │
│ 228  add r3, font  │  ┌──────────────────────────┐ SCORE 061│ ▀▀▀▀▀▀▀▀ code   (violet)           │
│ 229  ldi r6, 5     │  │   ▄▄▄▄                   │ HIGH  061│ ▄▄▄▄     data   (teal)             │
│▶237  st [r5+VRAM],r0│  │   █  ▀▀▀▀█▄▄▄ ●          │ LEN    64│ ░░░░     ram / stack               │
│ 238  shl r4, 1     │  └──────────────────────────┘          │ ████     vram  (glows on write)    │
│ …                  │ NOW 0x146 st [r5+0xC00], r0           │ fetch ● read ● write ●            │
│                    │ R0 0000 R1 0057 R2 0007 R3 0186       │ DISASSEMBLY around PC              │
│ ✓ 409 words 0 err  │ R4 0010 R5 0059 R6 0004 R7 0001       │ ▶0x146 1305 0C00 st [r5+..],r0     │
│                    │ PC 0146  SP 0BE0  FLAGS ●Z ○N ○C       │                                    │
└ space run/pause · s step · +/- speed · r reset · e edit · F5 assemble · ←↑↓→ play · q quit ──────┘
```
Plus: boot animation (fake POST / memory test), CRT-style phosphor colours, a scrolling "bus log" if there is room.

## 4. Shared contract — `docs/ISA.md` (write together first, then FROZEN)

- **Word** 16 bits. **Memory** 4096 words (12-bit address).
- **Registers** R0–R7, PC, SP, FLAGS (Z zero, N negative, C carry).
- **Encoding** word 0 = `opcode(8) | rd(4) | rs(4)`; optional word 1 = immediate / address. Instructions are 1 or 2 words.
- **Instructions** (~30): `nop halt mov ldi ld st add sub mul div mod and or xor not shl shr inc dec cmp addi cmpi jmp jz jnz jc jn call ret push pop`, `ld/st [reg+imm]` addressing.
- **Memory map**: `0x000–0x7FF` code+data · `0x800–0xAFF` RAM · stack grows down from `0xBEF` · I/O `0xBF0` KEY, `0xBF1` RAND, `0xBF2` FRAME (vsync) · `0xC00–0xFFF` VRAM 32×32, one word per pixel, 16-colour palette.
- **Assembler syntax**: `label:`, `; comment`, `.equ NAME v`, `.word`, `.org`, decimal / `0x` hex / `'c'` literals.

### Go interfaces (so everyone can code against them from minute one)
```go
// package cpu  (P1)
type Access struct{ Addr uint16; Kind AccessKind } // Fetch, Read, Write
type CPU struct {
    Mem   [4096]uint16
    R     [8]uint16
    PC, SP uint16
    Z, N, C, Halted bool
    Cycles uint64
}
func New() *CPU
func (c *CPU) Load(words []uint16, origin uint16)
func (c *CPU) Reset()
func (c *CPU) Step() []Access        // one instruction; returns memory touched
func (c *CPU) Run(n int) []Access    // n steps, accesses merged for the heatmap
func (c *CPU) SetKey(k uint16)
func Disassemble(mem []uint16, addr uint16) (text string, size int)

// package asm  (P2)
type Error struct{ Line int; Msg string }
type Program struct {
    Words      []uint16
    Origin     uint16
    Labels     map[string]uint16
    AddrToLine map[uint16]int
    Errors     []Error
}
func Assemble(src string) Program
```

## 5. Repo layout & ownership (each person owns their own files → no merge conflicts)

```
go.mod                       P1
plan.md, README.md           P1
docs/ISA.md                  P1 writes, all approve, then frozen
cpu/cpu.go, cpu/disasm.go    P1
cpu/cpu_test.go              P1
asm/asm.go, asm/asm_test.go  P2
programs/demo.asm            P2   (embedded with go:embed)
programs/snake.asm           P2
programs/embed.go            P2
ui/*.go                      P3   (model, display, registers, memory, editor, theme)
ui/mock.go                   P3   fake CPU until P1 merges
cmd/gift16/main.go           P3   wires everything
```

## 6. Who does what (3 people, separate branches, PRs into `main`)

### P1 — ISA + CPU emulator (branch `feat/cpu`)
1. Create skeleton (`go.mod`, folders, empty files) + `docs/ISA.md` with the full opcode table. Push to `main` in the first ~45 min.
2. `cpu/`: fetch / decode / execute, flags, stack, memory-mapped I/O (KEY, RAND, FRAME), access tracking, disassembler.
3. Tests: one per instruction, flags, push/pop/call/ret.
4. After merge: integration bugs, speed (target ≥ 1M instr/sec), and the README + recording.

### P2 — Assembler + the game in assembly (branch `feat/asm`)
1. `asm/`: two-pass assembler (labels, then encode), `.equ/.word/.org`, friendly errors with line numbers, address→line map.
2. Tests: every instruction encodes to the ISA table numbers.
3. `programs/demo.asm` early (draws colours, counts) so P3 can show something real at the checkpoint.
4. `programs/snake.asm`: ring buffer for the body, RAND for food, KEY for direction, score digits from a tiny font, game over + restart.
5. Stretch: `pong.asm`, or a "matrix rain" boot screen written in our assembly.

### P3 — Terminal UI (branch `feat/ui`)
1. Bubble Tea app with the layout above, Lip Gloss theme (dark, phosphor green/amber/cyan), resizes cleanly, warns if terminal too small.
2. Build everything against `ui/mock.go` until the real CPU lands.
3. Display: 32×32 VRAM → 32×16 rows using `▀` with fg = top pixel, bg = bottom pixel (truecolor).
4. Memory heatmap 64×64 → 64×32 half-blocks, colour by region, glow decay per access (fetch/read/write colours).
5. Registers / flags / stack / NOW+LAST instruction / disassembly around PC.
6. Source pane with current line highlight (follow PC) and editor mode (`e`), `F5` assemble, errors shown on their line.
7. Controls: run/pause, step, speed (1 Hz → max), reset, program picker, arrow/WASD → `SetKey`. Tick at 30–60 fps, `Run(n)` per frame with n from speed.
8. Boot animation + status bar.

## 7. Timeline (adjust to event hours; freeze is announced ≥10 min before)

| Time | P1 | P2 | P3 |
|---|---|---|---|
| 0:00–0:45 | Skeleton + ISA.md, push | Review ISA, start asm | Review ISA, layout + mock |
| 0:45–2:30 | CPU + tests | Assembler + tests, demo.asm | Display, memory, registers, controls |
| **2:30 ✅** | merge | merge | swap mock for real CPU → demo.asm runs on screen |
| 2:30–4:30 | bugs + speed | snake.asm | editor, errors, follow-PC, boot screen |
| **4:30 ✅** | Snake playable end-to-end | | |
| last hour | README, GIF (vhs / asciinema), release binaries | Pong / polish game | visual polish |
| before freeze | One person submits the issue form, teammates under "Anything else" | | |

## 8. Working across countries
- `main` must always build: `go build ./... && go test ./...` before every PR.
- Small PRs, merge often; post in team chat at each ✅ checkpoint (merged / blocked).
- Each person runs their own Claude Code session in their clone, with `docs/ISA.md` + their section of this file as the brief.
- Don't change `docs/ISA.md` alone — agree in chat first.
- Never commit API keys or `.env` files.

## 9. Done means
- `go test ./...` passes.
- `go run ./cmd/gift16` → boot screen → demo runs; pixels, registers, memory glow and current line all move.
- Snake: arrows steer, food appears, score counts, game over + restart.
- Pause, Step, speed slider work; editing snake.asm (e.g. snake colour) + F5 shows the change; a typo shows the error on the right line.
- Works on macOS Terminal / iTerm2 / Windows Terminal at 160×45.
- Repo README has a GIF + one-line install; release binaries for Mac / Linux / Windows attached.
