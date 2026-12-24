// Package editor works out how to open a file in the user's editor.
package editor

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// Env is what Command needs to know about the system, so tests can fake it.
type Env struct {
	Getenv   func(string) string
	LookPath func(string) (string, error)
	GOOS     string
	WSL      bool
}

// Command returns the command that opens path in an editor. The first of
// these is used: setting (the config's editor.command), $VISUAL, then the OS
// default. $EDITOR is skipped: by convention it is a terminal editor, and
// katdown may have no terminal to run it in.
func Command(setting, path string, env Env) (*exec.Cmd, error) {
	cmd := strings.TrimSpace(setting)
	if cmd == "" {
		cmd = strings.TrimSpace(env.Getenv("VISUAL"))
	}
	if cmd != "" {
		return userCommand(cmd, path, env)
	}

	switch env.GOOS {
	case "windows":
		return exec.Command("notepad.exe", path), nil
	case "darwin":
		return exec.Command("open", "-t", path), nil
	}
	if _, err := env.LookPath("xdg-open"); err == nil || !env.WSL {
		return exec.Command("xdg-open", path), nil
	}
	// WSL without xdg-open. Not explorer.exe: it would hand a .md file back
	// to katdown if katdown is registered for .md on the Windows side.
	return exec.Command("sh", "-c", `notepad.exe "$(wslpath -w "$1")"`, "katdown", path), nil
}

// plainName matches a command name that means the same to the shell as it does
// to LookPath.
var plainName = regexp.MustCompile(`^[\w./+-]+$`)

// splitQuoted splits a Windows command line at spaces outside double quotes,
// and removes the quotes. Backslashes are ordinary characters, as in paths.
func splitQuoted(cmd string) ([]string, error) {
	var args []string
	var arg strings.Builder
	inArg, quoted := false, false
	for _, r := range cmd {
		switch {
		case r == '"':
			quoted = !quoted
			inArg = true
		case !quoted && (r == ' ' || r == '\t'):
			if inArg {
				args = append(args, arg.String())
				arg.Reset()
				inArg = false
			}
		default:
			arg.WriteRune(r)
			inArg = true
		}
	}
	if quoted {
		return nil, errors.New("a quote is never closed")
	}
	if inArg {
		args = append(args, arg.String())
	}
	return args, nil
}

// userCommand runs a command line such as "code --wait" with path appended.
func userCommand(cmd, path string, env Env) (*exec.Cmd, error) {
	if env.GOOS == "windows" {
		// A bare path with spaces needs no quotes if it is all there is.
		args := []string{cmd}
		if _, err := env.LookPath(cmd); err != nil {
			if args, err = splitQuoted(cmd); err != nil {
				return nil, fmt.Errorf("editor command %s: %w", cmd, err)
			}
			if _, err := env.LookPath(args[0]); err != nil {
				return nil, fmt.Errorf("editor %q not found", args[0])
			}
		}
		return exec.Command(args[0], append(args[1:], path)...), nil
	}
	// A plain name can be looked up for a clear error. Anything the shell has
	// to interpret (quotes, ~/, VAR=value) is left to it; it exits with an
	// error if there is no such command.
	if name := strings.Fields(cmd)[0]; plainName.MatchString(name) {
		if _, err := env.LookPath(name); err != nil {
			return nil, fmt.Errorf("editor %q not found", name)
		}
	}
	// Through the shell, as git runs $VISUAL, so the user's quoting is kept.
	return exec.Command("sh", "-c", cmd+` "$1"`, "katdown", path), nil
}
