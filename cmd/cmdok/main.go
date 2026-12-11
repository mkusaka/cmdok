// Command cmdok is both the management CLI and, when invoked through a shim
// symlink named after another command, a guard in front of the real command.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	exitDenied = 77
	exitConfig = 78
	depthEnv   = "CMDOK_DEPTH"
	maxDepth   = 32 // ponytail: global counter; catches wrapper loops (e.g. another shim manager pointing back), legit nesting stays far below
)

func main() {
	name := filepath.Base(os.Args[0])
	if name == "cmdok" {
		os.Exit(cli(os.Args[1:]))
	}
	os.Exit(shim(name, os.Args[1:]))
}

func shim(name string, args []string) int {
	cfg, err := loadConfig(configPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "[cmdok] config error: %v\n", err)
		return exitConfig
	}
	agent := os.Getenv("CMDOK_AGENT")
	invocation := strings.Join(append([]string{name}, args...), " ")
	var warns []Rule
	for _, r := range cfg.Rules {
		if !r.matches(name, args, agent) {
			continue
		}
		if r.Action == "warn" {
			warns = append(warns, r)
			continue
		}
		fmt.Fprintf(os.Stderr, "[cmdok] Blocked: %s\n", invocation)
		if r.Reason != "" {
			fmt.Fprintf(os.Stderr, "Reason: %s\n", r.Reason)
		}
		if r.Suggest != "" {
			fmt.Fprintf(os.Stderr, "Suggestion: %s\n", r.Suggest)
		}
		fmt.Fprintln(os.Stderr, "This command is blocked by the user's cmdok policy. Do not retry it through another path, wrapper, or executable.")
		return exitDenied
	}
	for _, r := range warns {
		fmt.Fprintf(os.Stderr, "[cmdok] Warning: %s: %s\n", invocation, r.Reason)
	}

	depth, _ := strconv.Atoi(os.Getenv(depthEnv))
	if depth >= maxDepth {
		fmt.Fprintf(os.Stderr, "[cmdok] %s recursion limit %d exceeded; check real %s discovery\n", depthEnv, maxDepth, name)
		return 1
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "[cmdok]", err)
		return 1
	}
	real, err := findReal(name, os.Getenv("PATH"), self)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[cmdok]", err)
		return 127
	}
	env := append(withoutKey(os.Environ(), depthEnv), depthEnv+"="+strconv.Itoa(depth+1))
	// PATH keeps the shim dir so the real command's children stay guarded.
	err = syscall.Exec(real, append([]string{name}, args...), env)
	fmt.Fprintln(os.Stderr, "[cmdok]", err)
	if err == syscall.ENOENT {
		return 127
	}
	return 126
}

func withoutKey(env []string, key string) []string {
	out := env[:0:0]
	for _, e := range env {
		if !strings.HasPrefix(e, key+"=") {
			out = append(out, e)
		}
	}
	return out
}

const usage = `usage:
  cmdok deny [--reason R] [--suggest S] [--agent A] [--unless ARG]... <command> [args-prefix...]
  cmdok warn [--reason R] [--agent A] <command> [args-prefix...]
  cmdok list
  cmdok env [--agent A] [--session S] [--json]   sync shims, print PATH for an agent shell
  cmdok init claude-code                          print the SessionStart hook (or install the plugin)
  cmdok adapter claude-code session-start         (SessionStart hook entrypoint)
`

func cli(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "deny", "warn":
		err = addRule(args[0], args[1:])
	case "list":
		err = list()
	case "env":
		err = envCmd(args[1:])
	case "init":
		err = initCmd(args[1:])
	case "adapter":
		err = adapter(args[1:])
	default:
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "cmdok:", err)
		return 1
	}
	return 0
}

func addRule(action string, args []string) error {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	reason := fs.String("reason", "", "message shown to the agent")
	suggest := fs.String("suggest", "", "recommended alternative")
	agent := fs.String("agent", "", "apply only to this agent (claude-code, pi)")
	var unless []string
	fs.Func("unless", "skip the rule when this arg is present (repeatable), e.g. --unless --filter", func(s string) error {
		unless = append(unless, s)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("command required\n%s", usage)
	}
	r := Rule{Command: fs.Arg(0), ArgsPrefix: fs.Args()[1:], UnlessArgs: unless, Agent: *agent, Reason: *reason, Suggest: *suggest}
	if action == "warn" {
		r.Action = "warn"
	}
	if err := validCommand(r.Command); err != nil {
		return err
	}
	path := configPath()
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	cfg.Rules = append(cfg.Rules, r)
	if err := saveConfig(path, cfg); err != nil {
		return err
	}
	fmt.Printf("added %s rule: %s (%s)\n", action, strings.Join(fs.Args(), " "), path)
	return syncShims(cfg)
}

func list() error {
	cfg, err := loadConfig(configPath())
	if err != nil {
		return err
	}
	for i, r := range cfg.Rules {
		action := r.Action
		if action == "" {
			action = "deny"
		}
		line := fmt.Sprintf("%d\t%s\t%s", i, action, strings.Join(append([]string{r.Command}, r.ArgsPrefix...), " "))
		if r.Agent != "" {
			line += "\t[agent=" + r.Agent + "]"
		}
		if r.Reason != "" {
			line += "\t" + r.Reason
		}
		fmt.Println(line)
	}
	return nil
}

// syncShims makes the shim dir contain exactly one symlink per ruled command.
func syncShims(cfg *Config) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := shimDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	want := map[string]bool{}
	for _, r := range cfg.Rules {
		want[r.Command] = true
	}
	for name := range want {
		path := filepath.Join(dir, name)
		if target, err := os.Readlink(path); err == nil && target == self {
			continue
		}
		// Atomic replace: concurrent Bash tool calls may sync at the same time.
		tmp := fmt.Sprintf("%s.tmp%d", path, os.Getpid())
		_ = os.Remove(tmp)
		if err := os.Symlink(self, tmp); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !want[e.Name()] && e.Type()&os.ModeSymlink != 0 && !strings.Contains(e.Name(), ".tmp") {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	return nil
}

func envCmd(args []string) error {
	fs := flag.NewFlagSet("env", flag.ContinueOnError)
	agent := fs.String("agent", "", "agent name exported as CMDOK_AGENT")
	session := fs.String("session", "", "session id exported as CMDOK_SESSION_ID")
	asJSON := fs.Bool("json", false, "print JSON instead of shell code")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(configPath())
	if err != nil {
		return err
	}
	if err := syncShims(cfg); err != nil {
		return err
	}
	dir := shimDir()
	parts := []string{dir}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p != dir {
			parts = append(parts, p)
		}
	}
	vars := map[string]string{"PATH": strings.Join(parts, string(os.PathListSeparator))}
	if *agent != "" {
		vars["CMDOK_AGENT"] = *agent
	}
	if *session != "" {
		vars["CMDOK_SESSION_ID"] = *session
	}
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(vars)
	}
	for _, k := range []string{"PATH", "CMDOK_AGENT", "CMDOK_SESSION_ID"} {
		if v, ok := vars[k]; ok {
			fmt.Printf("export %s=%s\n", k, shellQuote(v))
		}
	}
	return nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func initCmd(args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: cmdok init claude-code")
	}
	switch args[0] {
	case "claude-code":
		// ponytail: printed, not merged into settings.json, to avoid reordering the user's file.
		fmt.Printf(`Add this to ~/.claude/settings.json (or $CLAUDE_CONFIG_DIR/settings.json):

{
  "hooks": {
    "SessionStart": [
      { "hooks": [ { "type": "command", "command": %q } ] }
    ]
  }
}
`, shellQuote(self)+" adapter claude-code session-start")
		return nil
	}
	return fmt.Errorf("unknown agent %q (pi: pi install git:github.com/mkusaka/cmdok)", args[0])
}

func adapter(args []string) error {
	if len(args) != 2 || args[0] != "claude-code" || args[1] != "session-start" {
		return fmt.Errorf("usage: cmdok adapter claude-code session-start")
	}
	var in struct {
		SessionID string `json:"session_id"`
	}
	data, _ := io.ReadAll(os.Stdin)
	_ = json.Unmarshal(data, &in)
	envFile := os.Getenv("CLAUDE_ENV_FILE")
	if envFile == "" {
		return nil // not provided for this event; nothing to inject
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// Evaluated before every Bash tool command: rereads config, syncs shims, prepends PATH.
	line := fmt.Sprintf("eval \"$(%s env --agent claude-code --session %s)\"\n", shellQuote(self), shellQuote(in.SessionID))
	f, err := os.OpenFile(envFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
