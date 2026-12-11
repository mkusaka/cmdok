# cmdok

Block or warn on specific commands run by coding agents (Claude Code, pi) — e.g. stop an agent from running `dotnet test` — even when the command is called indirectly through `make`, npm scripts, or shell scripts.

cmdok puts a directory of shims (symlinks named `dotnet`, `git`, ...) at the front of the agent's Bash tool `PATH`. Each shim checks the argv against your rules, then either exits 77 with the reason (so the agent sees why) or `exec`s the real command unchanged. Your own terminal is unaffected.

This is a behavioral guardrail, not a security boundary: absolute paths, shell builtins, and processes that rebuild `PATH` bypass it.

## Install

### Claude Code plugin

```sh
claude plugin marketplace add mkusaka/cmdok
claude plugin install cmdok@cmdok
```

(or inside Claude Code: `/plugin marketplace add mkusaka/cmdok`, then `/plugin install cmdok@cmdok`). Start a new session after installing.

### pi extension

```sh
pi install git:github.com/mkusaka/cmdok
```

Restart pi (or `/reload`) after installing.

### The cmdok binary

Both integrations find the binary in this order:

1. `$CMDOK_BIN`
2. `cmdok` on `PATH`
3. The GitHub release matching the plugin version, downloaded once (checksum-verified) into `$CLAUDE_PLUGIN_DATA` or `~/.local/share/cmdok/bin/`

To install it yourself (needed for the `cmdok deny` commands below):

```sh
go install github.com/mkusaka/cmdok/cmd/cmdok@latest
```

or download an archive from [Releases](https://github.com/mkusaka/cmdok/releases).

## Usage

```sh
cmdok deny --unless --filter --reason "Run targeted tests only." --suggest "dotnet test --filter <name>" dotnet test
cmdok deny --reason "Pushing requires human approval." git push
cmdok warn --reason "Use pnpm in this repo." npm install
cmdok deny --agent pi git push   # only for pi (CMDOK_AGENT=pi)
cmdok list
```

Arguments after the command name are matched as an argv prefix: `cmdok deny dotnet test` blocks `dotnet test --no-build` but not `dotnet build`.
`--unless ARG` (repeatable) skips the rule when `ARG` or `ARG=...` appears after the prefix, so the first example blocks `dotnet test` but allows `dotnet test --filter Foo`.
Rules take effect on the agent's next Bash command; no restart needed.

What the agent sees:

```
[cmdok] Blocked: dotnet test --no-build
Reason: Run targeted tests only.
Suggestion: dotnet test --filter <name>
This command is blocked by the user's cmdok policy. Do not retry it through another path, wrapper, or executable.
```

### Config

`~/.config/cmdok/config.yaml` (`$XDG_CONFIG_HOME` and `$CMDOK_CONFIG` are honored):

```yaml
rules:
  - command: dotnet
    argsPrefix: [test]
    unlessArgs: [--filter]   # allow "dotnet test --filter X" / "--filter=X"
    reason: Run targeted tests only.
    suggest: dotnet test --filter <name>
  - command: npm
    argsPrefix: [install]
    action: warn        # deny (default) | warn
    reason: Use pnpm in this repo.
  - command: git
    argsPrefix: [push]
    agent: pi           # optional: claude-code | pi
```

Exit codes: 77 denied, 78 invalid config, 127 real command not found; otherwise the real command's status.

### Without the plugin (Claude Code)

`cmdok init claude-code` prints a `SessionStart` hook to add to `~/.claude/settings.json` yourself.

## How it works

- **Claude Code**: a `SessionStart` hook appends `eval "$(cmdok env ...)"` to `CLAUDE_ENV_FILE`, which Claude Code runs before every Bash tool command.
- **pi**: the extension wraps the built-in `bash` tool with a `spawnHook` that merges `cmdok env --json` into the command's environment.
- `cmdok env` rereads the config, syncs the shims in `~/.local/share/cmdok/shims`, and prepends that directory to `PATH`.
- The shim keeps the shim directory on `PATH` when it execs the real command, so commands started by that command are checked too.

Real-command discovery is adapted from [ghok](https://github.com/mkusaka/ghok).

## License

MIT
