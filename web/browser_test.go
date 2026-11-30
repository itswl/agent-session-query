package web_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itswl/agent-session-query/internal/app"
	"github.com/itswl/agent-session-query/internal/catalog"
	"github.com/itswl/agent-session-query/internal/index"
	"github.com/itswl/agent-session-query/internal/server"
	"github.com/itswl/agent-session-query/web"
)

// The page in a browser. Everything else here tries the page's scripts in node, over a
// document made up for them, and no layout, no scroll and no key reaches such a test: a
// sheet that would not scroll, a menu that opened off the screen and a button that showed
// nothing more were each released, and found by whoever opened the page. This one serves
// the page as asq serve does, over a history written for it, and has browser/page.mjs drive
// it in real engines (see docs/development.md, "The page in a browser").
//
// It needs node, the playwright-core package (npm ci in web/browser) and the browsers that
// package installs. Where one is missing the test is skipped — unless ASQ_BROWSERS names the
// engines to run, as the workflow does, and then what is missing fails it.
//
//	ASQ_BROWSERS=chromium,webkit   the engines; chromium alone when not said
//	ASQ_CHECK='Brief sheet'        only the checks whose name holds this
//	ASQ_PAGE_DIR=/path/to/web      serve the page from a directory, read afresh on every request
//	ASQ_BROWSER_WAIT=10m           wait so long before the checks, with the address said: to look at what they see
func TestThePageInABrowser(t *testing.T) {
	engines := strings.FieldsFunc(os.Getenv("ASQ_BROWSERS"), func(r rune) bool { return r == ',' || r == ' ' })
	asked := len(engines) > 0
	without := func(what string) {
		t.Helper()
		if asked {
			t.Fatalf("ASQ_BROWSERS asks for %s, and %s", strings.Join(engines, " and "), what)
		}
		t.Skip(what)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		without("there is no node on the PATH")
	}
	if _, err := os.Stat(filepath.Join("browser", "node_modules", "playwright-core", "package.json")); err != nil {
		without("web/browser has no playwright-core: npm ci there, then npx playwright-core install chromium")
	}
	if !asked {
		engines = []string{"chromium"}
	}

	h := writeHistory(t)
	a, err := app.Open(app.Config{
		IndexPath: filepath.Join(t.TempDir(), "index.db"),
		Stores:    catalog.Config{Only: []string{"claude"}, Paths: []catalog.Path{{Agent: "claude", Dir: h.store}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	if _, err := a.Sync(t.Context(), index.SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	var page fs.FS = web.Files
	live := false
	if dir := os.Getenv("ASQ_PAGE_DIR"); dir != "" {
		page, live = os.DirFS(dir), true
	}
	// Two servers over the one history: one for this machine alone, as asq serve is without a
	// token, and one that asks for a token, for the page that takes it
	const token = "0123456789abcdef0123456789abcdef"
	open := serve(t, a, server.Options{Host: "127.0.0.1", Page: page, Live: live})
	guarded := serve(t, a, server.Options{Host: "127.0.0.1", Page: page, Live: live, Token: token, State: t.TempDir()})
	if wait, err := time.ParseDuration(os.Getenv("ASQ_BROWSER_WAIT")); err == nil && wait > 0 {
		t.Logf("the page is at %s (with a token, %s), over the store %s: waiting %s", open, guarded, h.store, wait)
		fmt.Fprintf(os.Stderr, "the page is at %s, and with the token %s at %s\n", open, token, guarded)
		time.Sleep(wait)
	}

	for _, engine := range engines {
		t.Run(engine, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, node, filepath.Join("browser", "page.mjs"))
			cmd.Env = append(os.Environ(), "ASQ_BROWSER="+engine, "ASQ_URL="+open, "ASQ_GUARDED_URL="+guarded, "ASQ_TOKEN="+token,
				"ASQ_LONG="+h.long, "ASQ_LONG_FILE="+h.longFile, fmt.Sprintf("ASQ_PROJECTS=%d", len(projects)))
			out, err := cmd.CombinedOutput()
			said := strings.TrimSpace(string(out))
			if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 3 {
				// The engine is not installed for this playwright-core
				if asked {
					t.Fatalf("%s is not installed for the playwright-core in web/browser:\n%s", engine, said)
				}
				t.Skipf("%s is not installed for the playwright-core in web/browser: npx playwright-core install %s there", engine, engine)
			}
			if err != nil {
				t.Fatalf("the page in %s: %v\n%s", engine, err, said)
			}
			t.Log(said)
		})
	}
}

// serve runs a server over a until the test ends, on a port of the system's choosing, and
// returns where it listens. It runs as asq serve does, with the watcher that follows the
// stores, so that a transcript that grows shows in the page.
func serve(t *testing.T, a *app.App, opts server.Options) string {
	t.Helper()
	srv, err := server.New(a, opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready, done := make(chan string, 1), make(chan error, 1)
	go func() { done <- srv.Run(ctx, func(addr string) { ready <- addr }) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	select {
	case addr := <-ready:
		return "http://" + addr
	case err := <-done:
		done <- err
		t.Fatalf("the server did not start: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the server did not start in 20 seconds")
	}
	return ""
}

// projects are the directories the history's sessions ran in: more than the seven the rail
// lists before N more, and two of them named past the width of a phone, for the menus that
// list them.
var projects = []string{
	"uploader", "billing-api", "docs-site", "mobile-app", "infra", "design-system", "search-indexer", "notifications", "data-pipeline",
	"a-monorepo-whose-name-runs-on-and-on-well-past-the-width-of-any-phone-there-is",
	"internal-tools-and-everything-else-kept-together-for-want-of-a-better-place-for-it",
	"playground",
}

// history is what writeHistory made.
type history struct {
	store    string // the Claude Code store
	long     string // the ref of the long session
	longFile string // its transcript, which a check adds a turn to
}

// writeHistory writes a Claude Code store for the page to show: in each of projects a short
// session, hours apart; in the first a long one, forty turns of asks, calls and answers, tall
// enough that its page scrolls and its brief does; and in the second one whose agent is
// waiting on a call, its last row a call with no answer yet, written seconds ago. Nothing in
// it is anyone's.
func writeHistory(t *testing.T) history {
	t.Helper()
	store := filepath.Join(t.TempDir(), "claude", "projects")
	now := time.Now()
	type m = map[string]any
	session := func(id, cwd string, start time.Time, turns int, waiting bool) string {
		var rows []m
		at := start
		row := func(kind string, message m) {
			at = at.Add(7 * time.Second)
			rows = append(rows, m{"type": kind, "uuid": fmt.Sprintf("%s-%04d", id[:8], len(rows)), "sessionId": id, "cwd": cwd, "gitBranch": "main",
				"timestamp": at.UTC().Format(time.RFC3339Nano), "message": message})
		}
		for n := 1; n <= turns; n++ {
			call := fmt.Sprintf("t%d", n)
			row("user", m{"role": "user", "content": fmt.Sprintf("Step %d: make the upload client retry with backoff, and say what changed in %s.", n, filepath.Base(cwd))})
			row("assistant", m{"id": fmt.Sprintf("msg_%s_%da", id[:8], n), "role": "assistant", "model": "claude-opus-5",
				"content": []m{{"type": "tool_use", "id": call, "name": "Bash", "input": m{"command": fmt.Sprintf("go test ./internal/upload/ -run TestRetry -count=%d", n)}}},
				"usage":   m{"input_tokens": 1200 + n, "output_tokens": 80}, "stop_reason": "tool_use"})
			if waiting && n == turns {
				break // the call is out and nothing has come back
			}
			row("user", m{"role": "user", "content": []m{{"type": "tool_result", "tool_use_id": call,
				"content": strings.Repeat(fmt.Sprintf("=== RUN   TestRetry/attempt_%d\n--- PASS: TestRetry/attempt_%d (0.01s)\n", n, n), 6) + "PASS\nok  \tuploader/internal/upload\t0.412s"}}})
			row("assistant", m{"id": fmt.Sprintf("msg_%s_%db", id[:8], n), "role": "assistant", "model": "claude-opus-5",
				"content": []m{{"type": "text", "text": fmt.Sprintf("Step %d is done. The client now waits between attempts, doubling the wait each time up to a ceiling, "+
					"and gives up after the configured number of attempts with the last error wrapped. The retry backoff is covered by TestRetry, which passes. "+
					"Nothing else in %s changed.", n, filepath.Base(cwd))}},
				"usage": m{"input_tokens": 1400 + n, "output_tokens": 120}, "stop_reason": "end_turn"})
		}
		var b strings.Builder
		for _, r := range rows {
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(raw)
			b.WriteByte('\n')
		}
		file := filepath.Join(store, strings.ReplaceAll(cwd, "/", "-"), id+".jsonl")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		// Written when its last row says: the page orders by it, and believes where a turn
		// stands only while its transcript was written lately
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
		return file
	}
	id := func(n int) string { return fmt.Sprintf("b%07x-0000-4000-8000-%012x", n, n) }
	for i, name := range projects {
		session(id(i+1), "/work/"+name, now.Add(-time.Duration(i+2)*3*time.Hour), 2, false)
	}
	h := history{store: store, long: "claude/" + id(100)}
	h.longFile = session(id(100), "/work/"+projects[0], now.Add(-50*time.Minute), 40, false)
	session(id(101), "/work/"+projects[1], now.Add(-2*time.Minute), 3, true)
	return h
}
