package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// End to end: deny via CLI, env prepends shims, denied argv exits 77 without
// starting the real command, other argv execs it with its exit status intact.
func TestShimEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "cmdok")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	realDir := filepath.Join(tmp, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "fakecmd"), []byte("#!/bin/sh\necho real \"$@\"\nexit 42\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	env := append(os.Environ(),
		"XDG_CONFIG_HOME="+filepath.Join(tmp, "config"),
		"XDG_DATA_HOME="+filepath.Join(tmp, "data"),
		"PATH="+realDir+":/usr/bin:/bin",
	)
	run := func(name string, args ...string) (string, int) {
		cmd := exec.Command(name, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return string(out), ee.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return string(out), 0
	}

	if out, code := run(bin, "deny", "--reason", "no tests", "fakecmd", "test"); code != 0 {
		t.Fatalf("deny: %d %s", code, out)
	}
	out, _ := run(bin, "env", "--agent", "claude-code")
	if !strings.Contains(out, "export PATH='"+filepath.Join(tmp, "data", "cmdok", "shims")+":"+realDir) {
		t.Fatalf("env: %s", out)
	}
	env = append(env, "PATH="+filepath.Join(tmp, "data", "cmdok", "shims")+":"+realDir+":/usr/bin:/bin")

	out, code := run("sh", "-c", "cd / && fakecmd test --no-build")
	if code != 77 || !strings.Contains(out, "Reason: no tests") || strings.Contains(out, "real") {
		t.Fatalf("denied: %d %q", code, out)
	}
	out, code = run("sh", "-c", "fakecmd build")
	if code != 42 || !strings.Contains(out, "real build") {
		t.Fatalf("allowed: %d %q", code, out)
	}
}
