#!/usr/bin/env bash
# GIFT-16 — build and play. Usage:
#   ./play.sh                    boot screen → pick a game
#   ./play.sh --skip             straight into your last game
#   ./play.sh --game blockfall   preselect a game (add --skip to start it)
#   ./play.sh --name Kaushal     set the player name
#   ./play.sh --list             list the games
#   ./play.sh --fresh            forget saved player, scores and settings
set -euo pipefail
cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
  echo "GIFT-16 needs Go 1.24 or newer: https://go.dev/dl/  (macOS: brew install go)" >&2
  exit 1
fi

cols=$(tput cols 2>/dev/null || echo 0)
rows=$(tput lines 2>/dev/null || echo 0)
if [ "$cols" -lt 100 ] || [ "$rows" -lt 36 ]; then
  echo "Your terminal is ${cols}×${rows}. GIFT-16 needs at least 100×36 (best 160×45)."
  echo "Make the window bigger or zoom out (cmd -), then press enter. ctrl+c to stop."
  read -r _
fi

mkdir -p dist
go build -o dist/gift16 ./cmd/gift16
exec ./dist/gift16 "$@"
