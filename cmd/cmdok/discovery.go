package main

// Adapted from github.com/mkusaka/ghok internal/install/discovery.go,
// generalized from "gh" to any command name.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// findReal returns the first usable PATH-facing path for name, not its resolved
// target, so Homebrew/mise upgrades are followed. cmdok shims are skipped.
func findReal(name, pathEnv, self string) (string, error) {
	selfInfo, err := os.Stat(self)
	if err != nil {
		return "", fmt.Errorf("identify cmdok executable %q: %w", self, err)
	}
	var skipped strings.Builder
	// Split rather than SplitList: even an entirely empty PATH denotes '.'.
	for _, dir := range strings.Split(pathEnv, string(os.PathListSeparator)) {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		reason := inspectCandidate(path, selfInfo)
		if reason == "" {
			return path, nil
		}
		if reason != "not found" {
			fmt.Fprintf(&skipped, "; %s: %s", path, reason)
		}
	}
	return "", fmt.Errorf("no real %s executable found on PATH%s", name, skipped.String())
}

func inspectCandidate(path string, self os.FileInfo) string {
	if _, err := os.Lstat(path); err != nil {
		return "not found"
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "cannot resolve symlink: " + err.Error()
	}
	info, err := os.Stat(resolved)
	switch {
	case err != nil:
		return err.Error()
	case os.SameFile(info, self), filepath.Base(resolved) == "cmdok":
		return "cmdok shim"
	case !info.Mode().IsRegular():
		return "not a regular file"
	case info.Mode().Perm()&0111 == 0:
		return "not executable"
	}
	return ""
}
