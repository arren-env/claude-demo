// Command gift16 runs the GIFT-16 terminal computer. Owner: P3.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"gift16/cpu"
	"gift16/programs"
	"gift16/ui"
)

func main() {
	mock := flag.Bool("mock", false, "run the fake machine (UI demo without programs)")
	flag.Parse()

	progs := make([]ui.Program, 0, len(programs.All))
	for _, p := range programs.All {
		progs = append(progs, ui.Program{Name: p.Name, Src: p.Src})
	}

	// Until P2's programs land there is nothing to run, so fall back to the mock.
	var m ui.Machine = cpu.New()
	if *mock || len(progs) == 0 {
		m = ui.NewMockMachine()
		if len(progs) == 0 {
			progs = []ui.Program{{Name: "mock.asm", Src: "; fake machine: programs not merged yet\nloop: jmp loop\n"}}
		}
	}

	if _, err := tea.NewProgram(ui.New(m, progs, ui.WithBoot(), ui.WithStartProgram("snake.asm")), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "gift16:", err)
		os.Exit(1)
	}
}
