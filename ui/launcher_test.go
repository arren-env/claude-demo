package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bt "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"gift16/cpu"
	"gift16/programs"
)

func realProgs() []Program {
	var ps []Program
	for _, p := range programs.All {
		ps = append(ps, Program{Name: p.Name, Src: p.Src})
	}
	return ps
}

func cfgPath(t *testing.T) string { return filepath.Join(t.TempDir(), "gift16.json") }

func writeCfg(t *testing.T, path string, c Config) {
	b, _ := json.Marshal(c)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readCfg(t *testing.T, path string) Config {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("config not saved: %v", err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func launch(t *testing.T, path string, opts ...Option) bt.Model {
	opts = append([]Option{WithLauncher(path)}, opts...)
	m := New(cpu.New(), realProgs(), opts...)
	m, _ = m.Update(bt.WindowSizeMsg{Width: fullW, Height: fullH})
	return m
}

func screen(m bt.Model) string { return ansi.Strip(m.View()) }

func typeName(m bt.Model, name string) bt.Model {
	for _, r := range name {
		m, _ = m.Update(bt.KeyMsg{Type: bt.KeyRunes, Runes: []rune{r}})
	}
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyEnter})
	return m
}

func gameIndex(m bt.Model, name string) int {
	for i, p := range m.(Model).progs {
		if p.Name == name {
			return i
		}
	}
	return -1
}

func TestFirstRunAsksNameAfterBoot(t *testing.T) {
	path := cfgPath(t)
	m := launch(t, path, WithBoot())
	if !strings.Contains(screen(m), "BIOS") {
		t.Fatal("boot comes first")
	}
	m = ticks(m, bootFrames+1)
	if !strings.Contains(screen(m), "WHO IS PLAYING") {
		t.Fatalf("first run should ask for a name:\n%s", screen(m))
	}
	m = typeName(m, "Kaushal")
	v := screen(m)
	for _, want := range []string{"Kaushal", "Snake", "Blockfall", "Demo", "PREVIEW"} {
		if !strings.Contains(v, want) {
			t.Errorf("launcher missing %q", want)
		}
	}
	if readCfg(t, path).Name != "Kaushal" {
		t.Error("name should be saved")
	}
}

func TestSavedNameGoesStraightToLauncher(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "Ayush"})
	m := launch(t, path)
	v := screen(m)
	if strings.Contains(v, "WHO IS PLAYING") || !strings.Contains(v, "Welcome back, Ayush") {
		t.Errorf("saved player should be greeted:\n%s", v)
	}
}

func TestEscOnNamePromptPlaysAsGuest(t *testing.T) {
	m := launch(t, cfgPath(t))
	m, _ = m.Update(bt.KeyMsg{Type: bt.KeyEsc})
	if v := screen(m); !strings.Contains(v, "guest") || strings.Contains(v, "WHO IS PLAYING") {
		t.Errorf("esc should skip the name prompt as guest:\n%s", v)
	}
}

func TestLauncherPicksGameAndRecommendedSpeed(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "K"})
	m := launch(t, path)
	want := gameIndex(m, "snake.asm")
	for m.(Model).sel != want {
		m = press(m, "down")
	}
	m = press(m, "enter")
	md := m.(Model)
	if md.scr != scrGame || md.cur != want {
		t.Fatalf("enter should start snake (scr=%v cur=%d)", md.scr, md.cur)
	}
	if md.speedLabel() != "100 kHz" {
		t.Errorf("snake should start at its recommended 100 kHz, got %s", md.speedLabel())
	}
	if !strings.Contains(screen(m), "DISPLAY") || !strings.Contains(screen(m), "K") {
		t.Error("game screen with the player name should show")
	}
	if readCfg(t, path).LastGame != "snake.asm" {
		t.Error("last game should be remembered")
	}
}

func TestMReturnsToLauncherAndSavesBest(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "K"})
	m := launch(t, path, WithStartGame("snake"))
	m = press(m, "enter")
	name := m.(Model).progs[m.(Model).cur].Name
	if name != "snake.asm" {
		t.Fatalf("started %s, want snake.asm", name)
	}
	m.(Model).mach.State().Mem[0x800] = 7
	m = ticks(m, 1)
	m.(Model).mach.State().Mem[0x800] = 3 // score dropped (restart): best stays 7
	m = press(m, "m")
	if m.(Model).scr != scrMenu {
		t.Fatal("m should go back to the launcher")
	}
	if got := readCfg(t, path).Best[name]; got != 7 {
		t.Errorf("best score for %s = %d, want 7", name, got)
	}
	if !strings.Contains(screen(m), "best 7") {
		t.Error("launcher should show the best score")
	}
}

func TestSkipIntroIsSavedAndUsed(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "K"})
	m := launch(t, path, WithBoot())
	m = press(m, "x") // skip boot
	m = press(m, "down", "i")
	c := readCfg(t, path)
	if !c.SkipIntro {
		t.Fatal("i should save skip intro")
	}
	m = press(m, "enter")
	last := m.(Model).progs[m.(Model).cur].Name

	again := launch(t, path, WithBoot())
	md := again.(Model)
	if md.scr != scrGame || md.progs[md.cur].Name != last {
		t.Errorf("with skip intro, the last game (%s) should start right away (scr=%v)", last, md.scr)
	}
	if !strings.Contains(screen(again), "m menu") {
		t.Error("game footer should mention m for the menu")
	}
}

func TestFlagsOverrideSavedSettings(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "K"})
	m := launch(t, path, WithBoot(), WithSkipIntro(), WithStartGame("blockfall"), WithPlayer("Zen"))
	md := m.(Model)
	if md.scr != scrGame || md.progs[md.cur].Name != "blockfall.asm" {
		t.Errorf("--skip --game blockfall should start blockfall (scr=%v)", md.scr)
	}
	if !strings.Contains(screen(m), "Zen") {
		t.Error("--name should set the player")
	}
}

func TestQuitFromGameSavesBest(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "K"})
	m := press(launch(t, path, WithStartGame("snake")), "enter")
	name := m.(Model).progs[m.(Model).cur].Name
	m.(Model).mach.State().Mem[0x800] = 12
	m = ticks(m, 1)
	_, cmd := m.Update(key("q"))
	if cmd == nil {
		t.Fatal("q should quit")
	}
	if readCfg(t, path).Best[name] != 12 {
		t.Error("quitting should save the best score")
	}
}

func TestPreviewRunsSelectedGame(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "K"})
	m := launch(t, path)
	want := gameIndex(m, "demo.asm")
	for m.(Model).sel != want {
		m = press(m, "down")
	}
	m = ticks(m, 30)
	lit := 0
	for _, w := range m.(Model).preview.Mem[0xC00:] {
		if w != 0 {
			lit++
		}
	}
	if lit < 100 {
		t.Errorf("preview should run the demo and draw pixels, lit=%d", lit)
	}
	if m.(Model).mach.State().Cycles != 0 {
		t.Error("the main machine must not run while in the launcher")
	}
}

func TestGameInfoFromSource(t *testing.T) {
	g := gameInfo(Program{Name: "snake.asm", Src: "; ====\n; GIFT-16 Snake — playable snake\n; more\nnop\n"})
	if g.Title != "Snake" || g.About != "GIFT-16 Snake — playable snake" {
		t.Errorf("got %+v", g)
	}
	other := gameInfo(Program{Name: "pong_v2.asm", Src: "nop\n"})
	if other.Title != "Pong V2" || other.Hz == 0 {
		t.Errorf("unknown games get a title and a default speed: %+v", other)
	}
}

func TestLauncherFitsTerminal(t *testing.T) {
	path := cfgPath(t)
	for _, sz := range [][2]int{{fullW, fullH}, {compactW, compactH}, {130, 40}, {220, 60}} {
		for _, start := range []bt.Model{launch(t, path), func() bt.Model {
			writeCfg(t, path, Config{Name: strings.Repeat("W", 40)})
			return launch(t, path)
		}()} {
			m, _ := start.Update(bt.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			lines := strings.Split(screen(m), "\n")
			if len(lines) > sz[1] {
				t.Errorf("%dx%d: %d lines", sz[0], sz[1], len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > sz[0] {
					t.Errorf("%dx%d: line %d is %d wide", sz[0], sz[1], i, w)
					break
				}
			}
		}
	}
}

func TestDemoKeepsNoBestScore(t *testing.T) {
	path := cfgPath(t)
	writeCfg(t, path, Config{Name: "K"})
	m := press(launch(t, path, WithStartGame("demo")), "enter")
	m.(Model).mach.State().Mem[0x800] = 99 // the demo uses 0x800 as a frame counter
	m = ticks(m, 1)
	m = press(m, "m")
	if _, ok := readCfg(t, path).Best["demo.asm"]; ok {
		t.Error("demo.asm has no score; nothing should be saved")
	}
}
