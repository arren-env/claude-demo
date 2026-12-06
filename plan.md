# GIFT-16 Implementation Plan — a tiny computer built from scratch, running in your terminal

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Each person gives their Claude Code session **§4 (ISA), §5 (interfaces), §6 (constraints) and only their own task section** as the brief.

**Goal:** A full-screen terminal app where our own 16-bit CPU runs Snake — written in our own assembly language, assembled by our own assembler — while registers, glowing memory and the live source line update on screen.

**Architecture:** Four Go packages with one owner each: `isa` (the single opcode table + memory map, shared truth), `cpu` (emulator, imports `isa`), `asm` (assembler, imports `isa`), `ui` (Bubble Tea app, depends on a `Machine` interface so it builds against a mock until the CPU lands). The CPU runs inside Bubble Tea's `Update` on a 60 Hz tick — no goroutines.

**Tech Stack:** Go 1.23+, `charmbracelet/bubbletea`, `lipgloss`, `bubbles` (textarea only). Standard library for everything else.

**Spec:** this file. `docs/ISA.md` is generated from §4 and frozen at 0:45.

Claude Code Build Day · GIFT City, Gandhinagar · 6 Dec 2026 · Track: ✨ **Delight**

---

## 1. What we are building

We invent a **16-bit CPU and instruction set**, write an **assembler**, write **Snake in our own assembly**, and run it on our **emulator** inside a terminal app that looks like a 1980s hacker workstation:

- game screen drawn with coloured half-blocks (`▀▄█`),
- registers and flags updating live,
- a memory map where every cell **glows** on fetch / read / write, then fades,
- the assembly source with the **line running right now** highlighted,
- a built-in **editor**: change the program, reassemble, run again,
- **Pause / Step / Speed** from the keyboard.

**Why the terminal:** judging rewards visual experience, and a text-only machine that feels alive stands out. The bar: a spectator says *"that's all text?"*

**Originality rules:** CPU, ISA, assembler and games are 100% ours — no emulator/assembler libraries. A TUI library is used for drawing only. Name, ISA, palette and design are original; we borrow only the general idea of a "visible toy computer".

## 2. Language: Go

| | Go + Bubble Tea | Rust + ratatui | Python + Textual |
|---|---|---|---|
| Terminal visuals | Excellent | Excellent | Very good |
| Emulator speed | ≥1M instr/s easily | Fastest | A few kHz |
| One-day team ramp-up | Easy | Borrow checker slows us | Easiest |
| Judge runs it | One binary / `go run` | One binary, slow builds | Needs Python + pip |

**Go.** Beautiful TUI, fast enough to show real clock speeds, readable across the team, one command to run.

Setup: macOS `brew install go` · Windows installer from go.dev · then `go run ./cmd/gift16`.

## 3. Screen layout

**Full layout** (≥ 160×45):

```
┌ GIFT-16 ──────────── ▶ RUNNING  clock ▮▮▮▮▮▯▯ 2 kHz   instr 157,014   1.7k IPS   frame 4,272 ┐
│ snake.asm           │ DISPLAY 32×32 @0xC00                 │ MEMORY 4096 words (64×64)        │
│ 228  add r3, r6     │ ┌──────────────────────────┐ SCORE 061│ ▀▀▀▀▀▀▀▀ code+data (violet)      │
│ 229  ldi r6, 5      │ │   ▄▄▄▄                   │ HIGH  061│ ▄▄▄▄     ram / stack (teal)      │
│▶237  st [r5+VRAM],r0│ │   █  ▀▀▀▀█▄▄▄ ●          │ LEN    64│ ░░░░     i/o (amber)             │
│ 238  shl r4, 1      │ └──────────────────────────┘          │ ████     vram                    │
│ …                   │ NOW 0x146 st [r5+0xC00], r0           │ fetch ● read ● write ●          │
│                     │ R0 0000 R1 0057 R2 0007 R3 0186       │ DISASSEMBLY around PC            │
│ ✓ 409 words 0 err   │ R4 0010 R5 0059 R6 0004 R7 0001       │ ▶0x146 0750 0C00 st [r5+..],r0   │
│                     │ PC 0146  SP 0BEC  FLAGS ●Z ○N ○C       │                                  │
└ space run/pause · s step · +/- speed · r reset · p program · e edit · ? help · q quit ─────────┘
```

**Compact layout** (≥ 100×36): source + display + registers; memory and disassembly panes hidden.
**Below 100×36:** a centred "Please resize to at least 100×36 (best 160×45) — now W×H" screen. Never panic.

Extras: boot animation (fake POST + memory test sweeping the heatmap), CRT phosphor palette, scrolling bus log if width ≥ 180.

## 4. ISA — the frozen contract (`isa/isa.go` + `docs/ISA.md`)

Decided here so nobody has to guess. Changing it requires agreement in team chat **and** updating `isa/isa.go`, `docs/ISA.md` and tests in one PR.

### 4.1 Machine
- **Word** 16 bits, unsigned unless stated. **Memory** 4096 words; every address is masked `& 0x0FFF` (PC, SP, effective addresses wrap — never panic).
- **Registers** R0–R7 (general), PC, SP. **Flags** Z (result == 0), N (bit 15 of result), C (see table).
- **Reset:** all memory, registers, flags, `Cycles`, heat = 0; `PC = 0x000`; `SP = 0xBF0`; RAND seed = `0xACE1`; `Halted = false`; `Fault = ""`. The UI calls `Load` again after `Reset`.

### 4.2 Encoding
Word 0 = `opcode(8) | a(4) | b(4)` → `op<<8 | a<<4 | b`. Optional word 1 = 16-bit immediate / address.
`a` and `b` hold register numbers 0–7 (assembler never emits 8–15; CPU masks with `& 7`), except in `shl`/`shr` where `b` is a shift count 0–15.

### 4.3 Opcode table

| Hex | Syntax | Size | a | b | Effect | Flags |
|---|---|---|---|---|---|---|
| 00 | `nop` | 1 | – | – | — | – |
| 01 | `halt` | 1 | – | – | Halted = true | – |
| 02 | `mov rd, rs` | 1 | rd | rs | rd = rs | – |
| 03 | `ldi rd, imm` | 2 | rd | – | rd = imm | – |
| 04 | `ld rd, [imm]` | 2 | rd | – | rd = M[imm] | – |
| 05 | `ld rd, [rs+imm]` | 2 | rd | rs | rd = M[rs+imm] | – |
| 06 | `st [imm], rs` | 2 | – | rs | M[imm] = rs | – |
| 07 | `st [rd+imm], rs` | 2 | rd (base) | rs | M[rd+imm] = rs | – |
| 10 | `add rd, rs` | 1 | rd | rs | rd += rs | Z N C=carry out |
| 11 | `sub rd, rs` | 1 | rd | rs | rd −= rs | Z N C=borrow (rd<rs) |
| 12 | `mul rd, rs` | 1 | rd | rs | rd = low16(rd×rs) | Z N C=high16≠0 |
| 13 | `div rd, rs` | 1 | rd | rs | rd = rd/rs; rs=0 → rd=0xFFFF | Z N C=(rs==0) |
| 14 | `mod rd, rs` | 1 | rd | rs | rd = rd%rs; rs=0 → rd unchanged | Z N C=(rs==0) |
| 15 | `and rd, rs` | 1 | rd | rs | rd &= rs | Z N C=0 |
| 16 | `or rd, rs` | 1 | rd | rs | rd \|= rs | Z N C=0 |
| 17 | `xor rd, rs` | 1 | rd | rs | rd ^= rs | Z N C=0 |
| 18 | `shl rd, n` | 1 | rd | n (0–15) | rd <<= n | Z N C=last bit out (n=0 → 0) |
| 19 | `shr rd, n` | 1 | rd | n (0–15) | rd >>= n (logical) | Z N C=last bit out (n=0 → 0) |
| 1A | `cmp rd, rs` | 1 | rd | rs | rd − rs, discard | Z N C=borrow |
| 1B | `not rd` | 1 | rd | – | rd = ^rd | Z N C=0 |
| 1C | `inc rd` | 1 | rd | – | rd += 1 | Z N C=carry |
| 1D | `dec rd` | 1 | rd | – | rd −= 1 | Z N C=borrow |
| 20 | `addi rd, imm` | 2 | rd | – | rd += imm | as `add` |
| 21 | `subi rd, imm` | 2 | rd | – | rd −= imm | as `sub` |
| 25 | `andi rd, imm` | 2 | rd | – | rd &= imm | as `and` |
| 2A | `cmpi rd, imm` | 2 | rd | – | rd − imm, discard | as `cmp` |
| 30 | `jmp imm` | 2 | – | – | PC = imm | – |
| 31 | `jz imm` | 2 | – | – | if Z | – |
| 32 | `jnz imm` | 2 | – | – | if !Z | – |
| 33 | `jc imm` | 2 | – | – | if C (unsigned <) | – |
| 34 | `jnc imm` | 2 | – | – | if !C (unsigned ≥) | – |
| 35 | `jn imm` | 2 | – | – | if N | – |
| 36 | `jnn imm` | 2 | – | – | if !N | – |
| 38 | `call imm` | 2 | – | – | push(PC of next instr); PC = imm | – |
| 39 | `ret` | 1 | – | – | PC = pop() | – |
| 3A | `push rs` | 1 | – | rs | SP −= 1; M[SP] = rs | – |
| 3B | `pop rd` | 1 | rd | – | rd = M[SP]; SP += 1 | – |

“–” in Flags = unchanged. Any opcode not in the table → `Halted = true`, `Fault = "illegal opcode 0xNN at 0xPPP"`.

### 4.4 Memory map & I/O

| Range | Use |
|---|---|
| `0x000–0x7FF` | code + data (programs load at 0x000, entry = 0x000) |
| `0x800–0xBEF` | RAM; stack grows down from `0xBEF` (SP starts at 0xBF0) |
| `0xBF0` KEY | read → last key pressed since previous read, then cleared to 0. 0 none · 1 up · 2 right · 3 down · 4 left · 5 enter |
| `0xBF1` RAND | read → next 16-bit xorshift: `x ^= x<<7; x ^= x>>9; x ^= x<<8` (never 0) |
| `0xBF2` FRAME | read → frame counter, +1 per UI frame (60 Hz) via `Tick()`. Programs pace themselves by waiting for it to change |
| `0xBF3–0xBFF` | reserved, reads 0 |
| `0xC00–0xFFF` VRAM | 32×32, pixel (x,y) at `0xC00 + y*32 + x`, low 4 bits = palette index |

Writes to `0xBF0–0xBFF` are ignored (still recorded as write accesses).

**Palette** (names fixed here; exact hex chosen by P3 in `ui/theme.go`): 0 black · 1 white · 2 red · 3 orange · 4 yellow · 5 green · 6 phosphor · 7 teal · 8 cyan · 9 blue · 10 violet · 11 magenta · 12 pink · 13 brown · 14 gray · 15 dark-gray.

### 4.5 Assembler syntax
- One statement per line: `[label:] [mnemonic operands] [; comment]`.
- Mnemonics, registers (`r0`–`r7`) and directives are case-insensitive; labels and `.equ` names are case-sensitive.
- Literals: decimal `42`, negative `-1` (→ 0xFFFF), hex `0x2A`, char `'c'`.
- Value expression: `term (('+'|'-') term)*`, term = literal | label | `.equ` name. Example `[r5+VRAM+32]`.
- Directives: `.org addr` (set location counter), `.equ NAME value` (must be defined before use), `.word v, v, …`.
- Predefined names: `KEY RAND FRAME VRAM` = `0xBF0 0xBF1 0xBF2 0xC00`.

## 5. Go interfaces (written in the first 45 minutes; everyone codes against these)

```go
// package isa (P1) — the only opcode table in the repo
type Shape uint8 // None, Rd, RdRs, RdImm, RdAbs, RdIdx, AbsRs, IdxRs, RdN, Imm, Rs
type Op struct { Code uint8; Name string; Shape Shape; Size int }
var Ops []Op
func ByCode(code uint8) (Op, bool)
func ByName(name string) []Op // ld/st return two shapes
const ( KEY, RAND, FRAME, VRAM uint16 = 0xBF0, 0xBF1, 0xBF2, 0xC00; MemSize = 4096; SPInit = 0xBF0 )

// package cpu (P1)
type AccessKind uint8 // Fetch, Read, Write
type Access struct { Addr uint16; Kind AccessKind }
type Heat struct { Fetch, Read, Write [4096]uint8 }       // CPU sets 255 on access
func (h *Heat) Decay(by uint8)                             // UI calls once per frame
type CPU struct {
    Mem [4096]uint16; R [8]uint16; PC, SP uint16
    Z, N, C, Halted bool; Fault string; Cycles uint64; Frame uint16
    Heat Heat
}
func New() *CPU                         // already Reset
func (c *CPU) Reset()
func (c *CPU) Load(words []uint16, origin uint16)
func (c *CPU) Step() []Access           // one instruction; for step mode / tests
func (c *CPU) Run(n int) int            // up to n instructions, stops on Halted; returns count. No allocation.
func (c *CPU) SetKey(k uint16)
func (c *CPU) SetSeed(s uint16)
func (c *CPU) Tick()                    // Frame++
func Disassemble(mem []uint16, addr uint16) (text string, size int)

// package asm (P2)
type Error struct { Line int; Msg string } // Line is 1-based
type Program struct {
    Words      []uint16          // image from 0x000 to highest written address, gaps = 0
    Labels     map[string]uint16
    AddrToLine map[uint16]int    // first word of each instruction → source line
    Errors     []Error           // empty = success
}
func Assemble(src string) Program

// package ui (P3) — what the UI needs; *cpu.CPU and mockCPU both satisfy it
type Machine interface {
    Reset(); Load([]uint16, uint16); Step() []cpu.Access; Run(int) int
    SetKey(uint16); Tick(); State() *cpu.CPU
}
```
`State()` is a one-line method P1 adds to `CPU` (`return c`) so the UI reads registers/memory/heat without copying.

## 6. Global constraints

- Go ≥ 1.23. `module gift16`. Only third-party deps: `bubbletea`, `lipgloss`, `bubbles`.
- `main` always passes `go build ./... && go vet ./... && go test ./...`. Run it before every PR.
- No emulator/assembler libraries. No goroutines touching CPU state.
- Emulator ≥ 1,000,000 instr/s on a laptop (`go test -bench Run ./cpu`).
- UI frame budget: `Run` gets at most **10 ms per frame**; at “MAX” speed, loop `Run(4096)` until the budget is spent.
- Speed steps: 1 · 2 · 5 · 10 · 30 · 100 · 300 · 1k · 3k · 10k · 30k · 100k · 300k · 1M Hz · MAX. Per frame, accumulate `hz/60` and run the integer part.
- Colour: truecolor where available; must stay readable in 256-colour mode (macOS Terminal.app). Lip Gloss downgrades automatically — test with `COLORTERM` unset.
- Keys — run mode: `space` run/pause · `s` step · `+`/`-` speed · `r` reset · `p` program picker · `e` edit · `?` help · `q`/`ctrl+c` quit · arrows/WASD → KEY 1–4 · `enter` → KEY 5. Edit mode: all keys type; `ctrl+s` or `F5` assemble+reset+run; `esc` leave without assembling.
- Programs are embedded with `go:embed`; the binary needs no files beside it.
- Never commit API keys or `.env` files.

## 7. Review focus (things no happy-path test catches)

1. **Bad edits:** empty source, or source with errors → UI shows errors on their lines and **keeps running the last good program**. (P3 Task 7 test.)
2. **Program runs off the rails:** illegal opcode, runaway stack, PC wrapping into I/O/VRAM → CPU halts or wraps, UI shows `■ FAULT …`, no panic. (P1 Task 5 test.)
3. **Tiny or changing terminal:** resize to 40×10 mid-run and back → resize screen, then full layout, no panic on negative widths. (P3 Task 1 test.)
4. **Key mashing:** several arrows in one frame → last one wins; reversing straight into the body is ignored by Snake. (P2 Task 4 test.)
5. **Speed extremes:** 1 Hz still animates the UI at 60 fps; MAX never freezes input (frame budget). (P3 Task 5 test.)

---

## 8. Repo layout & ownership

```
go.mod, README.md, plan.md            P1
docs/ISA.md                           P1 writes, all approve at 0:45, then frozen
isa/isa.go, isa/isa_test.go           P1
cpu/cpu.go     reset/load/step/run, I/O     P1
cpu/alu.go     arithmetic + flags            P1
cpu/disasm.go, cpu/*_test.go                 P1
asm/lexer.go, asm/asm.go, asm/asm_test.go    P2
programs/embed.go, demo.asm, snake.asm       P2
programs/programs_test.go  golden tests      P2
ui/app.go      model, Update, key handling   P3
ui/theme.go    palette, styles               P3
ui/display.go, ui/memory.go, ui/regs.go      P3
ui/source.go, ui/editor.go, ui/boot.go       P3
ui/mock.go     mockCPU until 2:30            P3
ui/*_test.go                                 P3
cmd/gift16/main.go                           P3
```

Branches `feat/cpu`, `feat/asm`, `feat/ui`; small PRs into `main`; each person works in their own worktree/clone.

---

## 9. P1 — ISA + CPU (branch `feat/cpu`)

### Task P1.1: Skeleton, `isa` package, ISA.md — push by 0:45

**Files:** Create `go.mod`, `isa/isa.go`, `isa/isa_test.go`, `docs/ISA.md`, stub files for every path in §8 (package clause + §5 signatures returning zero values) so all three branches compile from minute one.
**Produces:** everything in §5 `package isa`; compiling stubs of `cpu`, `asm`, `ui`, `cmd/gift16`.

- [ ] Write `TestOpsTable`: codes unique; every §4.3 row present with matching `Code`, `Name`, `Size`; `Size == 2` exactly for shapes with an immediate; `ByName("ld")` returns 2 ops.
- [ ] Run `go test ./isa` → FAIL.
- [ ] Fill `Ops` from §4.3, implement `ByCode`/`ByName` (map built in `init`).
- [ ] Run `go build ./... && go test ./isa` → PASS.
- [ ] Copy §4 into `docs/ISA.md`. Commit `feat: isa table, skeleton, ISA.md`, push to `main`, post in chat for approval.

### Task P1.2: Core loop — reset, load, fetch/decode, moves and memory ops

**Files:** `cpu/cpu.go`, `cpu/cpu_test.go`. **Consumes:** `isa.ByCode`, constants.

- [ ] Tests: `TestReset` (SP=0xBF0, PC=0, Mem zeroed); `TestLdiMov` (`ldi r1,0x1234; mov r2,r1` → R2=0x1234, PC=3); `TestLdSt` (`st [0x900],r1; ld r3,[0x900]`; and indexed with base r5=0x10, imm 0xC00 → writes 0xC10); `TestAddressWrap` (base 0xFFF + imm 2 → address 0x001); `TestStepAccesses` (`ld r0,[0x900]` returns Fetch 0x000, Fetch 0x001, Read 0x900).
- [ ] Run → FAIL. Implement `New/Reset/Load/Step` and ops 00–07; every memory touch goes through `c.read/c.write/c.fetch` which mask the address and set heat. Run → PASS. Commit.

### Task P1.3: ALU and flags

**Files:** `cpu/alu.go`, `cpu/alu_test.go`.

- [ ] Table-driven `TestALU` with one row per §4.3 op 10–2A, including: `add 0xFFFF+1` → 0, Z=1 C=1; `sub 1-2` → 0xFFFF, N=1 C=1; `mul 0x100×0x100` → 0, C=1; `div 7/0` → 0xFFFF C=1; `mod 7/0` → 7 C=1; `shl 0x8001,1` → 0x0002 C=1; `shr 0x0003,1` → 1 C=1; `shl x,0` → C=0; `cmpi r0,5` with r0=3 → r0 unchanged, C=1; `inc 0xFFFF` → 0 Z=1 C=1; `ldi`/`mov` leave flags untouched.
- [ ] Run → FAIL. Implement. Run → PASS. Commit.

### Task P1.4: Jumps, stack, call/ret

- [ ] Tests: each conditional jump taken and not taken; `push r1; pop r2` → R2=R1, SP back to 0xBF0, M[0xBEF]=R1; `call sub` at 0x010 pushes 0x012 and `ret` returns there; `TestStackWrap` (pop at SP=0xFFF → SP=0x000, no panic).
- [ ] Run → FAIL. Implement 30–3B. Run → PASS. Commit.

### Task P1.5: I/O, heat, Run, faults

- [ ] Tests: `TestKeyClearsOnRead` (SetKey(3); two reads → 3 then 0); `TestRandSequence` (seed 0xACE1 → first three values pinned from the formula, none zero); `TestFrame` (Tick×2 → read FRAME = 2); `TestHeat` (write sets Write[addr]=255; `Decay(100)` → 155; Decay saturates at 0); `TestIllegalOpcode` (word 0xFF00 → Halted, Fault contains "0xFF", `Run(10)` returns 0 afterwards); `TestRunStopsAtHalt`; `TestRunNoAlloc` via `testing.AllocsPerRun` == 0.
- [ ] Run → FAIL. Implement. Run → PASS. Commit.

### Task P1.6: Disassembler + speed

**Files:** `cpu/disasm.go`, `cpu/disasm_test.go`, `cpu/bench_test.go`.

- [ ] `TestDisassemble`: `{0x0750, 0x0C00}` → `"st [r5+0x0C00], r0"`, size 2; `{0x1841}` → `"shl r4, 1"`; unknown → `".word 0xFF00"`, size 1. Output format: lowercase mnemonic, registers `rN`, immediates `0x%04X`.
- [ ] `BenchmarkRun`: tight loop program; report instr/s; must be ≥ 1M.
- [ ] Implement, run, commit, PR `feat/cpu` → **merge by 2:30**.

### Task P1.7: After 2:30

- [ ] Add `TestRoundTrip` (in `programs/`): for every op, assemble one line → `Disassemble` → same canonical text.
- [ ] Pair with P2 on `snake.asm` debugging (use the UI's step mode).
- [ ] Last hour: README (what it is, one-line install, controls, ISA link, GIF via `vhs`), release binaries:
  `for p in darwin/arm64 darwin/amd64 linux/amd64 windows/amd64; do GOOS=${p%/*} GOARCH=${p#*/} go build -o dist/gift16-${p%/*}-${p#*/} ./cmd/gift16; done`

---

## 10. P2 — Assembler + programs (branch `feat/asm`)

### Task P2.1: Lexer, labels, directives, expressions

**Files:** `asm/lexer.go`, `asm/asm.go`, `asm/asm_test.go`. **Consumes:** `isa.ByName`, constants.

- [ ] Tests: labels resolve forward and backward; `.equ W 32` then `ldi r0, W+1` → imm 33; `.org 0x100` places next word at 0x100 with zeros before; `.word 1, 'A', -1` → `1, 65, 0xFFFF`; `KEY` predefined = 0xBF0; comments and blank lines ignored; `Assemble("")` → no words, no errors.
- [ ] Run → FAIL. Implement two passes (pass 1: sizes + labels; pass 2: encode). Run → PASS. Commit.

### Task P2.2: Encoding every instruction + friendly errors

- [ ] `TestEncodeAll`: one line per §4.3 row asserting exact words, e.g. `st [r5+VRAM], r0` → `0x0750, 0x0C00`; `shl r4, 1` → `0x1841`; `ld r2, [0x900]` → `0x0420, 0x0900`.
- [ ] `TestErrors` (exact messages, correct 1-based line): `unknown instruction "mvo"`, `"add" expects 2 operands, got 1`, `bad register "r9"`, `undefined label "loop2"`, `duplicate label "loop" (first on line 3)`, `shift count must be 0–15`, `value 70000 does not fit in 16 bits`, `program exceeds memory (0xFFF)`. Multiple errors reported in one pass; `AddrToLine` correct.
- [ ] Implement using `isa.Ops` only (no local opcode numbers). Run → PASS. Commit.

### Task P2.3: `demo.asm` + embed + golden test — needed by P3 at 2:30

**Files:** `programs/embed.go` (`var Demo, Snake string` via `//go:embed`; `var All = []struct{Name, Src string}`), `programs/demo.asm`, `programs/programs_test.go`.

- [ ] `demo.asm`: fills VRAM with a moving colour gradient + counter in R0, waits on FRAME each frame (exercises fetch/read/write heat everywhere).
- [ ] `TestDemoGolden`: assemble (no errors) → load into `cpu.New()` → `Run(100_000)` with `Tick()` every 1,000 → not Halted, ≥ 8 distinct colours in VRAM.
- [ ] PR `feat/asm` → **merge by 2:30**.

### Task P2.4: `snake.asm`

Design (write as comments at the top of the file first): SCORE/HIGH/LEN at `0x800/0x801/0x802`; body as a 256-entry ring buffer of packed `y*32+x` at `0x900–0x9FF` (max length 255); head/tail indices; direction from KEY (ignore 180° reversals and 0); move every 6 frames; food from `RAND & 0x3FF` re-rolled while on body; wall or self hit → game over screen; `enter` restarts; score drawn with a 3×5 digit font at row 0.

- [ ] `TestSnakeMoves`: run 2 s of frames with no key → head pixel moved right by ~20.
- [ ] `TestSnakeTurns`: SetKey(3) → head moves down; then SetKey(1) (reversal) → still moving down.
- [ ] `TestSnakeEats`: SetSeed so food lands in path → score digit changes, length +1.
- [ ] `TestSnakeGameOver`: run into wall → game-over marker; SetKey(5) → restarted.
- [ ] Commit; PR → **playable by 4:30**.

### Task P2.5 (stretch)
- [ ] `pong.asm` or `rain.asm` (matrix rain), added to `programs.All`.

---

## 11. P3 — Terminal UI (branch `feat/ui`)

All UI tests drive the Bubble Tea model directly: `m, _ = m.Update(msg)` then assert on `m.View()` or model fields.

### Task P3.1: App shell, theme, mock, layouts

**Files:** `ui/app.go`, `ui/theme.go`, `ui/mock.go`, `ui/app_test.go`, `cmd/gift16/main.go`.
**Produces:** `func New(m Machine, progs []Program) tea.Model` where `type Program struct{Name, Src string}`; `mockCPU` implementing `Machine` (random VRAM writes, ticking registers, fake heat).

- [ ] Tests: `WindowSizeMsg{160,45}` → View contains `MEMORY`; `{120,40}` → no `MEMORY`, has `DISPLAY`; `{40,10}` → contains `Please resize`; resize 160→40→160 without panic.
- [ ] Implement layout with Lip Gloss joins; dark phosphor theme (green/amber/cyan) and the 16 palette colours.
- [ ] Commit.

### Task P3.2: Display pane

- [ ] `TestPixelPair`: `pixelPair(top=2, bottom=5)` → `▀` with fg=palette[2], bg=palette[5]; equal colours → full block `█` fg only.
- [ ] Render 32×32 VRAM as 32 cols × 16 rows; side panel SCORE/HIGH/LEN read from fixed RAM addresses (`0x800/0x801/0x802`, P2 writes them). Commit.

### Task P3.3: Memory heatmap

- [ ] `TestCellColour`: region base colour by address (code/RAM/IO/VRAM); Write heat 255 → write colour; heat 0 → base colour; heat blends linearly between.
- [ ] 64×64 words → 64 cols × 32 rows half-blocks; call `Heat.Decay(12)` once per frame. Legend lines. Commit.

### Task P3.4: Registers, NOW line, disassembly

- [ ] Test: with R3=0x0186 View contains `R3 0186`; flags render `●Z ○N ○C`; disassembly pane marks PC line with `▶` and shows 8 lines around PC.
- [ ] Implement using `cpu.Disassemble`. Commit.

### Task P3.5: Run controls & speed

- [ ] Tests: `space` toggles running; `s` while paused executes exactly 1 instruction; `+` from 2 kHz → 3k; at 1 Hz, 60 ticks → exactly 1 instruction; at MAX a tick returns within ~15 ms (stub machine that counts calls); arrows/WASD call `SetKey(1–4)`, `enter` → 5; `r` → Reset+Load.
- [ ] Implement the 60 Hz `tea.Tick`: `Tick()` the machine, run per speed rules in §6, decay heat, track IPS (1 s window). Commit.

### Task P3.6: Source pane follows PC

- [ ] Test: with `AddrToLine[0x146]=237` and PC=0x146 → line 237 marked `▶` and scrolled into view.
- [ ] Footer of pane: `✓ N words 0 err` or `✗ N errors`. Commit.

### Task P3.7: Editor + assemble

- [ ] Tests: `e` enters edit mode (typing `q` does **not** quit); `esc` leaves; `ctrl+s` with valid source → reset + run new program; with a typo → errors listed, error lines marked `✗` in the source pane, **old program still running** (Review focus 1); empty source → error "program is empty", old program kept.
- [ ] `bubbles/textarea` for editing; the custom source pane (with highlighting) when not editing. Commit.

### Task P3.8: Boot screen, status bar, help

- [ ] Boot: ~2 s fake POST (`GIFT-16 BIOS v1.0`, memory test sweeping heatmap 0x000→0xFFF, `OK`), any key skips. Status bar: state (`▶ RUNNING` / `❚❚ PAUSED` / `■ HALTED` / `■ FAULT …`), clock, instr count, IPS, frame. `?` overlay with keys.
- [ ] Test: Halted machine → View contains `HALTED`; Fault → contains fault text. Commit; PR `feat/ui`.

### Task P3.9: Integration at 2:30
- [ ] `cmd/gift16/main.go`: `ui.New(cpu.New(), programs.All)`; delete `mock.go` usage from main (keep for tests). Run demo end-to-end; post screenshot in chat.

---

## 12. Timeline (adjust to event hours; freeze is announced ≥10 min before)

| Time | P1 | P2 | P3 |
|---|---|---|---|
| 0:00–0:45 | P1.1 skeleton + isa + ISA.md → push | Review ISA, start P2.1 | Review ISA, P3.1 with mock |
| 0:45–2:30 | P1.2–P1.6 | P2.1–P2.3 | P3.2–P3.5 |
| **2:30 ✅** | merge cpu | merge asm + demo | P3.9: demo runs on real CPU |
| 2:30–4:30 | P1.7 round-trip, then pair on Snake | P2.4 snake.asm | P3.6–P3.8 |
| **4:30 ✅** | Snake playable end-to-end | | |
| last hour | README, GIF, release binaries | P2.5 stretch / tune game | visual polish, 256-colour check |
| before freeze | One person submits the form; teammates listed under "Anything else" | | |

**If behind at 4:30:** cut in this order — P2.5 stretch → bus log → compact layout → boot animation. Never cut: Snake, glow, current-line highlight, editor+F5.

## 13. Working across countries
- Post in chat at every ✅ (merged / blocked / ETA).
- Each person runs their own Claude Code session in their own worktree, briefed with §4–§7 + their section.
- `docs/ISA.md` and `isa/isa.go` change only by agreed PR.
- Review each PR quickly (`/code-review`); merge small and often.

## 14. Done means
- [ ] `go build ./... && go vet ./... && go test ./...` passes; `BenchmarkRun` ≥ 1M instr/s.
- [ ] `go run ./cmd/gift16` → boot → demo runs; pixels, registers, memory glow and current line all move.
- [ ] Snake: arrows steer, reversal ignored, food appears, score counts, game over + `enter` restart.
- [ ] Pause, Step, all speeds work; at MAX the UI stays responsive.
- [ ] Edit snake colour + `ctrl+s` shows the change; a typo shows the error on the right line and the old program keeps running.
- [ ] Works in iTerm2 and Windows Terminal (truecolor) and macOS Terminal (256-colour) at 160×45; compact at 100×36; resize screen below.
- [ ] README with GIF + one-line install; binaries for macOS (arm64/amd64), Linux, Windows attached to a GitHub release.

## 15. Skills to use

| When | Skill |
|---|---|
| Before 0:45 freeze | `grilling` on §4 with the team |
| Start of each branch | `superpowers:using-git-worktrees` |
| Executing your section | `superpowers:subagent-driven-development` or `superpowers:executing-plans` |
| Every task | `superpowers:test-driven-development` |
| Any failing test / integration bug | `superpowers:systematic-debugging` |
| Before every PR | `code-review` |
| Before claiming a ✅ | `superpowers:verification-before-completion` |
| P3 glow / boot timing | `animate` (decision guidance) |
| Last hour | `engineering:documentation` (README) |
| Wrap-up | `superpowers:finishing-a-development-branch` |
