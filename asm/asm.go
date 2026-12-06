package asm

import (
	"fmt"
	"strings"
	"unicode"

	"gift16/isa"
)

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

type symDef struct {
	val  uint16
	line int
}

type symTable struct {
	labels map[string]symDef
	consts map[string]uint16
	lines  map[string]int
}

func newSymTable() *symTable {
	return &symTable{
		labels: map[string]symDef{},
		consts: map[string]uint16{
			"KEY":   isa.KEY,
			"RAND":  isa.RAND,
			"FRAME": isa.FRAME,
			"VRAM":  isa.VRAM,
		},
		lines: map[string]int{},
	}
}

func (st *symTable) defineLabel(name string, addr uint16, line int) string {
	if prev, ok := st.lines[name]; ok {
		return fmt.Sprintf("duplicate label %q (first on line %d)", name, prev)
	}
	st.labels[name] = symDef{val: addr, line: line}
	st.lines[name] = line
	return ""
}

func (st *symTable) defineConst(name string, val uint16, line int) string {
	if prev, ok := st.lines[name]; ok {
		return fmt.Sprintf("duplicate label %q (first on line %d)", name, prev)
	}
	st.consts[name] = val
	st.lines[name] = line
	return ""
}

func (st *symTable) lookup(name string) (uint16, bool) {
	if v, ok := st.labels[name]; ok {
		return v.val, true
	}
	v, ok := st.consts[name]
	return v, ok
}

// Assemble turns source text into a memory image starting at 0x000.
func Assemble(src string) Program {
	prog := Program{
		Labels:     map[string]uint16{},
		AddrToLine: map[uint16]int{},
	}
	if strings.TrimSpace(src) == "" {
		// Still check if non-empty whitespace/comments only — returns empty Words and no Errors.
		lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
		for i, raw := range lines {
			pl := parseLine(i+1, raw)
			if pl.parseErr != "" {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: pl.parseErr})
			}
		}
		return prog
	}

	rawLines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	parsed := make([]parsedLine, 0, len(rawLines))
	for i, raw := range rawLines {
		parsed = append(parsed, parseLine(i+1, raw))
	}

	syms := newSymTable()
	pass1Bad := make(map[int]bool)

	// Pass 1: record labels, evaluate .equ and .org, compute addresses.
	pc := 0
	for _, pl := range parsed {
		if pl.parseErr != "" {
			prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: pl.parseErr})
			pass1Bad[pl.lineNum] = true
			continue
		}
		if pl.label != "" {
			if pc >= isa.MemSize {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: "program exceeds memory (0xFFF)"})
				pass1Bad[pl.lineNum] = true
				continue
			}
			if msg := syms.defineLabel(pl.label, uint16(pc), pl.lineNum); msg != "" {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: msg})
				pass1Bad[pl.lineNum] = true
			}
		}
		if pl.mnemonic == "" {
			continue
		}

		lower := strings.ToLower(pl.mnemonic)
		switch lower {
		case ".org":
			addr, msg := evalOrg(pl.operands, syms)
			if msg != "" {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: msg})
				pass1Bad[pl.lineNum] = true
				continue
			}
			pc = addr
		case ".equ":
			if msg := evalEqu(pl.operands, syms, pl.lineNum); msg != "" {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: msg})
				pass1Bad[pl.lineNum] = true
			}
		case ".word":
			if len(pl.operands) == 0 {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: `".word" expects at least 1 operand`})
				pass1Bad[pl.lineNum] = true
				continue
			}
			if pc+len(pl.operands) > isa.MemSize {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: "program exceeds memory (0xFFF)"})
				pass1Bad[pl.lineNum] = true
				pc += len(pl.operands)
				continue
			}
			pc += len(pl.operands)
		default:
			ops := isa.ByName(lower)
			if len(ops) == 0 {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: fmt.Sprintf("unknown instruction %q", pl.mnemonic)})
				pass1Bad[pl.lineNum] = true
				continue
			}
			size := ops[0].Size
			if pc+size > isa.MemSize {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: "program exceeds memory (0xFFF)"})
				pass1Bad[pl.lineNum] = true
				pc += size
				continue
			}
			pc += size
		}
	}

	for k, v := range syms.labels {
		prog.Labels[k] = v.val
	}

	// Pass 2: encode words and collect remaining semantic errors.
	mem := make([]uint16, isa.MemSize)
	highestWritten := -1
	pc = 0

	for _, pl := range parsed {
		if pass1Bad[pl.lineNum] || pl.mnemonic == "" {
			if !pass1Bad[pl.lineNum] {
				continue
			}
			// Keep pc roughly aligned if an instruction errored only on memory bounds.
			continue
		}

		lower := strings.ToLower(pl.mnemonic)
		switch lower {
		case ".org":
			addr, _ := evalOrg(pl.operands, syms)
			pc = addr
		case ".equ":
			// Already evaluated in pass 1.
		case ".word":
			for _, op := range pl.operands {
				val, msg := evalExpr16(op, syms)
				if msg != "" {
					prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: msg})
					break
				}
				if pc < isa.MemSize {
					mem[pc] = val
					if pc > highestWritten {
						highestWritten = pc
					}
				}
				pc++
			}
		default:
			ops := isa.ByName(lower)
			words, msg := encodeInstr(lower, ops, pl.operands, syms)
			if msg != "" {
				prog.Errors = append(prog.Errors, Error{Line: pl.lineNum, Msg: msg})
				pc += ops[0].Size
				continue
			}
			prog.AddrToLine[uint16(pc)] = pl.lineNum
			for _, w := range words {
				mem[pc] = w
				if pc > highestWritten {
					highestWritten = pc
				}
				pc++
			}
		}
	}

	if highestWritten >= 0 {
		prog.Words = mem[:highestWritten+1]
	}
	return prog
}

func evalOrg(operands []string, syms *symTable) (int, string) {
	if len(operands) != 1 {
		return 0, fmt.Sprintf(`".org" expects 1 operand, got %d`, len(operands))
	}
	val, msg := evalExprInt64(operands[0], syms)
	if msg != "" {
		return 0, msg
	}
	if val < 0 || val >= isa.MemSize {
		return 0, "program exceeds memory (0xFFF)"
	}
	return int(val), ""
}

func evalEqu(operands []string, syms *symTable, line int) string {
	var name, expr string
	switch len(operands) {
	case 1:
		s := strings.TrimSpace(operands[0])
		ws := strings.IndexFunc(s, unicode.IsSpace)
		if ws < 0 {
			return `".equ" expects NAME and value`
		}
		name = s[:ws]
		expr = strings.TrimSpace(s[ws:])
	case 2:
		name = strings.TrimSpace(operands[0])
		expr = strings.TrimSpace(operands[1])
	default:
		return fmt.Sprintf(`".equ" expects 2 operands, got %d`, len(operands))
	}
	if !isValidIdent(name) {
		return fmt.Sprintf("invalid .equ name %q", name)
	}
	val, msg := evalExpr16(expr, syms)
	if msg != "" {
		return msg
	}
	return syms.defineConst(name, val, line)
}

func encodeInstr(name string, ops []isa.Op, operands []string, syms *symTable) ([]uint16, string) {
	// Special-case ld and st which each have two shapes (abs vs idx).
	if name == "ld" || name == "st" {
		if len(operands) != 2 {
			return nil, fmt.Sprintf("%q expects 2 operands, got %d", name, len(operands))
		}
		if name == "ld" {
			return encodeLd(ops, operands[0], operands[1], syms)
		}
		return encodeSt(ops, operands[0], operands[1], syms)
	}

	op := ops[0]
	wantOps := expectedOperandCount(op.Shape)
	if len(operands) != wantOps {
		noun := "operands"
		if wantOps == 1 {
			noun = "operand"
		}
		return nil, fmt.Sprintf("%q expects %d %s, got %d", name, wantOps, noun, len(operands))
	}

	switch op.Shape {
	case isa.None:
		return []uint16{uint16(op.Code) << 8}, ""
	case isa.Rd:
		rd, msg := mustReg(operands[0])
		if msg != "" {
			return nil, msg
		}
		return []uint16{packWord(op.Code, rd, 0)}, ""
	case isa.Rs:
		rs, msg := mustReg(operands[0])
		if msg != "" {
			return nil, msg
		}
		return []uint16{packWord(op.Code, 0, rs)}, ""
	case isa.RdRs:
		rd, msg := mustReg(operands[0])
		if msg != "" {
			return nil, msg
		}
		rs, msg := mustReg(operands[1])
		if msg != "" {
			return nil, msg
		}
		return []uint16{packWord(op.Code, rd, rs)}, ""
	case isa.RdN:
		rd, msg := mustReg(operands[0])
		if msg != "" {
			return nil, msg
		}
		n, msg := evalExprInt64(operands[1], syms)
		if msg != "" {
			return nil, msg
		}
		if n < 0 || n > 15 {
			return nil, "shift count must be 0–15"
		}
		return []uint16{packWord(op.Code, rd, uint8(n))}, ""
	case isa.RdImm:
		rd, msg := mustReg(operands[0])
		if msg != "" {
			return nil, msg
		}
		imm, msg := evalExpr16(operands[1], syms)
		if msg != "" {
			return nil, msg
		}
		return []uint16{packWord(op.Code, rd, 0), imm}, ""
	case isa.Imm:
		imm, msg := evalExpr16(operands[0], syms)
		if msg != "" {
			return nil, msg
		}
		return []uint16{packWord(op.Code, 0, 0), imm}, ""
	default:
		return nil, fmt.Sprintf("unsupported shape for %q", name)
	}
}

func encodeLd(ops []isa.Op, dst, memOp string, syms *symTable) ([]uint16, string) {
	rd, msg := mustReg(dst)
	if msg != "" {
		return nil, msg
	}
	base, hasReg, imm, msg := parseMemOperand(memOp, syms)
	if msg != "" {
		return nil, msg
	}
	if hasReg {
		op := findShape(ops, isa.RdIdx)
		return []uint16{packWord(op.Code, rd, base), imm}, ""
	}
	op := findShape(ops, isa.RdAbs)
	return []uint16{packWord(op.Code, rd, 0), imm}, ""
}

func encodeSt(ops []isa.Op, memOp, src string, syms *symTable) ([]uint16, string) {
	base, hasReg, imm, msg := parseMemOperand(memOp, syms)
	if msg != "" {
		return nil, msg
	}
	rs, msg := mustReg(src)
	if msg != "" {
		return nil, msg
	}
	if hasReg {
		op := findShape(ops, isa.IdxRs)
		return []uint16{packWord(op.Code, base, rs), imm}, ""
	}
	op := findShape(ops, isa.AbsRs)
	return []uint16{packWord(op.Code, 0, rs), imm}, ""
}

func findShape(ops []isa.Op, shape isa.Shape) isa.Op {
	for _, op := range ops {
		if op.Shape == shape {
			return op
		}
	}
	return ops[0]
}

func expectedOperandCount(s isa.Shape) int {
	switch s {
	case isa.None:
		return 0
	case isa.Rd, isa.Rs, isa.Imm:
		return 1
	default:
		return 2
	}
}

func packWord(code, a, b uint8) uint16 {
	return uint16(code)<<8 | uint16(a&0xF)<<4 | uint16(b&0xF)
}

func mustReg(tok string) (uint8, string) {
	r, ok, _ := parseRegister(tok)
	if !ok {
		return 0, fmt.Sprintf("bad register %q", strings.TrimSpace(tok))
	}
	return r, ""
}

// parseMemOperand parses `[expr]`, `[reg]`, or `[reg+expr]` / `[reg-expr]`.
func parseMemOperand(operand string, syms *symTable) (reg uint8, hasReg bool, imm uint16, errMsg string) {
	s := strings.TrimSpace(operand)
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		return 0, false, 0, fmt.Sprintf("expected memory operand [...], got %q", s)
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return 0, false, 0, "empty memory operand []"
	}
	toks, err := tokenizeExpr(inner)
	if err != "" {
		return 0, false, 0, err
	}
	if len(toks) > 0 && toks[0].kind == tokIdent {
		r, ok, isRegLike := parseRegister(toks[0].raw)
		if isRegLike {
			if !ok {
				return 0, false, 0, fmt.Sprintf("bad register %q", toks[0].raw)
			}
			if len(toks) == 1 {
				return r, true, 0, ""
			}
			if toks[1].kind != tokOp {
				return 0, false, 0, fmt.Sprintf("expected '+' or '-' after %s in %q", toks[0].raw, s)
			}
			rest := toks[1:]
			if rest[0].raw == "+" {
				rest = rest[1:]
			}
			v, msg := evalTokens16(rest, syms, inner)
			if msg != "" {
				return 0, false, 0, msg
			}
			return r, true, v, ""
		}
	}
	v, msg := evalTokens16(toks, syms, inner)
	if msg != "" {
		return 0, false, 0, msg
	}
	return 0, false, v, ""
}

func evalExpr16(expr string, syms *symTable) (uint16, string) {
	v, msg := evalExprInt64(expr, syms)
	if msg != "" {
		return 0, msg
	}
	if v < -32768 || v > 65535 {
		return 0, fmt.Sprintf("value %d does not fit in 16 bits", v)
	}
	return uint16(v), ""
}

func evalExprInt64(expr string, syms *symTable) (int64, string) {
	toks, err := tokenizeExpr(strings.TrimSpace(expr))
	if err != "" {
		return 0, err
	}
	return evalTokensInt64(toks, syms, expr)
}

func evalTokens16(toks []exprTok, syms *symTable, raw string) (uint16, string) {
	v, msg := evalTokensInt64(toks, syms, raw)
	if msg != "" {
		return 0, msg
	}
	if v < -32768 || v > 65535 {
		return 0, fmt.Sprintf("value %d does not fit in 16 bits", v)
	}
	return uint16(v), ""
}

func evalTokensInt64(toks []exprTok, syms *symTable, raw string) (int64, string) {
	if len(toks) == 0 {
		return 0, fmt.Sprintf("empty expression %q", raw)
	}
	idx := 0
	sign := int64(1)
	if toks[0].kind == tokOp {
		if toks[0].raw == "-" {
			sign = -1
		} else if toks[0].raw != "+" {
			return 0, fmt.Sprintf("unexpected operator %q", toks[0].raw)
		}
		idx++
	}
	if idx >= len(toks) {
		return 0, fmt.Sprintf("incomplete expression %q", raw)
	}

	val, msg := evalTerm(toks[idx], syms)
	if msg != "" {
		return 0, msg
	}
	total := sign * val
	idx++

	for idx < len(toks) {
		if toks[idx].kind != tokOp {
			return 0, fmt.Sprintf("expected '+' or '-' in %q", raw)
		}
		op := toks[idx].raw
		idx++
		if idx >= len(toks) {
			return 0, fmt.Sprintf("trailing %q in %q", op, raw)
		}
		termVal, msg := evalTerm(toks[idx], syms)
		if msg != "" {
			return 0, msg
		}
		if op == "+" {
			total += termVal
		} else {
			total -= termVal
		}
		idx++
	}
	return total, ""
}

func evalTerm(t exprTok, syms *symTable) (int64, string) {
	switch t.kind {
	case tokNum:
		return t.num, ""
	case tokIdent:
		v, ok := syms.lookup(t.raw)
		if !ok {
			return 0, fmt.Sprintf("undefined label %q", t.raw)
		}
		return int64(v), ""
	default:
		return 0, fmt.Sprintf("unexpected token %q", t.raw)
	}
}
