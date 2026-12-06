// Package asm is the GIFT-16 assembler (docs/ISA.md §4.5). Owner: P2.
package asm

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type parsedLine struct {
	lineNum  int
	label    string
	mnemonic string
	operands []string
	raw      string
	parseErr string
}

// stripComment removes a `;` comment while preserving `;` inside char literals.
func stripComment(line string) string {
	inChar := false
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inChar {
			if c == '\\' {
				escaped = true
			} else if c == '\'' {
				inChar = false
			}
			continue
		}
		if c == '\'' {
			inChar = true
			continue
		}
		if c == ';' {
			return line[:i]
		}
	}
	return line
}

// parseLine splits a single source line into optional label, mnemonic/directive,
// and comma-separated operands.
func parseLine(lineNum int, raw string) parsedLine {
	pl := parsedLine{lineNum: lineNum, raw: raw}
	s := strings.TrimSpace(stripComment(raw))
	if s == "" {
		return pl
	}

	if idx := findLabelColon(s); idx >= 0 {
		pl.label = s[:idx]
		if !isValidIdent(pl.label) {
			pl.parseErr = fmt.Sprintf("invalid label %q", pl.label)
			return pl
		}
		s = strings.TrimSpace(s[idx+1:])
		if s == "" {
			return pl
		}
	}

	ws := strings.IndexFunc(s, unicode.IsSpace)
	if ws < 0 {
		pl.mnemonic = s
		return pl
	}
	pl.mnemonic = s[:ws]
	rest := strings.TrimSpace(s[ws:])
	if rest == "" {
		return pl
	}

	ops, err := splitOperands(rest)
	if err != "" {
		pl.parseErr = err
		return pl
	}
	pl.operands = ops
	return pl
}

// findLabelColon returns the index of ':' if s starts with a label (no spaces,
// quotes, brackets, or commas before ':'), or -1 otherwise.
func findLabelColon(s string) int {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ':' {
			return i
		}
		if unicode.IsSpace(rune(c)) || c == '\'' || c == '[' || c == ',' {
			return -1
		}
	}
	return -1
}

// splitOperands splits comma-separated operands while ignoring commas inside
// character literals (e.g. ',') or brackets.
func splitOperands(s string) ([]string, string) {
	var ops []string
	start := 0
	inChar := false
	escaped := false
	depth := 0

	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inChar {
			if c == '\\' {
				escaped = true
			} else if c == '\'' {
				inChar = false
			}
			continue
		}
		switch c {
		case '\'':
			inChar = true
		case '[':
			depth++
		case ']':
			depth--
			if depth < 0 {
				return nil, "unexpected ']'"
			}
		case ',':
			if depth == 0 {
				op := strings.TrimSpace(s[start:i])
				if op == "" {
					return nil, "empty operand before ','"
				}
				ops = append(ops, op)
				start = i + 1
			}
		}
	}
	if inChar {
		return nil, "unterminated character literal"
	}
	if depth != 0 {
		return nil, "unterminated '['"
	}
	last := strings.TrimSpace(s[start:])
	if last == "" {
		return nil, "trailing ','"
	}
	ops = append(ops, last)
	return ops, ""
}

func isValidIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

// parseRegister parses r0..r7 (case-insensitive). Returns (reg, ok, isRegLike).
func parseRegister(tok string) (uint8, bool, bool) {
	s := strings.TrimSpace(tok)
	if len(s) < 2 || (s[0] != 'r' && s[0] != 'R') {
		return 0, false, false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false, false
		}
	}
	n, err := strconv.Atoi(s[1:])
	if err != nil || n < 0 || n > 7 {
		return 0, false, true
	}
	return uint8(n), true, true
}

type exprTokKind uint8

const (
	tokOp exprTokKind = iota
	tokNum
	tokIdent
)

type exprTok struct {
	kind exprTokKind
	raw  string
	num  int64
}

// tokenizeExpr splits an expression into terms and '+'/'-' operators.
func tokenizeExpr(s string) ([]exprTok, string) {
	var toks []exprTok
	i := 0
	for i < len(s) {
		if unicode.IsSpace(rune(s[i])) {
			i++
			continue
		}
		if s[i] == '+' || s[i] == '-' {
			toks = append(toks, exprTok{kind: tokOp, raw: s[i : i+1]})
			i++
			continue
		}
		if s[i] == '\'' {
			end, val, err := parseCharLit(s[i:])
			if err != "" {
				return nil, err
			}
			toks = append(toks, exprTok{kind: tokNum, raw: s[i : i+end], num: val})
			i += end
			continue
		}
		j := i
		for j < len(s) && !unicode.IsSpace(rune(s[j])) && s[j] != '+' && s[j] != '-' {
			j++
		}
		word := s[i:j]
		i = j
		if word[0] >= '0' && word[0] <= '9' {
			val, err := strconv.ParseInt(word, 0, 64)
			if err != nil {
				if errors.Is(err, strconv.ErrRange) {
					return nil, fmt.Sprintf("value %s does not fit in 16 bits", word)
				}
				return nil, fmt.Sprintf("invalid number %q", word)
			}
			toks = append(toks, exprTok{kind: tokNum, raw: word, num: val})
		} else if isValidIdent(word) {
			toks = append(toks, exprTok{kind: tokIdent, raw: word})
		} else {
			return nil, fmt.Sprintf("invalid expression token %q", word)
		}
	}
	return toks, ""
}

// parseCharLit parses a character literal starting with a single quote and returns
// bytes consumed, rune value, and optional error message.
func parseCharLit(s string) (int, int64, string) {
	if len(s) < 3 || s[0] != '\'' {
		return 0, 0, "invalid character literal"
	}
	if s[1] == '\\' {
		if len(s) < 4 || s[3] != '\'' {
			return 0, 0, "invalid escaped character literal"
		}
		var v int64
		switch s[2] {
		case 'n':
			v = '\n'
		case 'r':
			v = '\r'
		case 't':
			v = '\t'
		case '\\':
			v = '\\'
		case '\'':
			v = '\''
		case '0':
			v = 0
		default:
			return 0, 0, fmt.Sprintf("unknown escape '\\%c'", s[2])
		}
		return 4, v, ""
	}
	r, width := utf8.DecodeRuneInString(s[1:])
	if r == '\'' {
		return 0, 0, "empty character literal"
	}
	if 1+width >= len(s) || s[1+width] != '\'' {
		return 0, 0, "unterminated character literal"
	}
	return 1 + width + 1, int64(r), ""
}
