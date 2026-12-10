//go:build !unix

package cli

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// resume runs the agent directly by argv where it can: no shell line for a hostile
// cwd or session id to break out of (cmd.exe quoting of a generated line is at best
// best-effort — see app.quoteArg). Only a .bat/.cmd shim — which CreateProcess cannot
// run, the reason a shell was used at all — falls back to the quoted line.
func resume(dir string, argv []string, line string) error {
	if len(argv) == 0 {
		return runShell(line)
	}
	// Resolve before setting Dir, against the launch directory: a relative PATH
	// entry must not be re-read from the session's directory once Dir is set.
	path, err := exec.LookPath(argv[0])
	if err == nil {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".bat", ".cmd":
			return runShell(line) // the line carries its own cd
		}
		if abs, aerr := filepath.Abs(path); aerr == nil {
			path = abs
		}
	} else {
		path = argv[0] // let Start report it, as before
	}
	cmd := exec.Command(path, argv[1:]...)
	if len(cmd.Args) > 0 {
		cmd.Args[0] = argv[0]
	}
	if dir != "" {
		cmd.Dir = dir
	}
	return runCmd(cmd)
}
