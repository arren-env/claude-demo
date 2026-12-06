# AGENTS.md — read this before doing anything in this repo

You are an AI coding agent (Claude Code, Copilot, Codex, …) helping one person on the **GIFT-16** team at Claude Code Build Day (GIFT City, 6 Dec 2026). Three people in different countries build one app together. Follow this file exactly; it keeps the three of us from breaking each other's work.

**What we're building:** a tiny 16-bit computer from scratch — our own CPU + instruction set, an assembler, games written in our own assembly — running in a full-screen **terminal** app (Go + Bubble Tea) that shows the game, registers, glowing memory and the line of code running right now.

- Full spec and every task: [`plan.md`](plan.md)
- The frozen instruction set: [`docs/ISA.md`](docs/ISA.md) (source of truth in code: `isa/isa.go`)

## 1. First-time setup (do this once per machine)

Check each tool; install only what's missing.

| Tool | Need | Check | Install (macOS) | Install (Windows) |
|---|---|---|---|---|
| Git | any recent | `git --version` | `xcode-select --install` | `winget install Git.Git` |
| Go | **1.24 or newer** | `go version` | `brew install go` | `winget install GoLang.Go` |
| GitHub CLI | for login + PRs | `gh --version` | `brew install gh` | `winget install GitHub.cli` |

Linux: use your package manager, or the installer from https://go.dev/dl/ for Go.

Then:

```bash
gh auth login          # the human does this: GitHub.com → HTTPS → Yes → web browser
gh auth setup-git      # git now uses that login
git clone https://github.com/arren-env/claude-demo.git
cd claude-demo
git config user.name  "Your Name"      # per repo, so a work identity isn't used
git config user.email "you@example.com"
go mod download        # fetches bubbletea / lipgloss / bubbles (only third-party deps)
go build ./... && go test ./...
```

Never type passwords or tokens for the human — they log in themselves. Never commit `.env`, keys or tokens.

**Terminal:** use iTerm2, Windows Terminal, or any terminal with truecolor, at least **160×45** for the full layout (100×36 works in compact mode). Zoom out (`cmd -` / `ctrl -`) if needed.

### Recommended agent skills (optional, but the plan refers to them)

Install for your own user (not into the repo):

- **Superpowers** — https://github.com/obra/superpowers (TDD, executing-plans, systematic-debugging, verification-before-completion, finishing-a-development-branch). Claude Code: `/plugin marketplace add obra/superpowers-marketplace` then `/plugin install superpowers@superpowers-marketplace`, or copy `skills/*` into `~/.claude/skills/`.
- **Bubble Tea skill** (UI work) — `skills/mine/bubbletea` from https://github.com/pedronauck/skills, copied to `~/.claude/skills/bubbletea`.

## 2. Every time you start work (code OR planning)

```bash
git fetch --all --prune
git switch <your branch>
git pull --ff-only
git log --oneline -3 origin/main origin/feat/cpu origin/feat/asm origin/feat/ui 2>/dev/null
```

Read what teammates changed since last time (`git log`, and `.agents/conversations/`) before you plan anything. If `main` moved, bring it in: `git merge origin/main`.

## 3. Who owns what (only edit your own files)

| Person | Branch | Owns |
|---|---|---|
| **P1** ISA + CPU | `feat/cpu` | `isa/`, `cpu/`, `docs/ISA.md`, `go.mod`, `README.md`, `plan.md` |
| **P2** assembler + games | `feat/asm` | `asm/`, `programs/` (all `.asm` games, `embed.go`, golden tests) |
| **P3** terminal UI | `feat/ui` | `ui/`, `cmd/gift16/` |

- Need a change in someone else's files? Ask them in team chat; don't edit it yourself.
- `docs/ISA.md` and `isa/isa.go` are **frozen**: changes only by agreement in chat, in one PR that updates ISA.md, isa.go and tests together.
- New work = new branch off your feature branch (or off `main`), small PRs into `main`.

## 4. Before every push / PR

```bash
gofmt -l .                       # must print nothing
go build ./... && go vet ./... && go test ./...
```

All three must pass. `main` must always build and run. Write the test first (plan.md lists the tests for every task).

Commit messages: `feat(ui): …`, `feat(asm): …`, `feat(cpu): …`, `fix(…)`, `docs: …`, `chore: …`.

## 5. Save your AI conversation (so the team can read it on pull)

Keep one Markdown log per agent session in `.agents/conversations/`, named `YYYY-MM-DD_HHMM_<agent>_<first 8 chars of session id>.md`, with this front matter:

```markdown
---
title: "<what this session did>"
agent: claude            # or copilot, codex, …
session_id: <full id>
owner: <Name> (P1|P2|P3)
created: 2026-12-06 16:30:00
updated: 2026-12-06 17:20:00
tags: [ai-chat, <agent>, p1|p2|p3]
---

## Summary
**Goal:** …
**Status:** what's done, what's next, decisions the team must know.

<!-- /summary -->

---

## User
…
## Assistant
…
```

Update it at each milestone and commit it with your work. Don't put personal emails of other people, passwords, tokens or company account names in it.

## 6. Running the app

```bash
go run ./cmd/gift16          # real CPU + bundled programs (falls back to a mock until programs exist)
go run ./cmd/gift16 --mock   # fake machine: UI demo without the assembler/programs
```

Keys: `space` run/pause · `s` step · `+`/`-` speed · `r` reset · `p` program picker · `e` edit · `ctrl+s`/`F5` assemble · `?` help · `q` quit · arrows/WASD → game input, `enter` → KEY 5.

## 7. Adding a new game (P2, or anyone helping with games)

1. Write `programs/<name>.asm` using only the instructions in `docs/ISA.md` §4.3.
2. Conventions the UI relies on:
   - Program starts at `0x000`.
   - Screen: `VRAM` (`0xC00`), 32×32, pixel (x, y) at `0xC00 + y*32 + x`, colour = low 4 bits (palette in ISA §4.4).
   - Input: read `KEY` (`0xBF0`): 1 up · 2 right · 3 down · 4 left · 5 enter (cleared after read).
   - Random: read `RAND` (`0xBF1`). Timing: wait for `FRAME` (`0xBF2`) to change (60 per second).
   - Scoreboard shown beside the screen: `0x800` SCORE, `0x801` HIGH, `0x802` LEN (use them if your game has a score).
3. Embed it in `programs/embed.go` and add it to `programs.All` (`{Name: "<name>.asm", Src: …}`); the UI's program picker (`p`) lists it automatically.
4. Add a golden test in `programs/programs_test.go`: assembles with no errors, runs N frames without halting, and checks something visible in VRAM.
5. Try it: `go run ./cmd/gift16`, press `p`, pick it, play.

## 8. Current status (update when it changes)

| Area | Branch | State |
|---|---|---|
| ISA + skeleton | `main` | merged |
| CPU | `feat/cpu` | done: ALU, jumps, stack, I/O, heat, disassembler, benchmark — PR to `main` pending |
| Assembler + games | `feat/asm` | not started on GitHub yet |
| Terminal UI | `feat/ui` | P3.1 done: theme, layouts, display, memory glow, registers, mock machine. Next: P3.2–P3.8. **Needs Go 1.24** (Bubble Tea deps bumped `go.mod`). |

Timeline and checkpoints (2:30 demo runs on real CPU, 4:30 Snake playable): see plan.md §12.
