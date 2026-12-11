#!/bin/sh
# Claude Code plugin SessionStart hook: let cmdok write the PATH injection into CLAUDE_ENV_FILE.
set -eu

input=$(cat)
bin=$("$(dirname "$0")/cmdok-bin.sh")
printf '%s' "$input" | "$bin" adapter claude-code session-start
