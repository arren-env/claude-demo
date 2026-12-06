package asm

import (
	"strings"
	"testing"

	"gift16/cpu"
	"gift16/isa"
)

func TestEmptyAndComments(t *testing.T) {
	for _, src := range []string{"", "   \n\t\n", "; comment only\n  ; another\n"} {
		p := Assemble(src)
		if len(p.Errors) != 0 {
			t.Fatalf("Assemble(%q) errors: %v", src, p.Errors)
		}
		if len(p.Words) != 0 {
			t.Fatalf("Assemble(%q) words = %v, want empty", src, p.Words)
		}
	}
}

func TestLabelsDirectivesAndExpressions(t *testing.T) {
	src := `
; header comment
.equ W 32
start:
	jmp after      ; forward label
back:
	ldi r0, W+1    ; .equ expression -> 33
	ldi r1, KEY    ; predefined KEY = 0xBF0
	ldi r2, ';'    ; semicolon in char literal
after:
	jz back        ; backward label
.org 0x100
	.word 1, 'A', -1
`
	p := Assemble(src)
	if len(p.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", p.Errors)
	}
	if p.Labels["start"] != 0 || p.Labels["back"] != 2 || p.Labels["after"] != 8 {
		t.Fatalf("unexpected labels: %v", p.Labels)
	}
	if len(p.Words) != 0x103 {
		t.Fatalf("len(Words) = %d, want %d", len(p.Words), 0x103)
	}
	// Check gap zeros before .org 0x100
	for addr := 10; addr < 0x100; addr++ {
		if p.Words[addr] != 0 {
			t.Fatalf("gap word at 0x%03X = 0x%04X, want 0", addr, p.Words[addr])
		}
	}
	// Forward/backward labels and expressions
	if p.Words[0] != 0x3000 || p.Words[1] != 8 {
		t.Errorf("jmp after = %04X %04X, want 3000 0008", p.Words[0], p.Words[1])
	}
	if p.Words[2] != 0x0300 || p.Words[3] != 33 {
		t.Errorf("ldi r0, W+1 = %04X %04X, want 0300 0021", p.Words[2], p.Words[3])
	}
	if p.Words[4] != 0x0310 || p.Words[5] != isa.KEY {
		t.Errorf("ldi r1, KEY = %04X %04X, want 0310 %04X", p.Words[4], p.Words[5], isa.KEY)
	}
	if p.Words[6] != 0x0320 || p.Words[7] != ';' {
		t.Errorf("ldi r2, ';' = %04X %04X, want 0320 %04X", p.Words[6], p.Words[7], ';')
	}
	if p.Words[8] != 0x3100 || p.Words[9] != 2 {
		t.Errorf("jz back = %04X %04X, want 3100 0002", p.Words[8], p.Words[9])
	}
	// .word 1, 'A', -1 at 0x100..0x102
	if p.Words[0x100] != 1 || p.Words[0x101] != 65 || p.Words[0x102] != 0xFFFF {
		t.Errorf(".word = %v, want [1 65 65535]", p.Words[0x100:0x103])
	}
	// Case-insensitive mnemonics/registers, case-sensitive labels
	p2 := Assemble("LDI R3, VRAM+32\n")
	if len(p2.Errors) != 0 || p2.Words[0] != 0x0330 || p2.Words[1] != isa.VRAM+32 {
		t.Errorf("case-insensitivity failed: words=%v errs=%v", p2.Words, p2.Errors)
	}
}

func TestEncodeAll(t *testing.T) {
	cases := []struct {
		src  string
		want []uint16
	}{
		{"nop", []uint16{0x0000}},
		{"halt", []uint16{0x0100}},
		{"mov r1, r3", []uint16{0x0213}},
		{"ldi r2, 0x1234", []uint16{0x0320, 0x1234}},
		{"ld r2, [0x900]", []uint16{0x0420, 0x0900}},
		{"ld r2, [r5+0x0C00]", []uint16{0x0525, 0x0C00}},
		{"st [0x900], r1", []uint16{0x0601, 0x0900}},
		{"st [r5+VRAM], r0", []uint16{0x0750, 0x0C00}},
		{"add r1, r2", []uint16{0x1012}},
		{"sub r3, r4", []uint16{0x1134}},
		{"mul r5, r6", []uint16{0x1256}},
		{"div r7, r0", []uint16{0x1370}},
		{"mod r1, r2", []uint16{0x1412}},
		{"and r3, r4", []uint16{0x1534}},
		{"or r5, r6", []uint16{0x1656}},
		{"xor r7, r0", []uint16{0x1770}},
		{"shl r4, 1", []uint16{0x1841}},
		{"shr r4, 15", []uint16{0x194F}},
		{"cmp r2, r3", []uint16{0x1A23}},
		{"not r3", []uint16{0x1B30}},
		{"inc r3", []uint16{0x1C30}},
		{"dec r3", []uint16{0x1D30}},
		{"addi r0, 10", []uint16{0x2000, 10}},
		{"subi r1, 20", []uint16{0x2110, 20}},
		{"andi r2, 0x00FF", []uint16{0x2520, 0x00FF}},
		{"cmpi r3, 0x0005", []uint16{0x2A30, 5}},
		{"jmp 0x0010", []uint16{0x3000, 0x0010}},
		{"jz 0x0010", []uint16{0x3100, 0x0010}},
		{"jnz 0x0010", []uint16{0x3200, 0x0010}},
		{"jc 0x0010", []uint16{0x3300, 0x0010}},
		{"jnc 0x0010", []uint16{0x3400, 0x0010}},
		{"jn 0x0010", []uint16{0x3500, 0x0010}},
		{"jnn 0x0010", []uint16{0x3600, 0x0010}},
		{"call 0x0050", []uint16{0x3800, 0x0050}},
		{"ret", []uint16{0x3900}},
		{"push r7", []uint16{0x3A07}},
		{"pop r6", []uint16{0x3B60}},
	}

	if len(cases) != len(isa.Ops) {
		t.Fatalf("TestEncodeAll covers %d ops, isa.Ops has %d", len(cases), len(isa.Ops))
	}

	for _, tc := range cases {
		p := Assemble(tc.src)
		if len(p.Errors) != 0 {
			t.Errorf("%q: unexpected errors: %v", tc.src, p.Errors)
			continue
		}
		if len(p.Words) != len(tc.want) {
			t.Errorf("%q: got %d words %X, want %d %X", tc.src, len(p.Words), p.Words, len(tc.want), tc.want)
			continue
		}
		for i := range tc.want {
			if p.Words[i] != tc.want[i] {
				t.Errorf("%q: word[%d] = 0x%04X, want 0x%04X", tc.src, i, p.Words[i], tc.want[i])
			}
		}
		// Verify Disassemble parses our emitted words with matching size.
		_, size := cpu.Disassemble(p.Words, 0)
		if size != len(tc.want) {
			t.Errorf("%q: Disassemble size = %d, want %d", tc.src, size, len(tc.want))
		}
	}
}

func TestErrorsAndAddrToLine(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		msg  string
	}{
		{"unknown", "nop\nmvo r0, r1", 2, `unknown instruction "mvo"`},
		{"arity", "add r0", 1, `"add" expects 2 operands, got 1`},
		{"badreg", "mov r0, r9", 1, `bad register "r9"`},
		{"undef", "jmp loop2", 1, `undefined label "loop2"`},
		{"dup", "nop\nnop\nloop:\nnop\nloop:", 5, `duplicate label "loop" (first on line 3)`},
		{"shift", "shl r0, 16", 1, "shift count must be 0–15"},
		{"overflow", "ldi r0, 70000", 1, "value 70000 does not fit in 16 bits"},
		{"mem", ".org 0xFFF\nldi r0, 1", 2, "program exceeds memory (0xFFF)"},
	}
	for _, tc := range cases {
		p := Assemble(tc.src)
		if len(p.Errors) != 1 {
			t.Fatalf("%s: got %d errors %v, want 1", tc.name, len(p.Errors), p.Errors)
		}
		if p.Errors[0].Line != tc.line || p.Errors[0].Msg != tc.msg {
			t.Errorf("%s: got (%d, %q), want (%d, %q)", tc.name, p.Errors[0].Line, p.Errors[0].Msg, tc.line, tc.msg)
		}
	}

	// Multiple errors in one pass
	multi := "mvo r0\nadd r0\nmov r0, r9\njmp missing"
	p := Assemble(multi)
	if len(p.Errors) != 4 {
		t.Fatalf("multi-error: got %d errors %v, want 4", len(p.Errors), p.Errors)
	}

	// AddrToLine maps first word of each instruction to 1-based line
	src := strings.Join([]string{
		"; line 1 comment",
		"ldi r0, 10",
		"add r0, r0",
		"halt",
	}, "\n")
	p2 := Assemble(src)
	if len(p2.Errors) != 0 {
		t.Fatalf("AddrToLine setup failed: %v", p2.Errors)
	}
	if p2.AddrToLine[0] != 2 || p2.AddrToLine[2] != 3 || p2.AddrToLine[3] != 4 {
		t.Errorf("AddrToLine = %v, want {0:2, 2:3, 3:4}", p2.AddrToLine)
	}
}
