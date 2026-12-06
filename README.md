# GIFT-16

GIFT-16 is a 16-bit computer built from scratch that runs in your terminal. We designed its instruction set, built the CPU and assembler in Go, and wrote the bundled programs in GIFT-16 assembly.

Play **Snake** or **Blockfall**, or open **Demo** to watch the display and memory change. With **Inspect a Pixel**, you can pause the game, select a pixel, and jump to the assembly instruction that last wrote it.

## Run locally

From the repository root, with Go 1.24.2 or later installed:

```sh
go run ./cmd/gift16
```

Use the arrow keys and **Enter** in the launcher. To start directly in Blockfall:

```sh
go run ./cmd/gift16 --skip --game blockfall
```

The terminal needs at least **100 columns × 36 rows**. The full developer layout, including the complete memory map, is available at **160 × 45** or larger.

## Controls

| Key | Action |
| --- | --- |
| Arrow keys or WASD | Play the selected game |
| Enter | Start or restart Snake, or hard-drop in Blockfall |
| I | Freeze the game and inspect a pixel. Use the arrows to select it and Esc to close. |
| Z | Switch between the board and developer views |
| Space / S | Pause or resume / step one instruction while paused |
| E | Edit the assembly. Press Ctrl+S or F5 to assemble and run it. |
| M / Q | Open the game launcher / quit |

## Team

| Member | Role | Contributions |
| --- | --- | --- |
| **zenitsu-pvtttt** | Instruction set and CPU | Designed the instruction set and implemented the CPU emulator, memory-mapped I/O, and disassembler. Built Blockfall and Inspect a Pixel. |
| **Ayush** | Assembler and programs | Implemented the assembler, wrote Snake and Demo, and added program tests that run on the emulated CPU. |
| **Kaushal Tarpara** | Terminal interface | Built the terminal UI, game launcher, assembly editor, board and developer views, and CPU activity display. |

## How we used Claude

Claude helped us turn the concept into an implementation plan and agree on interfaces so three teammates could work in parallel. We also used it to help implement and test the CPU and disassembler, and to build an early interactive playground that verified keyboard input and display output.

See the [instruction set](docs/ISA.md) and [project plan](plan.md) for the technical details. Run the test suite with `go test ./...`.
