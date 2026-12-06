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
	skip := flag.Bool("skip", false, "skip the boot screen and launcher, start the game right away")
	game := flag.String("game", "", "game to select or start: snake, blockfall, demo, …")
	name := flag.String("name", "", "player name (saved for next time)")
	fresh := flag.Bool("fresh", false, "forget the saved player, scores and settings")
	list := flag.Bool("list", false, "list the bundled games and exit")
	flag.Parse()

	progs := make([]ui.Program, 0, len(programs.All))
	for _, p := range programs.All {
		progs = append(progs, ui.Program{Name: p.Name, Src: p.Src})
	}
	if *list {
		for i, p := range progs {
			fmt.Printf("%d  %s\n", i+1, p.Name)
		}
		return
	}
	if *fresh {
		_ = os.Remove(ui.DefaultConfigPath())
	}

	// Until programs exist there is nothing to run, so fall back to the mock.
	var m ui.Machine = cpu.New()
	if *mock || len(progs) == 0 {
		m = ui.NewMockMachine()
		if len(progs) == 0 {
			progs = []ui.Program{{Name: "mock.asm", Src: "; fake machine: programs not merged yet\nloop: jmp loop\n"}}
		}
	}

	opts := []ui.Option{ui.WithBoot(), ui.WithStartProgram("snake.asm"), ui.WithLauncher(""), ui.WithBigScreen()}
	if *skip {
		opts = append(opts, ui.WithSkipIntro())
	}
	if *game != "" {
		opts = append(opts, ui.WithStartGame(*game))
	}
	if *name != "" {
		opts = append(opts, ui.WithPlayer(*name))
	}

	if _, err := tea.NewProgram(ui.New(m, progs, opts...), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "gift16:", err)
		os.Exit(1)
	}
}
