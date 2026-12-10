//go:build unix

package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// resume hands this process over to the CLI that reopens a session: asq becomes the
// agent, in the directory the session was worked in. Nothing is left between the agent
// and the terminal — no shell, no asq waiting beneath it — so a Ctrl+C or a TERM is the
// agent's alone, and when the agent ends, the command does.
//
// The agent is looked up on PATH from where asq was launched, then the directory is
// changed and PWD/OLDPWD say so, as a shell's cd would leave them.
func resume(dir string, argv []string, _ string) error {
	// argv[0] is resolved before the chdir, against the directory asq was launched
	// from: resolving after it would let a relative PATH entry (node_modules/.bin
	// in the session's cwd — a directory a transcript, not the user, named) supply
	// the program asq hands the terminal to. A relative entry found this way is
	// made absolute now, while it still names the launch directory's program.
	path, err := exec.LookPath(argv[0])
	if errors.Is(err, exec.ErrDot) {
		err = nil // found through a relative entry of PATH, resolved below against the launch dir
	}
	if err != nil {
		return err
	}
	if path, err = filepath.Abs(path); err != nil {
		return err
	}
	env := os.Environ()
	if dir != "" {
		was, _ := os.Getwd()
		if err := os.Chdir(dir); err != nil {
			return err
		}
		env = slices.DeleteFunc(env, func(kv string) bool {
			return strings.HasPrefix(kv, "PWD=") || strings.HasPrefix(kv, "OLDPWD=")
		})
		env = append(env, "PWD="+dir, "OLDPWD="+was)
	}
	return syscall.Exec(path, argv, env)
}
