# GIFT-16 ISA (frozen — change only by agreed PR that also updates isa/isa.go)


Decided here so nobody has to guess. Changing it requires agreement in team chat **and** updating `isa/isa.go`, `docs/ISA.md` and tests in one PR.

## 1 Machine
- **Word** 16 bits, unsigned unless stated. **Memory** 4096 words; every address is masked `& 0x0FFF` (PC, SP, effective addresses wrap — never panic).
- **Registers** R0–R7 (general), PC, SP. **Flags** Z (result == 0), N (bit 15 of result), C (see table).
- **Reset:** all memory, registers, flags, `Cycles`, heat = 0; `PC = 0x000`; `SP = 0xBF0`; RAND seed = `0xACE1`; `Halted = false`; `Fault = ""`. The UI calls `Load` again after `Reset`.

## 2 Encoding
Word 0 = `opcode(8) | a(4) | b(4)` → `op<<8 | a<<4 | b`. Optional word 1 = 16-bit immediate / address.
`a` and `b` hold register numbers 0–7 (assembler never emits 8–15; CPU masks with `& 7`), except in `shl`/`shr` where `b` is a shift count 0–15.

## 3 Opcode table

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

## 4 Memory map & I/O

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

## 5 Assembler syntax
- One statement per line: `[label:] [mnemonic operands] [; comment]`.
- Mnemonics, registers (`r0`–`r7`) and directives are case-insensitive; labels and `.equ` names are case-sensitive.
- Literals: decimal `42`, negative `-1` (→ 0xFFFF), hex `0x2A`, char `'c'`.
- Value expression: `term (('+'|'-') term)*`, term = literal | label | `.equ` name. Example `[r5+VRAM+32]`.
- Directives: `.org addr` (set location counter), `.equ NAME value` (must be defined before use), `.word v, v, …`.
- Predefined names: `KEY RAND FRAME VRAM` = `0xBF0 0xBF1 0xBF2 0xC00`.

