package web

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The board lays out what three lists answer, the scope that goes with the reader from view
// to view is worked out on addresses, where a menu goes is worked out from boxes, and which
// of the rail's projects stand behind its button: none asks the page for anything, so all
// four are run here as they are.

const laidRun = `
import * as b from './js/board.js';
import * as s from './js/scope.js';
import * as d from './js/dom.js';
const q = (text) => new URLSearchParams(text);
const out = {};
const put = (name, value) => { out[name] = value; };
const rows = (source, n) => Array.from({ length: n }, (_, i) => ({ ref: source + '/' + i }));

// ---- the lane a session stands in, by what its transcript says
put('lane: waiting', b.laneOf({ live: { state: 'waiting' } }));
put('lane: idle', b.laneOf({ live: { state: 'idle' } }));
put('lane: working', b.laneOf({ live: { state: 'working' } }));
put('lane: live', b.laneOf({ active: true }));
put('lane: over', b.laneOf({ active: false, live: null }));
put('lane: nothing', b.laneOf(null));
put('lane: said nothing of', b.laneOf({ live: {} }));
put('label: waiting', b.labelOf('waiting'));
put('label: yours', b.labelOf('yours'));
put('label: working', b.labelOf('working'));
put('label: live', b.labelOf('live'));
put('label: none', b.labelOf(''));

// ---- three answered lists as the board shows them
const lanes = b.lanes({ waiting: { sessions: rows('w', 5), total: 12 }, yours: { sessions: rows('y', 1), total: 1 }, working: { sessions: rows('k', 3) } }, 4);
put('lanes: three answered', lanes.map((l) => [l.key, l.state, l.rows.length, l.total, l.more]));
put('lanes: every lane has words for when it is empty', lanes.map((l) => l.none.length > 0));
put('lanes: nothing answered', b.lanes({}, 4).map((l) => [l.key, l.rows.length, l.total, l.more]));
put('apart: the log is what the board leaves out', b.apart([{ ref: 'a' }, { ref: 'b' }, { ref: 'c' }], [{ rows: [{ ref: 'b' }] }, { rows: [] }, { rows: [] }]).map((x) => x.ref));

// ---- for how long
const now = Date.parse('2026-11-29T10:00:00Z');
const ago = (ms) => new Date(now - ms).toISOString();
put('since: 12 minutes', b.since({ since: ago(12 * 60e3) }, now));
put('since: 3h 20m', b.since({ since: ago((3 * 60 + 20) * 60e3) }, now));
put('since: under a minute', b.since({ since: ago(59e3) }, now));
put('since: not said', b.since({ state: 'waiting' }, now));
put('since: nothing', b.since(null, now));

// ---- what a lane's row says
put('says: a command waited on', b.says({ live: { tool: 'Bash', command: 'go test ./...\ncd x' } }, 'waiting'));
put('says: a file waited on', b.says({ live: { file: '/Users/x/work/uploader/internal/retry.go' } }, 'waiting'));
put('says: waited on, and not on anything named', b.says({ live: {} }, 'waiting'));
put('says: at work', b.says({ answer: 'Looking at the retry loop now.\nMore', lastAsk: 'Fix it' }, 'working'));
put('says: your turn', b.says({ answer: 'Done. It passes.', lastAsk: 'Fix it' }, 'yours'));
put('says: your turn, and no answer came', b.says({ lastAsk: 'Fix it' }, 'yours'));

// ---- what a window added up to
put('pulse: no report', b.pulse(null));
put('pulse: nothing asked', b.pulse({ sessions: 0 }));
put('pulse: a day', b.pulse({ sessions: 9, turns: 14, agentMs: 12 * 60e3 + 20e3, usage: { input: 100, output: 200, cacheRead: 2300000, cacheWrite: 50 },
  changed: { code: 4, test: 2, docs: 3, config: 0 }, failures: 5, passedLater: 3 }));
put('pulse: every failure passed later', b.pulse({ sessions: 1, turns: 1, failures: 2, passedLater: 2 }));
put('pulse: one still open', b.pulse({ sessions: 1, failures: 1, passedLater: 0 }));
put('window: all of time counts the last day', b.pulseWindow('all'));
put('window: none named counts the last day', b.pulseWindow(''));
put('window: a week is itself', b.pulseWindow('7d'));

// ---- the scope
put('views', s.VIEWS.map((v) => [v.path, v.key, v.name]));
put('scope: read from an address', s.scopeOf(q('project=%2Fwork%2Fa&since=7d')));
put('scope: an address with none', s.scopeOf(q('q=x')));
put('with: both', s.withScope('/digest', { project: '/work/a b', since: '7d' }));
put('with: a project', s.withScope('/', { project: '/work/a', since: '' }));
put('with: none', s.withScope('/usage', { project: '', since: '' }));
put('with: no scope', s.withScope('/usage', undefined));
put('current: the list', s.current('sessions')?.key);
put('current: a search is of the list', s.current('search')?.key);
put('current: a session is of no view', s.current('session'));
put('current: nowhere', s.current('notfound'));
put('list: a search keeps the filters of the list', s.listQuery('search', q('q=x&source=claude&branch=main&archived=1&since=7d&state=waiting'), { project: '/work/a', since: '7d' }));
put('list: a report gives a search its project', s.listQuery('digest', q('source=claude&since=30d'), { project: '/work/a', since: '7d' }));

// ---- where a menu goes: under its button where there is room
const pick = { left: 16, right: 147, top: 147, bottom: 183 }; // All projects, on a phone 414 wide
const phone = { lo: 8, hi: 406, roof: 105, floor: 836 }; // the window, under the bar, over the tabs
put('menu: under its button', d.fit(pick, { width: 200, height: 133 }, phone));
// as wide as the window: moved in from its left edge
put('menu: moved in from an edge', d.fit(pick, { width: 398, height: 467 }, phone));
// Filters on a phone 320 wide: its menu is 280 wide, drawn from the right of the screen
put('menu: moved in from the other edge', d.fit({ left: 139, right: 224, top: 147, bottom: 183 }, { width: 280, height: 391 }, { ...phone, hi: 312 }));
// drawn by the right end of its button — ⋯ on the bar — it stays by it
put('menu: by the right end of its button', d.fit({ left: 372, right: 402, top: 15, bottom: 45 }, { width: 200, height: 300 }, phone, { align: 'right' }));
// the theme at the foot of the rail on a desk 900 high: nothing beneath it, the rail's own
// room above, drawn by the right end of its button
put('menu: over its button', d.fit({ left: 165, right: 189, top: 858, bottom: 884 }, { width: 200, height: 133 }, { lo: 8, hi: 228, roof: 8, floor: 892 }, { align: 'right' }));
// taller than what is beneath it, with less above: it stays beneath and is made shorter
put('menu: no taller than the room', d.fit(pick, { width: 398, height: 467 }, { ...phone, floor: 567 }));
// a room narrower than the menu: it is made narrower too
put('menu: no wider than the room', d.fit(pick, { width: 280, height: 200 }, { ...phone, hi: 248 }));

// ---- the rail's projects: the most recently used outright, the rest behind its button.
// One said of each, or the list would end at the seven and the button would open nothing.
const dirs = (n) => Array.from({ length: n }, (_, i) => ({ cwd: '/w/' + i, sessions: i }));
const words = (each) => each.map((behind) => (behind ? 'behind' : 'listed')).join(' ');
put('rail: the seven most recent, the rest behind', words(s.behind(dirs(10), '', 7)));
put('rail: a chosen one from behind is listed', words(s.behind(dirs(10), '/w/9', 7)));
put('rail: a chosen one among the seven', words(s.behind(dirs(10), '/w/2', 7)));
put('rail: a chosen one that is no project', words(s.behind(dirs(10), '/w/elsewhere', 7)));
put('rail: seven leave nothing behind', words(s.behind(dirs(7), '', 7)));
put('rail: no projects', words(s.behind([], '', 7)));
console.log(JSON.stringify(out));
`

func TestTheBoardLaysOutWhatTheListsAnswer(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node here to run the page's board in")
	}
	dir := t.TempDir()
	embedded := map[string]string{"package.json": "{\n\"type\": \"module\"\n}\n", "run.mjs": laidRun}
	for _, name := range []string{"js/format.js", "js/board.js", "js/scope.js", "js/dom.js"} {
		body, err := fs.ReadFile(Files, name)
		if err != nil {
			t.Fatal(err)
		}
		embedded[name] = string(body)
	}
	for name, body := range embedded {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(node, filepath.Join(dir, "run.mjs"))
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("node said %q (%v)", out, err)
	}
	want := map[string]string{
		"lane: waiting":         `"waiting"`,
		"lane: idle":            `"yours"`,
		"lane: working":         `"working"`,
		"lane: live":            `"live"`,
		"lane: over":            `""`,
		"lane: nothing":         `""`,
		"lane: said nothing of": `""`,
		"label: waiting":        `"Waiting on a call"`,
		"label: yours":          `"Your turn"`,
		"label: working":        `"At work"`,
		"label: live":           `"Live"`,
		"label: none":           `""`,
		"lanes: three answered": `[["waiting","waiting",4,12,8],["yours","idle",1,1,0],["working","working",3,3,0]]`,
		"lanes: every lane has words for when it is empty": `[true,true,true]`,
		"lanes: nothing answered":                          `[["waiting",0,0,0],["yours",0,0,0],["working",0,0,0]]`,
		"apart: the log is what the board leaves out":      `["a","c"]`,
		"since: 12 minutes":                                `"for 12m"`,
		"since: 3h 20m":                                    `"for 3h 20m"`,
		"since: under a minute":                            `""`,
		"since: not said":                                  `""`,
		"since: nothing":                                   `""`,
		"says: a command waited on":                        `{"lead":"waiting on Bash","what":"go test ./...\ncd x","code":true}`,
		"says: a file waited on":                           `{"lead":"waiting on a call","what":"internal/retry.go","code":true}`,
		"says: waited on, and not on anything named":       `{"lead":"waiting on a call","what":"","code":true}`,
		"says: at work":                                    `{"lead":"at work","what":"Looking at the retry loop now.","code":false}`,
		"says: your turn":                                  `{"lead":"","what":"Done. It passes.","code":false}`,
		"says: your turn, and no answer came":              `{"lead":"","what":"Fix it","code":false}`,
		"pulse: no report":                                 `[]`,
		"pulse: nothing asked":                             `[]`,
		"pulse: a day":                                     `[{"to":"sessions","text":"9 sessions"},{"to":"","text":"14 turns"},{"to":"usage","text":"12m of agent time"},{"to":"usage","text":"2.3M tokens"},{"to":"files","text":"9 files changed"},{"to":"failures","open":true,"text":"2 failures still open","title":"5 failed, 3 passed later, by the rule of the failures report"}]`,
		"pulse: every failure passed later":                `[{"to":"sessions","text":"1 session"},{"to":"","text":"1 turn"},{"to":"failures","text":"nothing still failing","title":"2 failed, all passed later: each was a step of the work, not where it stands"}]`,
		"pulse: one still open":                            `[{"to":"sessions","text":"1 session"},{"to":"failures","open":true,"text":"1 failure still open","title":"1 failed, by the rule of the failures report"}]`,
		"window: all of time counts the last day":          `"24h"`,
		"window: none named counts the last day":           `"24h"`,
		"window: a week is itself":                         `"7d"`,
		"views":                                            `[["/","sessions","Now"],["/digest","digest","Digest"],["/failures","failures","Failures"],["/files","files","Files"],["/usage","usage","Usage"]]`,
		"scope: read from an address":                      `{"project":"/work/a","since":"7d"}`,
		"scope: an address with none":                      `{"project":"","since":""}`,
		"with: both":                                       `"/digest?project=%2Fwork%2Fa+b&since=7d"`,
		"with: a project":                                  `"/?project=%2Fwork%2Fa"`,
		"with: none":                                       `"/usage"`,
		"with: no scope":                                   `"/usage"`,
		"current: the list":                                `"sessions"`,
		"current: a search is of the list":                 `"sessions"`,
		"current: a session is of no view":                 `null`,
		"current: nowhere":                                 `null`,
		"list: a search keeps the filters of the list":     `{"project":null,"source":"claude","branch":"main","since":"7d","archived":"1"}`,
		"list: a report gives a search its project":        `{"project":"/work/a"}`,
		"menu: under its button":                           `{"left":16,"up":false,"maxWidth":0,"maxHeight":0}`,
		"menu: moved in from an edge":                      `{"left":8,"up":false,"maxWidth":0,"maxHeight":0}`,
		"menu: moved in from the other edge":               `{"left":32,"up":false,"maxWidth":0,"maxHeight":0}`,
		"menu: by the right end of its button":             `{"left":202,"up":false,"maxWidth":0,"maxHeight":0}`,
		"menu: over its button":                            `{"left":8,"up":true,"maxWidth":0,"maxHeight":0}`,
		"menu: no taller than the room":                    `{"left":8,"up":false,"maxWidth":0,"maxHeight":378}`,
		"menu: no wider than the room":                     `{"left":8,"up":false,"maxWidth":240,"maxHeight":0}`,
		"rail: the seven most recent, the rest behind":     `"listed listed listed listed listed listed listed behind behind behind"`,
		"rail: a chosen one from behind is listed":         `"listed listed listed listed listed listed listed behind behind listed"`,
		"rail: a chosen one among the seven":               `"listed listed listed listed listed listed listed behind behind behind"`,
		"rail: a chosen one that is no project":            `"listed listed listed listed listed listed listed behind behind behind"`,
		"rail: seven leave nothing behind":                 `"listed listed listed listed listed listed listed"`,
		"rail: no projects":                                `""`,
	}
	asked := false
	for name, want := range want {
		asked = true
		var w any
		if err := json.Unmarshal([]byte(want), &w); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got[name], w) {
			t.Errorf("%s: got %s, want %s", name, said(t, got[name]), want)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is asked of the page and not looked at", name)
		}
	}
	if !asked {
		t.Fatal("nothing was looked at")
	}
}

func said(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var askedWidth = regexp.MustCompile("matchMedia\\('\\((min|max)-width: (\\d+)px\\)'\\)")

// The page asks how wide the window is in its scripts, and lays out by widths in its
// style. A width asked of the one and not laid out by the other is a board that folds
// where nothing opens it: each the scripts ask, the style has.
func TestTheScriptsAskOfTheWidthsTheStyleLaysOutBy(t *testing.T) {
	all := files(t)
	style, ok := all["app.css"]
	if !ok {
		t.Fatal("app.css is not embedded")
	}
	for name, body := range all {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		for _, m := range askedWidth.FindAllStringSubmatch(body, -1) {
			if !strings.Contains(style, "("+m[1]+"-width: "+m[2]+"px)") {
				t.Errorf("%s asks %s-width %spx, which app.css lays out by nowhere", name, m[1], m[2])
			}
		}
	}
}
