// Package programs embeds the bundled assembly programs. Owner: P2.
package programs

import _ "embed"

//go:embed demo.asm
var Demo string

//go:embed snake.asm
var Snake string

//go:embed blockfall.asm
var blockfallSource string

// All lists the bundled programs for the UI's program picker.
var All = []struct{ Name, Src string }{
	{Name: "demo.asm", Src: Demo},
	{Name: "snake.asm", Src: Snake},
	{Name: "blockfall.asm", Src: blockfallSource},
}
