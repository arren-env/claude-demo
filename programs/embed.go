// Package programs embeds the bundled assembly programs. Owner: P2.
package programs

import (
	_ "embed"

	"gift16/asm"
)

//go:embed blockfall.asm
var blockfallSource string

// All lists the bundled programs for the UI's program picker.
var All []struct{ Name, Src string }

func init() {
	// The UI falls back to its mock when All is empty. Keep that fallback
	// until the assembler can produce a ROM.
	if len(asm.Assemble("halt").Words) != 0 {
		All = append(All, struct{ Name, Src string }{"blockfall.asm", blockfallSource})
	}
}
